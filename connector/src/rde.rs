use crate::command::DiscoveryRequest;
use crate::discovery::{
    arp::arp_alive_hosts, arp_active::arp_probe, interfaces::list_interfaces, routes::list_routes,
    scope, tcp_ping::tcp_connect_ping, tcp_probe::probe_tcp,
};
use crate::policy::LocalPolicy;
use crate::report::model::DiscoveredResource;

use log::{error, info, warn};
use std::net::{IpAddr, Ipv4Addr};
use std::sync::{mpsc, Arc, Mutex};
use std::thread;
use std::time::Duration;

pub fn execute_scan(req: DiscoveryRequest, connector_id: &str) -> Vec<DiscoveredResource> {
    info!("Starting scan {} with targets: {:?}, ports: {:?}", 
          req.request_id, req.targets, req.ports);
    
    /* ---------- Validate ---------- */

    let policy = LocalPolicy::default();
    if let Err(e) = policy.validate(&req) {
        error!("discovery request rejected: {}", e);
        return vec![];
    }

    /* ---------- Topology grounding ---------- */

    for iface in list_interfaces() {
        info!("INTERFACE {} {}", iface.name, iface.addr);
    }

    for r in list_routes() {
        info!(
            "ROUTE dest={} via={} iface={}",
            r.destination, r.gateway, r.iface
        );
    }

    /* ---------- Scope resolution ---------- */

    let scope = match scope::resolve_scope(&req.targets, req.limits.max_targets) {
        Ok(s) => s,
        Err(e) => {
            error!("failed to resolve scope: {}", e);
            return vec![];
        }
    };

    /* ---------- Passive ARP ---------- */

    let mut arp_hosts = arp_alive_hosts();
    if arp_hosts.is_empty() {
        warn!("ARP table empty");
    }

    /* ---------- Active ARP ---------- */

    let admin_allows_active_arp = true;

    if admin_allows_active_arp {
        let targets: Vec<Ipv4Addr> = scope
            .targets
            .iter()
            .filter_map(|ip| match ip {
                IpAddr::V4(v4) => Some(*v4),
                _ => None,
            })
            .take(128)
            .collect();

        // Auto-detect interface and IP for ARP probe
        if let Some(iface) = list_interfaces().first() {
            if let IpAddr::V4(ipv4) = iface.addr {
                if let Err(e) = arp_probe(
                    &iface.name,
                    ipv4,
                    [0x00, 0x11, 0x22, 0x33, 0x44, 0x55],
                    targets,
                    20,
                ) {
                    warn!("active ARP failed: {}", e);
                }
            }
        }

        arp_hosts = arp_alive_hosts();
    }

    /* ---------- Host discovery ---------- */

    let mut final_targets: Vec<IpAddr> = Vec::new();

    // For localhost/loopback, skip ARP and go directly to targets
    let has_localhost = scope.targets.iter().any(|ip| match ip {
        IpAddr::V4(v4) => v4.is_loopback(),
        IpAddr::V6(v6) => v6.is_loopback(),
    });

    if has_localhost {
        info!("Localhost detected, skipping ARP discovery");
        final_targets = scope.targets.clone();
    } else if arp_hosts.len() >= 2 {
        final_targets = scope
            .targets
            .clone()
            .into_iter()
            .filter(|ip| arp_hosts.contains(ip))
            .collect();
    } else {
        warn!("ARP insufficient, using TCP connect-ping fallback");

        const MAX_PING_WORKERS: usize = 32;
        let ping_port = req.ports[0];
        let ping_timeout = Duration::from_millis(300);

        let targets = Arc::new(Mutex::new(scope.targets.clone()));
        let (tx, rx) = mpsc::channel();

        for _ in 0..MAX_PING_WORKERS {
            let targets = Arc::clone(&targets);
            let tx = tx.clone();

            thread::spawn(move || loop {
                let ip = {
                    let mut guard = targets.lock().unwrap();
                    guard.pop()
                };

                let Some(ip) = ip else { break };

                let res = tcp_connect_ping(ip, ping_port, ping_timeout);
                if res.alive {
                    tx.send(ip).ok();
                }
            });
        }

        drop(tx);

        for ip in rx {
            info!("PING ALIVE {}", ip);
            final_targets.push(ip);
        }
    }

    for ip in &final_targets {
        info!("ALIVE HOST {}", ip);
    }

    info!("Total alive hosts: {}", final_targets.len());

    /* ---------- TCP reachability ---------- */

    const MAX_PROBE_WORKERS: usize = 32;
    let timeout = Duration::from_secs(req.limits.timeout_sec);

    let jobs = Arc::new(Mutex::new(Vec::new()));
    for ip in &final_targets {
        for port in &req.ports {
            jobs.lock().unwrap().push((*ip, *port));
        }
    }

    let (tx, rx) = mpsc::channel();

    for _ in 0..MAX_PROBE_WORKERS {
        let jobs = Arc::clone(&jobs);
        let tx = tx.clone();

        thread::spawn(move || loop {
            let job = {
                let mut guard = jobs.lock().unwrap();
                guard.pop()
            };

            let Some((ip, port)) = job else { break };

            let result = probe_tcp(ip, port, timeout);
            if result.reachable {
                tx.send((ip, port)).ok();
            }
        });
    }

    drop(tx);

    let mut discovered = Vec::new();
    for (ip, port) in rx {
        info!("DISCOVERED {}:{}", ip, port);
        discovered.push(DiscoveredResource::new(ip, port, connector_id));
    }

    info!("Scan {} completed with {} discovered resources", 
          req.request_id, discovered.len());
    discovered
}
