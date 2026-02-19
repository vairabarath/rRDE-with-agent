use crate::config::Config;
use crate::enforcer::FirewallEnforcer;
use crate::state::AgentState;
use crate::tun::TunDevice;
use anyhow::Result;
use log::{error, info, warn};
use std::collections::HashMap;
use std::sync::Arc;
use std::time::{Duration, SystemTime, UNIX_EPOCH};
use tokio::io::{AsyncReadExt, AsyncWriteExt};
use tokio::sync::{mpsc, watch, Mutex};
use tokio::time::interval;
use tokio_stream::wrappers::ReceiverStream;
use tonic::transport::{Certificate, Channel, ClientTlsConfig, Identity};
use tonic::Request;

pub mod agentrelay {
    tonic::include_proto!("agentrelay");
}

use agentrelay::agent_relay_service_client::AgentRelayServiceClient;
use agentrelay::agent_to_connector::Payload as AgentPayload;
use agentrelay::connector_to_agent::Payload as ConnectorPayload;
use agentrelay::{
    AgentHeartbeat, AgentHello, AgentToConnector, RelayCommandResult, RelayStatus,
    RelayTcpClose, RelayTcpData, RelayTcpOpened,
};

pub async fn run_connector_loop(
    cfg: Config,
    runtime_agent_id: String,
    enforcer: FirewallEnforcer,
    state: Arc<Mutex<AgentState>>,
    tun_device: TunDevice,
    mut stop_rx: watch::Receiver<bool>,
) -> Result<()> {
    loop {
        if *stop_rx.borrow() {
            return Ok(());
        }

        if let Err(e) = run_once(
            &cfg,
            &runtime_agent_id,
            &enforcer,
            Arc::clone(&state),
            tun_device.clone(),
        )
        .await
        {
            error!("connector stream failed: {}", e);
        }
        tokio::select! {
            _ = tokio::time::sleep(Duration::from_secs(3)) => {}
            changed = stop_rx.changed() => {
                if changed.is_ok() && *stop_rx.borrow() {
                    return Ok(());
                }
            }
        }
    }
}

async fn run_once(
    cfg: &Config,
    runtime_agent_id: &str,
    enforcer: &FirewallEnforcer,
    state: Arc<Mutex<AgentState>>,
    tun_device: TunDevice,
) -> Result<()> {
    let ca = std::fs::read(&cfg.connector.tls.ca_cert)?;
    let cert = std::fs::read(&cfg.connector.tls.client_cert)?;
    let key = std::fs::read(&cfg.connector.tls.client_key)?;

    let tls = ClientTlsConfig::new()
        .ca_certificate(Certificate::from_pem(ca))
        .identity(Identity::from_pem(cert, key))
        .domain_name(cfg.connector.server_name.clone());

    let channel = Channel::from_shared(cfg.connector.address.clone())?
        .tls_config(tls)?
        .connect()
        .await?;

    let mut client = AgentRelayServiceClient::new(channel);
    let (tx, rx) = mpsc::channel::<AgentToConnector>(64);
    let tcp_writers: Arc<Mutex<HashMap<String, mpsc::Sender<Vec<u8>>>>> =
        Arc::new(Mutex::new(HashMap::new()));
    let mut tun_rx = tun_device.spawn_reader();
    // Queue HELLO before opening stream to satisfy server-side first-message handshake.
    tx.send(AgentToConnector {
        payload: Some(AgentPayload::Hello(AgentHello {
            agent_id: runtime_agent_id.to_string(),
            hostname: cfg.agent.hostname.clone(),
            version: cfg.agent.version.clone(),
        })),
    })
    .await?;

    let outbound = ReceiverStream::new(rx);
    let mut stream = client.stream_agent(Request::new(outbound)).await?.into_inner();

    info!("connected to connector relay: {}", cfg.connector.address);

    let hb_tx = tx.clone();
    tokio::spawn(async move {
        let mut t = interval(Duration::from_secs(10));
        loop {
            t.tick().await;
            let ts = SystemTime::now()
                .duration_since(UNIX_EPOCH)
                .unwrap()
                .as_secs() as i64;
            if hb_tx
                .send(AgentToConnector {
                    payload: Some(AgentPayload::Heartbeat(AgentHeartbeat { timestamp: ts })),
                })
                .await
                .is_err()
            {
                break;
            }
        }
    });

    let tun_tx = tx.clone();
    tokio::spawn(async move {
        while let Some(pkt) = tun_rx.recv().await {
            if tun_tx
                .send(AgentToConnector {
                    payload: Some(AgentPayload::TunPacket(agentrelay::RelayTunPacket {
                        packet: pkt,
                    })),
                })
                .await
                .is_err()
            {
                break;
            }
        }
    });

    while let Some(msg) = stream.message().await? {
        let result = match msg.payload {
            Some(ConnectorPayload::Protect(req)) => {
                let r = enforcer.protect_port(req.port, &req.protocol);
                match r {
                    Ok(()) => {
                        let mut st = state.lock().await;
                        st.add_protected_port(req.port, req.protocol.clone(), req.command_id.clone());
                        if let Err(e) = st.save(&cfg.agent.state_file) {
                            warn!("failed saving state: {}", e);
                        }
                        RelayCommandResult {
                            command_id: req.command_id,
                            status: RelayStatus::Success as i32,
                            error_message: String::new(),
                            timestamp: now_unix(),
                        }
                    }
                    Err(e) => RelayCommandResult {
                        command_id: req.command_id,
                        status: RelayStatus::Failed as i32,
                        error_message: e.to_string(),
                        timestamp: now_unix(),
                    },
                }
            }
            Some(ConnectorPayload::Unprotect(req)) => {
                let r = enforcer.unprotect_port(req.port);
                match r {
                    Ok(()) => {
                        let mut st = state.lock().await;
                        st.remove_protected_port(req.port);
                        if let Err(e) = st.save(&cfg.agent.state_file) {
                            warn!("failed saving state: {}", e);
                        }
                        RelayCommandResult {
                            command_id: req.command_id,
                            status: RelayStatus::Success as i32,
                            error_message: String::new(),
                            timestamp: now_unix(),
                        }
                    }
                    Err(e) => RelayCommandResult {
                        command_id: req.command_id,
                        status: RelayStatus::Failed as i32,
                        error_message: e.to_string(),
                        timestamp: now_unix(),
                    },
                }
            }
            Some(ConnectorPayload::TcpOpen(open)) => {
                let addr = format!("{}:{}", open.target_host, open.target_port);
                match tokio::net::TcpStream::connect(&addr).await {
                    Ok(stream) => {
                        let (mut rd, mut wr) = stream.into_split();
                        let (data_tx, mut data_rx) = mpsc::channel::<Vec<u8>>(128);
                        tcp_writers
                            .lock()
                            .await
                            .insert(open.connection_id.clone(), data_tx);

                        let tx_read = tx.clone();
                        let conn_id_read = open.connection_id.clone();
                        tokio::spawn(async move {
                            let mut buf = vec![0u8; 16 * 1024];
                            loop {
                                match rd.read(&mut buf).await {
                                    Ok(0) => {
                                        let _ = tx_read
                                            .send(AgentToConnector {
                                                payload: Some(AgentPayload::TcpClose(RelayTcpClose {
                                                    connection_id: conn_id_read.clone(),
                                                    reason: "target_eof".to_string(),
                                                })),
                                            })
                                            .await;
                                        break;
                                    }
                                    Ok(n) => {
                                        if tx_read
                                            .send(AgentToConnector {
                                                payload: Some(AgentPayload::TcpData(RelayTcpData {
                                                    connection_id: conn_id_read.clone(),
                                                    data: buf[..n].to_vec(),
                                                })),
                                            })
                                            .await
                                            .is_err()
                                        {
                                            break;
                                        }
                                    }
                                    Err(_) => {
                                        let _ = tx_read
                                            .send(AgentToConnector {
                                                payload: Some(AgentPayload::TcpClose(RelayTcpClose {
                                                    connection_id: conn_id_read.clone(),
                                                    reason: "target_read_error".to_string(),
                                                })),
                                            })
                                            .await;
                                        break;
                                    }
                                }
                            }
                        });

                        let tx_close = tx.clone();
                        let conn_id_write = open.connection_id.clone();
                        tokio::spawn(async move {
                            while let Some(chunk) = data_rx.recv().await {
                                if wr.write_all(&chunk).await.is_err() {
                                    let _ = tx_close
                                        .send(AgentToConnector {
                                            payload: Some(AgentPayload::TcpClose(RelayTcpClose {
                                                connection_id: conn_id_write.clone(),
                                                reason: "target_write_error".to_string(),
                                            })),
                                        })
                                        .await;
                                    break;
                                }
                            }
                        });

                        let _ = tx
                            .send(AgentToConnector {
                                payload: Some(AgentPayload::TcpOpened(RelayTcpOpened {
                                    connection_id: open.connection_id,
                                    success: true,
                                    error_message: String::new(),
                                })),
                            })
                            .await;
                        continue;
                    }
                    Err(e) => {
                        let _ = tx
                            .send(AgentToConnector {
                                payload: Some(AgentPayload::TcpOpened(RelayTcpOpened {
                                    connection_id: open.connection_id,
                                    success: false,
                                    error_message: e.to_string(),
                                })),
                            })
                            .await;
                        continue;
                    }
                }
            }
            Some(ConnectorPayload::TcpData(data)) => {
                if let Some(w) = tcp_writers.lock().await.get(&data.connection_id).cloned() {
                    let _ = w.send(data.data).await;
                } else {
                    let _ = tx
                        .send(AgentToConnector {
                            payload: Some(AgentPayload::TcpClose(RelayTcpClose {
                                connection_id: data.connection_id,
                                reason: "unknown_connection".to_string(),
                            })),
                        })
                        .await;
                }
                continue;
            }
            Some(ConnectorPayload::TcpClose(close)) => {
                tcp_writers.lock().await.remove(&close.connection_id);
                continue;
            }
            Some(ConnectorPayload::TunPacket(pkt)) => {
                if let Err(e) = tun_device.write_packet(pkt.packet).await {
                    warn!("failed writing packet to tun {}: {}", tun_device.name(), e);
                }
                continue;
            }
            None => RelayCommandResult {
                command_id: "unknown".to_string(),
                status: RelayStatus::Failed as i32,
                error_message: "empty command payload".to_string(),
                timestamp: now_unix(),
            },
        };

        tx.send(AgentToConnector {
            payload: Some(AgentPayload::CommandResult(result)),
        })
        .await?;
    }

    Ok(())
}

fn now_unix() -> i64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .unwrap()
        .as_secs() as i64
}
