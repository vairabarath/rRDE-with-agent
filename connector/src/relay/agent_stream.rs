use std::collections::HashMap;
use std::collections::hash_map::DefaultHasher;
use std::hash::{Hash, Hasher};
use std::net::{IpAddr, Ipv4Addr, Ipv6Addr};
use std::pin::Pin;
use std::sync::Arc;
use std::time::Duration;
use std::time::{SystemTime, UNIX_EPOCH};

use anyhow::{anyhow, Result};
use log::info;
use tokio::sync::{mpsc, oneshot, RwLock};
use tokio::time::timeout;
use tokio_stream::wrappers::ReceiverStream;
use tokio_stream::Stream;
use tonic::{Request, Response, Status};
use tonic::transport::server::{TcpConnectInfo, TlsConnectInfo};

use crate::agentrelay::agent_relay_service_server::AgentRelayService;
use crate::agentrelay::agent_to_connector::Payload as AgentPayload;
use crate::agentrelay::connector_to_agent::Payload as ConnectorPayload;
use crate::agentrelay::{
    AgentToConnector, ConnectorToAgent, RelayCommandResult, RelayProtectRequest,
    RelayStatus, RelayTcpClose, RelayTcpData, RelayTcpOpen, RelayTunPacket, RelayUnprotectRequest,
};
use crate::relay::tun_bridge::TunBridge;

type OutboundTx = mpsc::Sender<Result<ConnectorToAgent, Status>>;
type PendingTx = oneshot::Sender<Result<(), String>>;
type TcpOpenPendingTx = oneshot::Sender<Result<(), String>>;

#[derive(Clone, Default, Debug)]
pub struct AgentSessionManager {
    sessions: Arc<RwLock<HashMap<String, OutboundTx>>>,
    pending: Arc<RwLock<HashMap<String, PendingTx>>>,
    pending_owner: Arc<RwLock<HashMap<String, String>>>, // command_id -> agent_id
    tcp_open_pending: Arc<RwLock<HashMap<String, TcpOpenPendingTx>>>,
    tcp_inbound: Arc<RwLock<HashMap<String, mpsc::Sender<Vec<u8>>>>>,
    tcp_routing: Arc<RwLock<HashMap<String, String>>>, // connection_id -> agent_id
    tun_bridge: Arc<RwLock<Option<TunBridge>>>,
    tun_agent_id: Arc<RwLock<Option<String>>>,
    tun_routes: Arc<RwLock<HashMap<String, String>>>, // target_ip -> agent_id
    identities: Arc<RwLock<HashMap<String, String>>>, // agent_id -> cert CN
}

impl AgentSessionManager {
    pub fn new() -> Self {
        Self::default()
    }

    pub async fn set_tun_bridge(&self, bridge: Option<TunBridge>, tun_agent_id: Option<String>) {
        *self.tun_bridge.write().await = bridge;
        *self.tun_agent_id.write().await = tun_agent_id;
    }

    pub async fn upsert_tun_route(&self, target_ip: String, agent_id: String) {
        self.tun_routes.write().await.insert(target_ip, agent_id);
    }

    pub async fn remove_tun_route(&self, target_ip: &str) {
        self.tun_routes.write().await.remove(target_ip);
    }

    pub async fn register_agent(&self, agent_id: String, cert_cn: String, tx: OutboundTx) -> Result<()> {
        {
            let mut ids = self.identities.write().await;
            if let Some(existing) = ids.get(&agent_id) {
                if existing != &cert_cn {
                    return Err(anyhow!(
                        "agent identity mismatch for {}: existing_cn={} new_cn={}",
                        agent_id,
                        existing,
                        cert_cn
                    ));
                }
            } else {
                ids.insert(agent_id.clone(), cert_cn);
            }
        }
        info!("agent relay stream registered: agent_id={}", agent_id);
        self.sessions.write().await.insert(agent_id, tx);
        Ok(())
    }

    pub async fn is_agent_connected(&self, agent_id: &str) -> bool {
        self.sessions.read().await.contains_key(agent_id)
    }

    pub async fn unregister_agent(&self, agent_id: &str) {
        self.sessions.write().await.remove(agent_id);
        self.fail_pending_for_agent(agent_id, "agent stream disconnected before command completion")
            .await;
        self.cleanup_agent_tcp(agent_id).await;
        let should_clear = self
            .tun_agent_id
            .read()
            .await
            .as_ref()
            .map(|id| id == agent_id)
            .unwrap_or(false);
        if should_clear {
            *self.tun_agent_id.write().await = None;
        }
        self.tun_routes.write().await.retain(|_, v| v != agent_id);
        info!("agent relay stream unregistered: agent_id={}", agent_id);
    }

    async fn fail_pending_for_agent(&self, agent_id: &str, reason: &str) {
        let cmd_ids: Vec<String> = {
            let owners = self.pending_owner.read().await;
            owners
                .iter()
                .filter_map(|(cmd, owner)| {
                    if owner == agent_id {
                        Some(cmd.clone())
                    } else {
                        None
                    }
                })
                .collect()
        };
        if cmd_ids.is_empty() {
            return;
        }
        let mut pending = self.pending.write().await;
        let mut owners = self.pending_owner.write().await;
        for cmd in cmd_ids {
            owners.remove(&cmd);
            if let Some(tx) = pending.remove(&cmd) {
                let _ = tx.send(Err(reason.to_string()));
            }
        }
    }

    pub async fn complete_command(&self, result: RelayCommandResult) {
        info!(
            "agent relay command result: command_id={} status={} error={}",
            result.command_id,
            result.status,
            result.error_message
        );
        let tx = self.pending.write().await.remove(&result.command_id);
        self.pending_owner.write().await.remove(&result.command_id);
        if let Some(tx) = tx {
            let status = RelayStatus::try_from(result.status).unwrap_or(RelayStatus::Failed);
            match status {
                RelayStatus::Success => {
                    let _ = tx.send(Ok(()));
                }
                _ => {
                    let msg = if result.error_message.is_empty() {
                        "agent relay failed".to_string()
                    } else {
                        result.error_message
                    };
                    let _ = tx.send(Err(msg));
                }
            }
        }
    }

    async fn cleanup_agent_tcp(&self, agent_id: &str) {
        let keys: Vec<String> = {
            let routing = self.tcp_routing.read().await;
            routing
                .iter()
                .filter_map(|(k, v)| if v == agent_id { Some(k.clone()) } else { None })
                .collect()
        };
        let mut routing = self.tcp_routing.write().await;
        let mut inbound = self.tcp_inbound.write().await;
        let mut opens = self.tcp_open_pending.write().await;
        for k in keys {
            routing.remove(&k);
            inbound.remove(&k);
            if let Some(tx) = opens.remove(&k) {
                let _ = tx.send(Err("agent disconnected before tcp open".to_string()));
            }
        }
    }

    pub async fn send_protect(
        &self,
        agent_id: &str,
        command_id: &str,
        resource_id: &str,
        port: u32,
        protocol: &str,
        interface_name: &str,
    ) -> Result<()> {
        let tx = self
            .sessions
            .read()
            .await
            .get(agent_id)
            .cloned()
            .ok_or_else(|| anyhow!("agent stream not connected: {}", agent_id))?;
        info!(
            "relay dispatch protect: agent_id={} command_id={} port={} protocol={}",
            agent_id, command_id, port, protocol
        );

        let (done_tx, done_rx) = oneshot::channel();
        self.pending
            .write()
            .await
            .insert(command_id.to_string(), done_tx);
        self.pending_owner
            .write()
            .await
            .insert(command_id.to_string(), agent_id.to_string());

        let msg = ConnectorToAgent {
            payload: Some(ConnectorPayload::Protect(RelayProtectRequest {
                command_id: command_id.to_string(),
                resource_id: resource_id.to_string(),
                agent_id: agent_id.to_string(),
                port,
                protocol: protocol.to_string(),
                interface_name: interface_name.to_string(),
            })),
        };

        if tx.send(Ok(msg)).await.is_err() {
            self.pending.write().await.remove(command_id);
            self.pending_owner.write().await.remove(command_id);
            return Err(anyhow!("failed to send protect command to agent stream"));
        }

        match timeout(Duration::from_secs(30), done_rx).await {
            Ok(Ok(Ok(()))) => Ok(()),
            Ok(Ok(Err(e))) => Err(anyhow!(e)),
            Ok(Err(_)) => Err(anyhow!("agent stream dropped before command completion")),
            Err(_) => {
                self.pending.write().await.remove(command_id);
                self.pending_owner.write().await.remove(command_id);
                Err(anyhow!("timeout waiting for agent command result"))
            }
        }
    }

    pub async fn send_unprotect(
        &self,
        agent_id: &str,
        command_id: &str,
        resource_id: &str,
        port: u32,
    ) -> Result<()> {
        let tx = self
            .sessions
            .read()
            .await
            .get(agent_id)
            .cloned()
            .ok_or_else(|| anyhow!("agent stream not connected: {}", agent_id))?;
        info!(
            "relay dispatch unprotect: agent_id={} command_id={} port={}",
            agent_id, command_id, port
        );

        let (done_tx, done_rx) = oneshot::channel();
        self.pending
            .write()
            .await
            .insert(command_id.to_string(), done_tx);
        self.pending_owner
            .write()
            .await
            .insert(command_id.to_string(), agent_id.to_string());

        let msg = ConnectorToAgent {
            payload: Some(ConnectorPayload::Unprotect(RelayUnprotectRequest {
                command_id: command_id.to_string(),
                resource_id: resource_id.to_string(),
                agent_id: agent_id.to_string(),
                port,
            })),
        };

        if tx.send(Ok(msg)).await.is_err() {
            self.pending.write().await.remove(command_id);
            self.pending_owner.write().await.remove(command_id);
            return Err(anyhow!("failed to send unprotect command to agent stream"));
        }

        match timeout(Duration::from_secs(30), done_rx).await {
            Ok(Ok(Ok(()))) => Ok(()),
            Ok(Ok(Err(e))) => Err(anyhow!(e)),
            Ok(Err(_)) => Err(anyhow!("agent stream dropped before command completion")),
            Err(_) => {
                self.pending.write().await.remove(command_id);
                self.pending_owner.write().await.remove(command_id);
                Err(anyhow!("timeout waiting for agent command result"))
            }
        }
    }

    pub async fn open_tcp_proxy(
        &self,
        agent_id: &str,
        target_host: &str,
        target_port: u32,
    ) -> Result<(String, mpsc::Receiver<Vec<u8>>)> {
        let tx = self
            .sessions
            .read()
            .await
            .get(agent_id)
            .cloned()
            .ok_or_else(|| anyhow!("agent stream not connected: {}", agent_id))?;

        let connection_id = format!(
            "tcp-{}-{}",
            std::process::id(),
            SystemTime::now()
                .duration_since(UNIX_EPOCH)
                .map(|d| d.as_nanos())
                .unwrap_or(0)
        );
        let (opened_tx, opened_rx) = oneshot::channel();
        let (in_tx, in_rx) = mpsc::channel(128);
        self.tcp_open_pending
            .write()
            .await
            .insert(connection_id.clone(), opened_tx);
        self.tcp_inbound
            .write()
            .await
            .insert(connection_id.clone(), in_tx);
        self.tcp_routing
            .write()
            .await
            .insert(connection_id.clone(), agent_id.to_string());

        let msg = ConnectorToAgent {
            payload: Some(ConnectorPayload::TcpOpen(RelayTcpOpen {
                connection_id: connection_id.clone(),
                target_host: target_host.to_string(),
                target_port,
            })),
        };
        if tx.send(Ok(msg)).await.is_err() {
            self.tcp_open_pending.write().await.remove(&connection_id);
            self.tcp_inbound.write().await.remove(&connection_id);
            self.tcp_routing.write().await.remove(&connection_id);
            return Err(anyhow!("failed to send tcp_open to agent stream"));
        }

        match timeout(Duration::from_secs(15), opened_rx).await {
            Ok(Ok(Ok(()))) => Ok((connection_id, in_rx)),
            Ok(Ok(Err(e))) => {
                self.tcp_inbound.write().await.remove(&connection_id);
                self.tcp_routing.write().await.remove(&connection_id);
                Err(anyhow!(e))
            }
            Ok(Err(_)) => {
                self.tcp_inbound.write().await.remove(&connection_id);
                self.tcp_routing.write().await.remove(&connection_id);
                Err(anyhow!("agent stream dropped before tcp open completion"))
            }
            Err(_) => {
                self.tcp_open_pending.write().await.remove(&connection_id);
                self.tcp_inbound.write().await.remove(&connection_id);
                self.tcp_routing.write().await.remove(&connection_id);
                Err(anyhow!("timeout waiting for tcp open completion"))
            }
        }
    }

    pub async fn send_tcp_data(
        &self,
        agent_id: &str,
        connection_id: &str,
        data: Vec<u8>,
    ) -> Result<()> {
        let tx = self
            .sessions
            .read()
            .await
            .get(agent_id)
            .cloned()
            .ok_or_else(|| anyhow!("agent stream not connected: {}", agent_id))?;
        tx.send(Ok(ConnectorToAgent {
            payload: Some(ConnectorPayload::TcpData(RelayTcpData {
                connection_id: connection_id.to_string(),
                data,
            })),
        }))
        .await
        .map_err(|_| anyhow!("failed to send tcp_data to agent stream"))
    }

    pub async fn close_tcp_proxy(
        &self,
        agent_id: &str,
        connection_id: &str,
        reason: &str,
    ) -> Result<()> {
        self.tcp_open_pending.write().await.remove(connection_id);
        self.tcp_inbound.write().await.remove(connection_id);
        self.tcp_routing.write().await.remove(connection_id);
        let tx = self
            .sessions
            .read()
            .await
            .get(agent_id)
            .cloned()
            .ok_or_else(|| anyhow!("agent stream not connected: {}", agent_id))?;
        tx.send(Ok(ConnectorToAgent {
            payload: Some(ConnectorPayload::TcpClose(RelayTcpClose {
                connection_id: connection_id.to_string(),
                reason: reason.to_string(),
            })),
        }))
        .await
        .map_err(|_| anyhow!("failed to send tcp_close to agent stream"))
    }

    pub async fn handle_tcp_opened(
        &self,
        connection_id: String,
        success: bool,
        error_message: String,
    ) {
        if let Some(tx) = self.tcp_open_pending.write().await.remove(&connection_id) {
            if success {
                let _ = tx.send(Ok(()));
            } else {
                let _ = tx.send(Err(if error_message.is_empty() {
                    "tcp open failed".to_string()
                } else {
                    error_message
                }));
            }
        }
    }

    pub async fn handle_tcp_data(&self, connection_id: String, data: Vec<u8>) {
        if let Some(tx) = self.tcp_inbound.read().await.get(&connection_id).cloned() {
            let _ = tx.send(data).await;
        }
    }

    pub async fn handle_tcp_close(&self, connection_id: String, reason: String) {
        info!(
            "agent relay tcp close: connection_id={} reason={}",
            connection_id, reason
        );
        self.tcp_open_pending.write().await.remove(&connection_id);
        self.tcp_inbound.write().await.remove(&connection_id);
        self.tcp_routing.write().await.remove(&connection_id);
    }

    pub async fn handle_tun_packet(&self, packet: Vec<u8>) {
        if let Some(bridge) = self.tun_bridge.read().await.clone() {
            let _ = bridge.write_packet(packet).await;
        }
    }

    pub async fn send_tun_packet_to_agent(&self, packet: Vec<u8>) -> Result<()> {
        let mut dst_for_cleanup: Option<String> = None;
        let agent_id = if let Some(static_agent) = self.tun_agent_id.read().await.clone() {
            static_agent
        } else {
            let dst = extract_packet_dst_ip(&packet)
                .ok_or_else(|| anyhow!("unable to parse destination IP from tun packet"))?;
            dst_for_cleanup = Some(dst.clone());
            if let Some(agent_id) = self.tun_routes.read().await.get(&dst).cloned() {
                agent_id
            } else if is_non_forwardable_group(&dst) {
                // Ignore local multicast/broadcast chatter emitted to TUN.
                return Ok(());
            } else {
                return Err(anyhow!("no tun route found for destination {}", dst));
            }
        };
        let tx = self
            .sessions
            .read()
            .await
            .get(&agent_id)
            .cloned()
            .ok_or_else(|| anyhow!("tun agent stream not connected: {}", agent_id));
        let tx = match tx {
            Ok(tx) => tx,
            Err(e) => {
                if let Some(dst) = dst_for_cleanup {
                    self.tun_routes.write().await.remove(&dst);
                }
                return Err(e);
            }
        };
        tx.send(Ok(ConnectorToAgent {
            payload: Some(ConnectorPayload::TunPacket(RelayTunPacket { packet })),
        }))
        .await
        .map_err(|_| anyhow!("failed to send tun packet to agent"))
    }
}

fn extract_packet_dst_ip(packet: &[u8]) -> Option<String> {
    let version = packet.first().map(|b| b >> 4)?;
    match version {
        4 => {
            if packet.len() < 20 {
                return None;
            }
            let ip = Ipv4Addr::new(packet[16], packet[17], packet[18], packet[19]);
            Some(IpAddr::V4(ip).to_string())
        }
        6 => {
            if packet.len() < 40 {
                return None;
            }
            let mut bytes = [0u8; 16];
            bytes.copy_from_slice(&packet[24..40]);
            Some(IpAddr::V6(Ipv6Addr::from(bytes)).to_string())
        }
        _ => None,
    }
}

fn is_non_forwardable_group(dst: &str) -> bool {
    match dst.parse::<IpAddr>() {
        Ok(IpAddr::V4(ip)) => ip.is_multicast() || ip == Ipv4Addr::new(255, 255, 255, 255),
        Ok(IpAddr::V6(ip)) => ip.is_multicast(),
        Err(_) => false,
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn ipv4_packet_with_dst(a: u8, b: u8, c: u8, d: u8) -> Vec<u8> {
        let mut p = vec![0u8; 20];
        p[0] = 0x45; // IPv4 + IHL=5
        p[16] = a;
        p[17] = b;
        p[18] = c;
        p[19] = d;
        p
    }

    #[tokio::test]
    async fn stale_tun_route_is_removed_when_agent_not_connected() {
        let mgr = AgentSessionManager::new();
        mgr.upsert_tun_route("10.77.0.9".to_string(), "agent-stale".to_string())
            .await;

        let err = mgr
            .send_tun_packet_to_agent(ipv4_packet_with_dst(10, 77, 0, 9))
            .await
            .expect_err("expected failure for disconnected agent");
        assert!(err.to_string().contains("tun agent stream not connected"));

        let routes = mgr.tun_routes.read().await;
        assert!(!routes.contains_key("10.77.0.9"));
    }

    #[tokio::test]
    async fn multicast_is_ignored_without_route() {
        let mgr = AgentSessionManager::new();
        let res = mgr
            .send_tun_packet_to_agent(ipv4_packet_with_dst(224, 0, 0, 251))
            .await;
        assert!(res.is_ok(), "multicast should be ignored, got: {res:?}");
    }
}

#[derive(Clone)]
pub struct AgentRelayServer {
    sessions: AgentSessionManager,
}

impl AgentRelayServer {
    pub fn new(sessions: AgentSessionManager) -> Self {
        Self { sessions }
    }
}

type OutboundStream = Pin<Box<dyn Stream<Item = Result<ConnectorToAgent, Status>> + Send>>;

#[tonic::async_trait]
impl AgentRelayService for AgentRelayServer {
    type StreamAgentStream = OutboundStream;

    async fn stream_agent(
        &self,
        request: Request<tonic::Streaming<AgentToConnector>>,
    ) -> Result<Response<Self::StreamAgentStream>, Status> {
        let cert_identity = extract_peer_identity(&request)
            .ok_or_else(|| Status::unauthenticated("missing client certificate"))?;

        let mut inbound = request.into_inner();

        let first = inbound
            .message()
            .await?
            .ok_or_else(|| Status::invalid_argument("expected hello message"))?;

        let agent_id = match first.payload {
            Some(AgentPayload::Hello(h)) if !h.agent_id.is_empty() => h.agent_id,
            _ => return Err(Status::invalid_argument("first message must be hello with agent_id")),
        };

        let (out_tx, out_rx) = mpsc::channel::<Result<ConnectorToAgent, Status>>(64);
        self.sessions
            .register_agent(agent_id.clone(), cert_identity, out_tx)
            .await
            .map_err(|e| Status::permission_denied(e.to_string()))?;
        info!("agent relay hello accepted: agent_id={}", agent_id);
        if let Ok(tun_agent_id) = std::env::var("CONNECTOR_TUN_AGENT_ID") {
            if tun_agent_id == agent_id {
                *self.sessions.tun_agent_id.write().await = Some(agent_id.clone());
                info!("connector tun path bound to agent_id={}", agent_id);
            }
        }

        let sessions = self.sessions.clone();
        tokio::spawn(async move {
            loop {
                match inbound.message().await {
                    Ok(Some(msg)) => match msg.payload {
                        Some(AgentPayload::CommandResult(result)) => {
                            sessions.complete_command(result).await;
                        }
                        Some(AgentPayload::TcpOpened(opened)) => {
                            sessions
                                .handle_tcp_opened(
                                    opened.connection_id,
                                    opened.success,
                                    opened.error_message,
                                )
                                .await;
                        }
                        Some(AgentPayload::TcpData(data)) => {
                            sessions
                                .handle_tcp_data(data.connection_id, data.data)
                                .await;
                        }
                        Some(AgentPayload::TcpClose(close)) => {
                            sessions
                                .handle_tcp_close(close.connection_id, close.reason)
                                .await;
                        }
                        Some(AgentPayload::TunPacket(pkt)) => {
                            sessions.handle_tun_packet(pkt.packet).await;
                        }
                        Some(AgentPayload::Heartbeat(_)) => {}
                        Some(AgentPayload::Hello(_)) => {}
                        None => {}
                    },
                    Ok(None) => break,
                    Err(_) => break,
                }
            }
            sessions.unregister_agent(&agent_id).await;
        });

        Ok(Response::new(Box::pin(ReceiverStream::new(out_rx)) as Self::StreamAgentStream))
    }
}

fn extract_peer_identity(request: &Request<tonic::Streaming<AgentToConnector>>) -> Option<String> {
    let tls_info = request
        .extensions()
        .get::<TlsConnectInfo<TcpConnectInfo>>()?;
    let certs = tls_info.peer_certs()?;
    let first = certs.first()?;
    let bytes = first.get_ref();
    if bytes.is_empty() {
        return None;
    }
    let mut hasher = DefaultHasher::new();
    bytes.hash(&mut hasher);
    Some(format!("certfp-{:x}", hasher.finish()))
}
