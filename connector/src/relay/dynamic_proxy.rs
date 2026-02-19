use anyhow::{anyhow, Result};
use log::{error, info, warn};
use serde::Deserialize;
use std::collections::HashMap;
use std::process::Command;
use std::sync::Arc;
use tokio::task::JoinHandle;
use tokio::sync::RwLock;
use tokio::time::{sleep, Duration};

use crate::relay::agent_stream::AgentSessionManager;
use crate::relay::tcp_proxy::run_single_listener;

#[derive(Debug, Clone)]
pub struct RouteEntry {
    pub resource_id: String,
    pub agent_id: String,
    pub target_ip: String,
    pub target_host: String,
    pub target_port: u32,
}

pub type SharedRoutes = Arc<RwLock<HashMap<String, RouteEntry>>>;

#[derive(Debug, Deserialize, Clone)]
struct ResourceRow {
    #[serde(alias = "ID", alias = "id")]
    id: String,
    #[serde(alias = "AgentID", alias = "agent_id")]
    agent_id: Option<String>,
    #[serde(alias = "IP", alias = "ip")]
    ip: String,
    #[serde(alias = "Port", alias = "port")]
    port: u32,
}

#[derive(Debug, Deserialize)]
struct ListResourcesResponse {
    resources: Vec<ResourceRow>,
}

struct Binding {
    listen_port: u16,
    handle: JoinHandle<()>,
}

pub async fn maybe_run_dynamic_proxy(
    sessions: Arc<AgentSessionManager>,
    routes: SharedRoutes,
) -> Result<()> {
    if !env_flag("CONNECTOR_DYNAMIC_PROXY") {
        return Ok(());
    }
    let controller_api = std::env::var("CONNECTOR_CONTROLLER_API")
        .unwrap_or_else(|_| "http://127.0.0.1:8080".to_string());
    let connector_id =
        std::env::var("CONNECTOR_ID").unwrap_or_else(|_| "connector.local".to_string());
    let bind_host =
        std::env::var("CONNECTOR_PROXY_BIND_HOST").unwrap_or_else(|_| "0.0.0.0".to_string());
    let base_port: u16 = std::env::var("CONNECTOR_PROXY_BASE_PORT")
        .ok()
        .and_then(|v| v.parse().ok())
        .unwrap_or(20000);
    let target_mode = std::env::var("CONNECTOR_PROXY_TARGET_MODE")
        .unwrap_or_else(|_| "loopback".to_string())
        .to_lowercase();

    info!(
        "dynamic proxy enabled: controller_api={} connector_id={} bind_host={} base_port={} target_mode={}",
        controller_api, connector_id, bind_host, base_port, target_mode
    );

    let mut bindings: HashMap<String, Binding> = HashMap::new();
    loop {
        match fetch_resources(&controller_api, &connector_id) {
            Ok(rows) => {
                let mut seen: HashMap<String, bool> = HashMap::new();
                for row in rows {
                    let Some(agent_id) = row.agent_id.clone() else {
                        continue;
                    };
                    if !sessions.is_agent_connected(&agent_id).await {
                        continue;
                    }
                    let target_host = if target_mode == "resource_ip" {
                        row.ip.clone()
                    } else {
                        "127.0.0.1".to_string()
                    };
                    seen.insert(row.id.clone(), true);
                    routes.write().await.insert(
                        row.id.clone(),
                        RouteEntry {
                            resource_id: row.id.clone(),
                            agent_id: agent_id.clone(),
                            target_ip: row.ip.clone(),
                            target_host: target_host.clone(),
                            target_port: row.port,
                        },
                    );
                    sessions
                        .upsert_tun_route(row.ip.clone(), agent_id.clone())
                        .await;
                    if env_flag("CONNECTOR_TUN_MODE") {
                        let tun_name = std::env::var("CONNECTOR_TUN_NAME")
                            .unwrap_or_else(|_| "ztna-c0".to_string());
                        let _ = run_ip(&["route", "replace", &format!("{}/32", row.ip), "dev", &tun_name]);
                    }
                    if bindings.contains_key(&row.id) {
                        continue;
                    }
                    let listen_port = compute_port(base_port, &row.id);
                    let listen_addr = format!("{}:{}", bind_host, listen_port);
                    let sessions_clone = Arc::clone(&sessions);
                    let row_id = row.id.clone();
                    let agent_id_clone = agent_id.clone();
                    let target_host_clone = target_host.clone();
                    let handle = tokio::spawn(async move {
                        if let Err(e) = run_single_listener(
                            sessions_clone,
                            &listen_addr,
                            &agent_id_clone,
                            &target_host_clone,
                            row.port,
                        )
                        .await
                        {
                            error!(
                                "dynamic listener failed: resource_id={} listen={} err={}",
                                row_id, listen_addr, e
                            );
                        }
                    });
                    bindings.insert(
                        row.id.clone(),
                        Binding {
                            listen_port,
                            handle,
                        },
                    );
                    info!(
                        "dynamic proxy resource route: resource_id={} agent_id={} target={}:{} listen_port={}",
                        row.id, agent_id, target_host, row.port, listen_port
                    );
                }

                let stale: Vec<String> = bindings
                    .keys()
                    .filter(|k| !seen.contains_key(*k))
                    .cloned()
                    .collect();
                for k in stale {
                    if let Some(b) = bindings.remove(&k) {
                        b.handle.abort();
                        if env_flag("CONNECTOR_TUN_MODE") {
                            if let Some(entry) = routes.read().await.get(&k).cloned() {
                                let tun_name = std::env::var("CONNECTOR_TUN_NAME")
                                    .unwrap_or_else(|_| "ztna-c0".to_string());
                                let _ = run_ip(&["route", "del", &format!("{}/32", entry.target_ip), "dev", &tun_name]);
                                sessions.remove_tun_route(&entry.target_ip).await;
                            }
                        }
                        routes.write().await.remove(&k);
                        info!(
                            "dynamic proxy resource route removed: resource_id={} listen_port={}",
                            k, b.listen_port
                        );
                    }
                }
            }
            Err(e) => {
                warn!("dynamic proxy poll failed: {}", e);
            }
        }
        sleep(Duration::from_secs(5)).await;
    }
}

fn fetch_resources(controller_api: &str, connector_id: &str) -> Result<Vec<ResourceRow>> {
    let url = format!(
        "{}/api/resources?status=PROTECTED&connector_id={}",
        controller_api.trim_end_matches('/'),
        connector_id
    );
    let output = Command::new("curl")
        .args(["-sS", &url])
        .output()
        .map_err(|e| anyhow!("curl failed: {}", e))?;
    if !output.status.success() {
        return Err(anyhow!(
            "curl status={} stderr={}",
            output.status,
            String::from_utf8_lossy(&output.stderr)
        ));
    }
    let body = String::from_utf8_lossy(&output.stdout).to_string();
    let parsed: ListResourcesResponse =
        serde_json::from_str(&body).map_err(|e| anyhow!("parse resources json: {}", e))?;
    Ok(parsed.resources)
}

fn compute_port(base: u16, resource_id: &str) -> u16 {
    let mut acc: u32 = 0;
    for b in resource_id.as_bytes() {
        acc = acc.wrapping_mul(131).wrapping_add(*b as u32);
    }
    base.saturating_add((acc % 10000) as u16)
}

fn env_flag(name: &str) -> bool {
    std::env::var(name)
        .map(|v| matches!(v.as_str(), "1" | "true" | "TRUE" | "yes" | "YES"))
        .unwrap_or(false)
}

fn run_ip(args: &[&str]) -> Result<()> {
    let output = Command::new("ip").args(args).output()?;
    if !output.status.success() {
        return Err(anyhow!(
            "ip command failed (ip {}): {}",
            args.join(" "),
            String::from_utf8_lossy(&output.stderr)
        ));
    }
    Ok(())
}
