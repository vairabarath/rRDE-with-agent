use serde::{Deserialize, Serialize};
use std::fs;
use std::path::Path;

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ProtectedPort {
    pub port: u32,
    pub protocol: String,
    pub command_id: String,
}

#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct AgentState {
    pub protected_ports: Vec<ProtectedPort>,
}

impl AgentState {
    pub fn load(path: &str) -> Self {
        let p = Path::new(path);
        if !p.exists() {
            return Self::default();
        }

        match fs::read_to_string(path) {
            Ok(raw) => serde_json::from_str(&raw).unwrap_or_default(),
            Err(_) => Self::default(),
        }
    }

    pub fn save(&self, path: &str) -> anyhow::Result<()> {
        let raw = serde_json::to_string_pretty(self)?;
        if let Some(parent) = Path::new(path).parent() {
            std::fs::create_dir_all(parent)?;
        }
        fs::write(path, raw)?;
        Ok(())
    }

    pub fn add_protected_port(&mut self, port: u32, protocol: String, command_id: String) {
        if self.protected_ports.iter().any(|p| p.port == port) {
            return;
        }
        self.protected_ports.push(ProtectedPort {
            port,
            protocol,
            command_id,
        });
    }

    pub fn remove_protected_port(&mut self, port: u32) {
        self.protected_ports.retain(|p| p.port != port);
    }
}
