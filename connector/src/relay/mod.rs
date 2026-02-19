pub mod access_gateway;
pub mod agent_stream;
pub mod dynamic_proxy;
pub mod tcp_proxy;
pub mod tun_bridge;

use anyhow::{anyhow, Result};
use log::info;
use std::env;
use std::sync::Arc;

use crate::relay::agent_stream::AgentSessionManager;

#[derive(Clone, Copy, Debug)]
pub enum RelayMode {
    MockSuccess,
    MockFail,
    GrpcAgent,
}

impl RelayMode {
    pub fn from_env() -> Self {
        match env::var("CONNECTOR_RELAY_MODE")
            .unwrap_or_else(|_| "grpc-agent".to_string())
            .to_lowercase()
            .as_str()
        {
            "mock-fail" => RelayMode::MockFail,
            "grpc-agent" => RelayMode::GrpcAgent,
            _ => RelayMode::MockSuccess,
        }
    }
}

#[derive(Clone, Debug)]
pub struct RelayExecutor {
    mode: RelayMode,
    sessions: Arc<AgentSessionManager>,
}

impl RelayExecutor {
    pub fn new_from_env(sessions: Arc<AgentSessionManager>) -> Self {
        let mode = RelayMode::from_env();
        info!("relay executor initialized with mode={:?}", mode);
        Self { mode, sessions }
    }

    pub async fn protect(
        &self,
        command_id: &str,
        agent_id: &str,
        resource_id: &str,
        port: u32,
        protocol: &str,
        interface_name: &str,
    ) -> Result<()> {
        match self.mode {
            RelayMode::MockSuccess => {
                info!(
                    "relay protect (mock-success): agent={} resource={} port={} protocol={} iface={}",
                    agent_id, resource_id, port, protocol, interface_name
                );
                Ok(())
            }
            RelayMode::MockFail => Err(anyhow!(
                "mock failure: protect relay rejected for agent={} port={}",
                agent_id,
                port
            )),
            RelayMode::GrpcAgent => self
                .sessions
                .send_protect(agent_id, command_id, resource_id, port, protocol, interface_name)
                .await,
        }
    }

    pub async fn unprotect(
        &self,
        command_id: &str,
        agent_id: &str,
        resource_id: &str,
        port: u32,
    ) -> Result<()> {
        match self.mode {
            RelayMode::MockSuccess => {
                info!(
                    "relay unprotect (mock-success): agent={} resource={} port={}",
                    agent_id, resource_id, port
                );
                Ok(())
            }
            RelayMode::MockFail => Err(anyhow!(
                "mock failure: unprotect relay rejected for agent={} port={}",
                agent_id,
                port
            )),
            RelayMode::GrpcAgent => self
                .sessions
                .send_unprotect(agent_id, command_id, resource_id, port)
                .await,
        }
    }
}
