use serde::Deserialize;

#[derive(Debug, Deserialize)]
pub struct DiscoveryRequest {
    pub request_id: String,

    // Admin-declared scope
    pub targets: Vec<String>, // IPs or CIDRs
    pub ports: Vec<u16>,      // Explicit ports only

    // Safety controls
    pub limits: Limits,
}

#[derive(Debug, Deserialize)]
pub struct Limits {
    pub max_targets: u32,
    pub timeout_sec: u64,
}
