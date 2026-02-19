use crate::command::DiscoveryRequest;

pub struct LocalPolicy {
    pub max_targets: u32,
    pub max_ports: u32,
    pub max_timeout_sec: u64,
}

impl LocalPolicy {
    pub fn default() -> Self {
        Self {
            max_targets: 512,
            max_ports: 16,
            max_timeout_sec: 60,
        }
    }

    pub fn validate(&self, req: &DiscoveryRequest) -> Result<(), String> {
        if req.targets.len() as u32 > self.max_targets {
            return Err("too many targets".into());
        }

        if req.ports.len() as u32 > self.max_ports {
            return Err("too many ports".into());
        }

        if req.limits.timeout_sec > self.max_timeout_sec {
            return Err("timeout too large".into());
        }

        Ok(())
    }
}
