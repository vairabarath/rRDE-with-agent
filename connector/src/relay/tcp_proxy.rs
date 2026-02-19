use anyhow::{anyhow, Result};
use log::{error, info};
use std::sync::Arc;
use tokio::io::{AsyncReadExt, AsyncWriteExt};
use tokio::net::{TcpListener, TcpStream};

use crate::relay::agent_stream::AgentSessionManager;

pub async fn maybe_run_static_proxy(sessions: Arc<AgentSessionManager>) -> Result<()> {
    let listen_addr = match std::env::var("CONNECTOR_PROXY_LISTEN") {
        Ok(v) if !v.trim().is_empty() => v,
        _ => return Ok(()),
    };
    let agent_id = std::env::var("CONNECTOR_PROXY_AGENT_ID")
        .map_err(|_| anyhow!("CONNECTOR_PROXY_AGENT_ID is required when CONNECTOR_PROXY_LISTEN is set"))?;
    let target_host =
        std::env::var("CONNECTOR_PROXY_TARGET_HOST").unwrap_or_else(|_| "127.0.0.1".to_string());
    let target_port: u32 = std::env::var("CONNECTOR_PROXY_TARGET_PORT")
        .map_err(|_| anyhow!("CONNECTOR_PROXY_TARGET_PORT is required when CONNECTOR_PROXY_LISTEN is set"))?
        .parse()
        .map_err(|_| anyhow!("invalid CONNECTOR_PROXY_TARGET_PORT"))?;

    run_single_listener(
        sessions,
        &listen_addr,
        &agent_id,
        &target_host,
        target_port,
    )
    .await
}

pub async fn run_single_listener(
    sessions: Arc<AgentSessionManager>,
    listen_addr: &str,
    agent_id: &str,
    target_host: &str,
    target_port: u32,
) -> Result<()> {
    let listener = TcpListener::bind(listen_addr).await?;
    info!(
        "connector tcp proxy listening: {} -> agent={} target={}:{}",
        listen_addr, agent_id, target_host, target_port
    );
    loop {
        let (socket, addr) = listener.accept().await?;
        let sessions = Arc::clone(&sessions);
        let agent_id = agent_id.to_string();
        let target_host = target_host.to_string();
        tokio::spawn(async move {
            if let Err(e) = handle_client(sessions, socket, &agent_id, &target_host, target_port).await {
                error!("proxy client {} failed: {}", addr, e);
            }
        });
    }
}

async fn handle_client(
    sessions: Arc<AgentSessionManager>,
    socket: TcpStream,
    agent_id: &str,
    target_host: &str,
    target_port: u32,
) -> Result<()> {
    let (conn_id, mut inbound) = sessions
        .open_tcp_proxy(agent_id, target_host, target_port)
        .await?;
    info!(
        "proxy connection opened: connection_id={} agent={} target={}:{}",
        conn_id, agent_id, target_host, target_port
    );

    let (mut rd, mut wr) = socket.into_split();
    let sessions_rx = Arc::clone(&sessions);
    let conn_id_rx = conn_id.clone();
    let agent_id_rx = agent_id.to_string();

    let writer_task = tokio::spawn(async move {
        while let Some(chunk) = inbound.recv().await {
            if wr.write_all(&chunk).await.is_err() {
                break;
            }
        }
        let _ = sessions_rx
            .close_tcp_proxy(&agent_id_rx, &conn_id_rx, "client_write_closed")
            .await;
    });

    let mut buf = vec![0u8; 16 * 1024];
    loop {
        let n = rd.read(&mut buf).await?;
        if n == 0 {
            break;
        }
        sessions
            .send_tcp_data(agent_id, &conn_id, buf[..n].to_vec())
            .await?;
    }
    let _ = sessions
        .close_tcp_proxy(agent_id, &conn_id, "client_read_closed")
        .await;
    let _ = writer_task.await;
    Ok(())
}
