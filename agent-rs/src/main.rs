mod config;
mod controller;
mod connector;
mod enrollment;
mod enforcer;
mod state;
mod tun;

use anyhow::Result;
use config::Config;
use enforcer::FirewallEnforcer;
use log::{error, info, warn};
use std::env;
use std::sync::Arc;
use tokio::sync::{watch, Mutex};

#[tokio::main]
async fn main() -> Result<()> {
    env_logger::init();

    let config_path = env::var("ZTNA_AGENT_RS_CONFIG").unwrap_or_else(|_| "config.json".to_string());
    let cfg = Config::load(&config_path)?;
    enrollment::ensure_agent_identity(&cfg).await?;
    let skip_system = std::env::var("ZTNA_AGENT_RS_SKIP_SYSTEM")
        .map(|v| matches!(v.as_str(), "1" | "true" | "TRUE" | "yes" | "YES"))
        .unwrap_or(false);

    if std::env::var("USER").unwrap_or_default() != "root" {
        warn!("agent-rs may not have root privileges; firewall operations can fail");
    }
    if skip_system {
        warn!("ZTNA_AGENT_RS_SKIP_SYSTEM enabled: running without system ip/nft changes");
    }

    info!("ztna-agent-rs starting");
    info!("  controller: {}", cfg.controller.address);
    info!("  connector: {}", cfg.connector.address);
    info!("  configured_agent_id: {}", cfg.agent.agent_id);
    info!("  tun: {}", cfg.agent.tun_name);

    let st = state::AgentState::load(&cfg.agent.state_file);
    let enforcer = FirewallEnforcer::new(cfg.agent.tun_name.clone());
    let tun = tun::TunManager::new(cfg.agent.tun_name.clone());

    tun.create()?;
    let tun_device = tun.open()?;

    // Best-effort restore.
    for p in st.protected_ports.clone() {
        if let Err(e) = enforcer.protect_port(p.port, &p.protocol) {
            warn!("failed to restore protected port {}: {}", p.port, e);
        }
    }
    st.save(&cfg.agent.state_file)?;

    let runtime_agent_id = controller::register_until_success(&cfg).await?;
    info!("  runtime_agent_id: {}", runtime_agent_id);

    let shared_state = Arc::new(Mutex::new(st));
    let (stop_tx, stop_rx) = watch::channel(false);

    let cfg_for_loop = cfg.clone();
    let cfg_for_status = cfg.clone();
    let enforcer_for_loop = enforcer.clone();
    let state_for_loop = Arc::clone(&shared_state);
    let state_for_status = Arc::clone(&shared_state);
    let runtime_agent_id_for_status = runtime_agent_id.clone();
    let stop_rx_status = stop_rx.clone();
    let loop_task = tokio::spawn(async move {
        if let Err(e) =
            connector::run_connector_loop(
                cfg_for_loop,
                runtime_agent_id,
                enforcer_for_loop,
                state_for_loop,
                tun_device,
                stop_rx,
            )
                .await
        {
            error!("agent-rs loop ended: {}", e);
        }
    });
    let status_task = tokio::spawn(async move {
        if let Err(e) = controller::report_status_loop(
            cfg_for_status,
            runtime_agent_id_for_status,
            state_for_status,
            stop_rx_status,
        )
        .await
        {
            error!("agent-rs status loop ended: {}", e);
        }
    });

    tokio::signal::ctrl_c().await?;
    info!("shutdown signal received");
    let _ = stop_tx.send(true);
    let _ = loop_task.await;
    let _ = status_task.await;

    if let Err(e) = enforcer.cleanup_all() {
        warn!("firewall cleanup failed: {}", e);
    }
    if let Err(e) = tun.destroy() {
        warn!("tun cleanup failed: {}", e);
    }

    Ok(())
}
