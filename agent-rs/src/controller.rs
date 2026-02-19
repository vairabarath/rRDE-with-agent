use crate::config::Config;
use crate::state::AgentState;
use anyhow::{anyhow, Result};
use log::{info, warn};
use std::net::{IpAddr, UdpSocket};
use std::sync::Arc;
use std::time::Duration;
use tokio::sync::{watch, Mutex};
use tonic::transport::{Certificate, Channel, ClientTlsConfig, Identity};

pub mod ztna {
    tonic::include_proto!("ztna");
}

use ztna::ztna_service_client::ZtnaServiceClient;
use ztna::{AgentHealthStatus, AgentInfo, AgentStatus, RegistrationStatus};

pub async fn register_until_success(cfg: &Config) -> Result<String> {
    loop {
        match register_once(cfg).await {
            Ok(agent_id) => return Ok(agent_id),
            Err(e) => {
                warn!("controller registration failed: {}", e);
                tokio::time::sleep(Duration::from_secs(3)).await;
            }
        }
    }
}

async fn register_once(cfg: &Config) -> Result<String> {
    let mut client = create_client(cfg).await?;
    let detected_ip = detect_primary_ip();
    let req = AgentInfo {
        hostname: cfg.agent.hostname.clone(),
        ip_address: detected_ip.clone(),
        os: std::env::consts::OS.to_string(),
        version: cfg.agent.version.clone(),
        capabilities: vec![
            "tcp_firewall".to_string(),
            "tun_support".to_string(),
            "connector_stream".to_string(),
        ],
    };

    let resp = client.register_agent(req).await?.into_inner();
    if resp.status != RegistrationStatus::Registered as i32 {
        return Err(anyhow!(
            "controller rejected registration: {}",
            resp.error_message
        ));
    }
    if resp.agent_id.is_empty() {
        return Err(anyhow!("controller returned empty agent_id"));
    }

    info!(
        "registered with controller: agent_id={} ip={} poll_interval={}",
        resp.agent_id, detected_ip, resp.poll_interval
    );
    Ok(resp.agent_id)
}

pub async fn report_status_loop(
    cfg: Config,
    agent_id: String,
    state: Arc<Mutex<AgentState>>,
    mut stop_rx: watch::Receiver<bool>,
) -> Result<()> {
    let start_unix = now_unix();
    loop {
        if *stop_rx.borrow() {
            return Ok(());
        }

        if let Err(e) = report_status_once(&cfg, &agent_id, &state, start_unix).await {
            warn!("report status failed: {}", e);
        }

        tokio::select! {
            _ = tokio::time::sleep(Duration::from_secs(20)) => {}
            changed = stop_rx.changed() => {
                if changed.is_ok() && *stop_rx.borrow() {
                    return Ok(());
                }
            }
        }
    }
}

async fn report_status_once(
    cfg: &Config,
    agent_id: &str,
    state: &Arc<Mutex<AgentState>>,
    start_unix: i64,
) -> Result<()> {
    let mut client = create_client(cfg).await?;
    let protected_ports = {
        let st = state.lock().await;
        st.protected_ports
            .iter()
            .map(|p| p.port as i32)
            .collect::<Vec<i32>>()
    };

    let req = AgentStatus {
        agent_id: agent_id.to_string(),
        status: AgentHealthStatus::Online as i32,
        protected_ports,
        uptime: (now_unix() - start_unix).max(0),
        last_error: String::new(),
        timestamp: now_unix(),
    };

    client.report_status(req).await?;
    Ok(())
}

async fn create_client(cfg: &Config) -> Result<ZtnaServiceClient<Channel>> {
    let ca = std::fs::read(&cfg.controller.tls.ca_cert)?;
    let cert = std::fs::read(&cfg.controller.tls.client_cert)?;
    let key = std::fs::read(&cfg.controller.tls.client_key)?;

    let tls = ClientTlsConfig::new()
        .ca_certificate(Certificate::from_pem(ca))
        .identity(Identity::from_pem(cert, key))
        .domain_name(cfg.controller.server_name.clone());

    let channel = Channel::from_shared(cfg.controller.address.clone())?
        .tls_config(tls)?
        .connect()
        .await?;

    Ok(ZtnaServiceClient::new(channel))
}

fn detect_primary_ip() -> String {
    // Use routing table selection without sending traffic.
    match UdpSocket::bind("0.0.0.0:0") {
        Ok(sock) => {
            if sock.connect("8.8.8.8:80").is_ok() {
                if let Ok(addr) = sock.local_addr() {
                    let ip = addr.ip();
                    if !matches!(ip, IpAddr::V4(v4) if v4.is_loopback()) && !ip.is_loopback() {
                        return ip.to_string();
                    }
                }
            }
            "127.0.0.1".to_string()
        }
        Err(_) => "127.0.0.1".to_string(),
    }
}

fn now_unix() -> i64 {
    std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .map(|d| d.as_secs() as i64)
        .unwrap_or(0)
}
