mod command;
mod control;
mod discovery;
mod enrollment;
mod policy;
mod rde;
mod relay;
mod report;

pub mod controlplane {
    tonic::include_proto!("controlplane");
}
pub mod agentrelay {
    tonic::include_proto!("agentrelay");
}

use log::{error, info};
use std::sync::Arc;
use std::time::Duration;
use tonic::transport::{Certificate, Identity, Server, ServerTlsConfig};

use crate::control::client::run_connector;
use crate::relay::access_gateway;
use crate::relay::agent_stream::{AgentRelayServer, AgentSessionManager};
use crate::relay::dynamic_proxy;
use crate::relay::tcp_proxy;
use crate::relay::tun_bridge::TunBridge;
use crate::relay::RelayExecutor;

#[tokio::main]
async fn main() {
    env_logger::init();
    info!("RDE connector starting");

    let controller = std::env::var("CONNECTOR_CONTROLLER_ADDR")
        .unwrap_or_else(|_| "https://controller.local:50051".to_string());
    let connector_id =
        std::env::var("CONNECTOR_ID").unwrap_or_else(|_| "connector-A".to_string());
    let listen_addr =
        std::env::var("CONNECTOR_AGENT_LISTEN").unwrap_or_else(|_| "0.0.0.0:9443".to_string());

    info!("connector_id={}", connector_id);
    info!("controller_addr={}", controller);
    info!("agent_listen_addr={}", listen_addr);

    if let Err(e) = enrollment::ensure_connector_identity(&controller, &connector_id).await {
        error!("failed to auto-enroll connector certificates: {}", e);
        return;
    }

    let sessions = Arc::new(AgentSessionManager::new());
    let dynamic_routes: dynamic_proxy::SharedRoutes =
        Arc::new(tokio::sync::RwLock::new(std::collections::HashMap::new()));
    let relay = RelayExecutor::new_from_env(Arc::clone(&sessions));

    match TunBridge::init_from_env() {
        Ok(Some(bridge)) => {
            let tun_agent_id = std::env::var("CONNECTOR_TUN_AGENT_ID").ok();
            sessions
                .set_tun_bridge(Some(bridge.clone()), tun_agent_id.clone())
                .await;
            let sessions_for_tun = Arc::clone(&sessions);
            tokio::spawn(async move {
                let mut rx = bridge.spawn_reader();
                while let Some(pkt) = rx.recv().await {
                    if let Err(e) = sessions_for_tun.send_tun_packet_to_agent(pkt).await {
                        error!("tun packet send failed: {}", e);
                    }
                }
            });
        }
        Ok(None) => {}
        Err(e) => {
            error!("failed to initialize connector tun bridge: {}", e);
        }
    }

    let server_sessions = Arc::clone(&sessions);
    tokio::spawn(async move {
        if let Err(e) = start_agent_stream_server(listen_addr, server_sessions).await {
            error!("agent stream server failed: {}", e);
        }
    });

    let proxy_sessions = Arc::clone(&sessions);
    tokio::spawn(async move {
        if let Err(e) = tcp_proxy::maybe_run_static_proxy(proxy_sessions).await {
            error!("tcp proxy server failed: {}", e);
        }
    });
    let dynamic_sessions = Arc::clone(&sessions);
    let dynamic_routes_ref = Arc::clone(&dynamic_routes);
    tokio::spawn(async move {
        if let Err(e) =
            dynamic_proxy::maybe_run_dynamic_proxy(dynamic_sessions, dynamic_routes_ref).await
        {
            error!("dynamic proxy manager failed: {}", e);
        }
    });
    let gateway_sessions = Arc::clone(&sessions);
    let gateway_routes = Arc::clone(&dynamic_routes);
    tokio::spawn(async move {
        if let Err(e) = access_gateway::maybe_run_access_gateway(gateway_sessions, gateway_routes).await {
            error!("access gateway failed: {}", e);
        }
    });

    loop {
        if let Err(e) = run_connector(controller.clone(), connector_id.clone(), relay.clone()).await {
            error!("connector crashed: {}", e);
            tokio::time::sleep(Duration::from_secs(5)).await;
        }
    }
}

async fn start_agent_stream_server(
    listen_addr: String,
    sessions: Arc<AgentSessionManager>,
) -> anyhow::Result<()> {
    let server_cert_path = std::env::var("CONNECTOR_SERVER_CERT")
        .unwrap_or_else(|_| "certs/connector.crt".to_string());
    let server_key_path =
        std::env::var("CONNECTOR_SERVER_KEY").unwrap_or_else(|_| "certs/connector.key".to_string());
    let client_ca_path = std::env::var("CONNECTOR_AGENT_CLIENT_CA")
        .unwrap_or_else(|_| "certs/workspace-ca.crt".to_string());

    let cert = tokio::fs::read(server_cert_path).await?;
    let key = tokio::fs::read(server_key_path).await?;
    let ca = tokio::fs::read(client_ca_path).await?;

    let identity = Identity::from_pem(cert, key);
    let client_ca = Certificate::from_pem(ca);

    let tls = ServerTlsConfig::new()
        .identity(identity)
        .client_ca_root(client_ca);

    let addr = listen_addr.parse()?;
    let relay_svc = AgentRelayServer::new((*sessions).clone());

    info!("agent stream server listening on {}", listen_addr);
    Server::builder()
        .tls_config(tls)?
        .add_service(agentrelay::agent_relay_service_server::AgentRelayServiceServer::new(relay_svc))
        .serve(addr)
        .await?;

    Ok(())
}
