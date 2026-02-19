use std::fs;
use std::time::{Duration, SystemTime, UNIX_EPOCH};

use anyhow::Result;
use log::info;
use tokio::sync::mpsc;
use tokio::task;
use tokio::time::interval;
use tokio_stream::wrappers::ReceiverStream;
use tonic::transport::{Certificate, Channel, ClientTlsConfig, Identity};
use tonic::Request;

// ---- internal modules ----
use crate::command::{DiscoveryRequest, Limits};
use crate::controlplane::Heartbeat;
use crate::rde::execute_scan;
use crate::relay::RelayExecutor;

// ---- proto imports ----
use crate::controlplane::connector_to_controller::Payload as CtrlPayload;
use crate::controlplane::controller_to_connector::Payload as CtrlInPayload;
use crate::controlplane::{
    control_plane_client::ControlPlaneClient, ConnectorHello, ConnectorToController,
    CommandResult, DiscoveredResource as PbResource, ScanReport,
};

pub async fn run_connector(
    controller_addr: String,
    connector_id: String,
    relay: RelayExecutor,
) -> Result<()> {
    info!("Connecting To = {}", controller_addr);
    let controller_server_name = std::env::var("CONNECTOR_CONTROLLER_SERVER_NAME")
        .unwrap_or_else(|_| "controller.local".to_string());
    let ca_cert_path =
        std::env::var("CONNECTOR_CA_CERT").unwrap_or_else(|_| "certs/workspace-ca.crt".to_string());
    let client_cert_path = std::env::var("CONNECTOR_CLIENT_CERT")
        .unwrap_or_else(|_| "certs/connector.crt".to_string());
    let client_key_path =
        std::env::var("CONNECTOR_CLIENT_KEY").unwrap_or_else(|_| "certs/connector.key".to_string());

    // ---- load certs ----
    let ca_cert = fs::read(ca_cert_path)?;
    let client_cert = fs::read(client_cert_path)?;
    let client_key = fs::read(client_key_path)?;

    let tls = ClientTlsConfig::new()
        .ca_certificate(Certificate::from_pem(ca_cert))
        .identity(Identity::from_pem(client_cert, client_key))
        .domain_name(controller_server_name);

    // ---- gRPC channel ----
    let channel = Channel::from_shared(controller_addr)?
        .tls_config(tls)?
        .connect()
        .await?;

    let mut client = ControlPlaneClient::new(channel);

    // ---- outbound stream (connector → controller) ----
    let (tx, rx) = mpsc::channel(32);
    let outbound = ReceiverStream::new(rx);

    // ---- open bidi stream ----
    let response = client.stream(Request::new(outbound)).await?;
    let mut inbound = response.into_inner();

    // ---- send HELLO ----
    tx.send(ConnectorToController {
        payload: Some(CtrlPayload::Hello(ConnectorHello {
            connector_id: connector_id.clone(),
            version: "0.1.0".into(),
        })),
    })
    .await?;

    info!("connector registered with controller");

    // ---- start heartbeats ----
    let heartbeat_tx = tx.clone();
    tokio::spawn(async move {
        let mut ticker = interval(Duration::from_secs(10));

        loop {
            ticker.tick().await;

            let ts = SystemTime::now()
                .duration_since(UNIX_EPOCH)
                .unwrap()
                .as_secs() as i64;
            info!("heartbeat sent");

            if heartbeat_tx
                .send(ConnectorToController {
                    payload: Some(CtrlPayload::Heartbeat(Heartbeat { timestamp: ts })),
                })
                .await
                .is_err()
            {
                break;
            }
        }
    });

    // ---- receive controller commands ----
    while let Some(msg) = inbound.message().await? {
        match msg.payload {
            Some(CtrlInPayload::Scan(scan)) => {
                info!("received scan command {} for CIDRs: {:?}, ports: {:?}", 
                      scan.command_id, scan.cidrs, scan.ports);

                let connector_id = connector_id.clone();
                let tx = tx.clone();

                task::spawn_blocking(move || {
                    let req = DiscoveryRequest {
                        request_id: scan.command_id.clone(),
                        targets: scan.cidrs.clone(),
                        ports: scan.ports.iter().map(|p| *p as u16).collect(),
                        limits: Limits {
                            max_targets: scan.max_hosts,
                            timeout_sec: scan.timeout_sec as u64,
                        },
                    };

                    info!("starting scan execution for {}", scan.command_id);
                    let results = execute_scan(req, &connector_id);
                    info!("scan {} completed with {} results", scan.command_id, results.len());

                    let resources: Vec<PbResource> = results
                        .into_iter()
                        .map(|r| PbResource {
                            ip: r.ip.to_string(),
                            port: r.port as u32,
                            protocol: r.protocol.to_string(),
                        })
                        .collect();

                    let finished_at = SystemTime::now()
                        .duration_since(UNIX_EPOCH)
                        .unwrap()
                        .as_secs() as i64;

                    info!("sending report for scan {} with {} resources", scan.command_id, resources.len());
                    let _ = tx.blocking_send(ConnectorToController {
                        payload: Some(CtrlPayload::Report(ScanReport {
                            command_id: scan.command_id,
                            finished_at,
                            resources,
                        })),
                    });
                });
            }
            Some(CtrlInPayload::Protect(protect)) => {
                info!("received protect relay command {} for agent={} port={}", protect.command_id, protect.agent_id, protect.port);
                let ts = SystemTime::now()
                    .duration_since(UNIX_EPOCH)
                    .unwrap()
                    .as_secs() as i64;
                let status = match relay.protect(
                    &protect.command_id,
                    &protect.agent_id,
                    &protect.resource_id,
                    protect.port,
                    &protect.protocol,
                    &protect.interface_name,
                ).await {
                    Ok(()) => (1, String::new()), // RELAY_COMMAND_STATUS_SUCCESS
                    Err(e) => (2, e.to_string()), // RELAY_COMMAND_STATUS_FAILED
                };

                tx.send(ConnectorToController {
                    payload: Some(CtrlPayload::CommandResult(CommandResult {
                        command_id: protect.command_id,
                        status: status.0,
                        error_message: status.1,
                        timestamp: ts,
                    })),
                }).await.ok();
            }
            Some(CtrlInPayload::Unprotect(unprotect)) => {
                info!("received unprotect relay command {} for agent={} port={}", unprotect.command_id, unprotect.agent_id, unprotect.port);
                let ts = SystemTime::now()
                    .duration_since(UNIX_EPOCH)
                    .unwrap()
                    .as_secs() as i64;
                let status = match relay.unprotect(
                    &unprotect.command_id,
                    &unprotect.agent_id,
                    &unprotect.resource_id,
                    unprotect.port,
                ).await {
                    Ok(()) => (1, String::new()), // RELAY_COMMAND_STATUS_SUCCESS
                    Err(e) => (2, e.to_string()), // RELAY_COMMAND_STATUS_FAILED
                };

                tx.send(ConnectorToController {
                    payload: Some(CtrlPayload::CommandResult(CommandResult {
                        command_id: unprotect.command_id,
                        status: status.0,
                        error_message: status.1,
                        timestamp: ts,
                    })),
                }).await.ok();
            }
            None => {}
        }
    }

    Ok(())
}
