use serde::{Deserialize, Serialize};
use std::fs;
use std::path::{Path, PathBuf};

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct TlsConfig {
    pub ca_cert: String,
    pub client_cert: String,
    pub client_key: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ConnectorConfig {
    pub address: String,     // e.g. https://127.0.0.1:9443
    pub server_name: String, // e.g. connector.local
    pub tls: TlsConfig,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ControllerConfig {
    pub address: String,     // e.g. https://127.0.0.1:50051
    pub server_name: String, // e.g. controller.local
    pub tls: TlsConfig,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct AgentConfig {
    pub agent_id: String,
    pub hostname: String,
    pub version: String,
    pub tun_name: String,
    pub state_file: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Config {
    pub controller: ControllerConfig,
    pub connector: ConnectorConfig,
    pub agent: AgentConfig,
}

impl Config {
    pub fn load(path: &str) -> anyhow::Result<Self> {
        let raw = fs::read_to_string(path)?;
        let mut cfg: Self = serde_json::from_str(&raw)?;
        let base = Path::new(path)
            .parent()
            .map(Path::to_path_buf)
            .unwrap_or_else(|| PathBuf::from("."));

        // Resolve relative file paths against the config file directory.
        cfg.controller.tls.ca_cert = resolve_path(&base, &cfg.controller.tls.ca_cert);
        cfg.controller.tls.client_cert = resolve_path(&base, &cfg.controller.tls.client_cert);
        cfg.controller.tls.client_key = resolve_path(&base, &cfg.controller.tls.client_key);
        cfg.connector.tls.ca_cert = resolve_path(&base, &cfg.connector.tls.ca_cert);
        cfg.connector.tls.client_cert = resolve_path(&base, &cfg.connector.tls.client_cert);
        cfg.connector.tls.client_key = resolve_path(&base, &cfg.connector.tls.client_key);
        cfg.agent.state_file = resolve_path(&base, &cfg.agent.state_file);

        if !cfg.connector.address.starts_with("http://") && !cfg.connector.address.starts_with("https://") {
            cfg.connector.address = format!("https://{}", cfg.connector.address);
        }
        if !cfg.controller.address.starts_with("http://") && !cfg.controller.address.starts_with("https://") {
            cfg.controller.address = format!("https://{}", cfg.controller.address);
        }
        Ok(cfg)
    }
}

fn resolve_path(base: &Path, p: &str) -> String {
    let path = Path::new(p);
    if path.is_absolute() {
        path.to_string_lossy().to_string()
    } else {
        base.join(path).to_string_lossy().to_string()
    }
}
