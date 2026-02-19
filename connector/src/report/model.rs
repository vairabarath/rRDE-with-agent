use std::net::IpAddr;
use std::time::{SystemTime, UNIX_EPOCH};

#[derive(Debug)]
pub struct DiscoveredResource {
    pub id: String,
    pub ip: IpAddr,
    pub port: u16,
    pub protocol: &'static str,
    pub reachable_from: String,
    pub first_seen: u64,
}

impl DiscoveredResource {
    pub fn new(ip: IpAddr, port: u16, connector_id: &str) -> Self {
        let id = format!("tcp:{}:{}", ip, port);

        let now = SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .unwrap()
            .as_secs();

        Self {
            id,
            ip,
            port,
            protocol: "tcp",
            reachable_from: connector_id.to_string(),
            first_seen: now,
        }
    }
}
