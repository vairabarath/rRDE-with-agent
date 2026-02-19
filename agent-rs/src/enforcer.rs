use anyhow::{anyhow, Result};
use std::collections::BTreeSet;
use std::process::Command;
use std::sync::{Arc, Mutex};

#[derive(Clone)]
pub struct FirewallEnforcer {
    tun_name: String,
    dry_run: bool,
    dry_run_success: bool,
    protected: Arc<Mutex<BTreeSet<(u32, String)>>>,
}

impl FirewallEnforcer {
    pub fn new(tun_name: String) -> Self {
        let dry_run = std::env::var("ZTNA_AGENT_RS_SKIP_SYSTEM")
            .map(|v| matches!(v.as_str(), "1" | "true" | "TRUE" | "yes" | "YES"))
            .unwrap_or(false);
        let dry_run_success = std::env::var("ZTNA_AGENT_RS_DRYRUN_SUCCESS")
            .map(|v| matches!(v.as_str(), "1" | "true" | "TRUE" | "yes" | "YES"))
            .unwrap_or(false);
        Self {
            tun_name,
            dry_run,
            dry_run_success,
            protected: Arc::new(Mutex::new(BTreeSet::new())),
        }
    }

    pub fn protect_port(&self, port: u32, protocol: &str) -> Result<()> {
        {
            let mut guard = self
                .protected
                .lock()
                .map_err(|_| anyhow!("mutex poisoned"))?;
            guard.insert((port, normalize_protocol(protocol)));
        }
        self.reconcile_rules()
    }

    pub fn unprotect_port(&self, port: u32) -> Result<()> {
        {
            let mut guard = self
                .protected
                .lock()
                .map_err(|_| anyhow!("mutex poisoned"))?;
            guard.retain(|(p, _)| *p != port);
        }
        self.reconcile_rules()
    }

    pub fn cleanup_all(&self) -> Result<()> {
        {
            let mut guard = self
                .protected
                .lock()
                .map_err(|_| anyhow!("mutex poisoned"))?;
            guard.clear();
        }
        if self.dry_run {
            return Ok(());
        }

        // Best effort: flush managed chain then try to remove table.
        let _ = self.run_nft(&["flush", "chain", "inet", "ztna", "input"]);
        let _ = self.run_nft(&["delete", "table", "inet", "ztna"]);
        Ok(())
    }

    fn reconcile_rules(&self) -> Result<()> {
        if self.dry_run {
            if self.dry_run_success {
                return Ok(());
            }
            return Err(anyhow!(
                "ZTNA_AGENT_RS_SKIP_SYSTEM is enabled; firewall rules were not applied"
            ));
        }
        self.ensure_base()?;
        self.run_nft(&["flush", "chain", "inet", "ztna", "input"])?;

        let snapshot: Vec<(u32, String)> = {
            let guard = self
                .protected
                .lock()
                .map_err(|_| anyhow!("mutex poisoned"))?;
            guard.iter().cloned().collect()
        };

        for (port, proto) in snapshot {
            match proto.as_str() {
                "UDP" => {
                    self.add_port_rules("udp", port)?;
                }
                "BOTH" => {
                    self.add_port_rules("tcp", port)?;
                    self.add_port_rules("udp", port)?;
                }
                _ => {
                    self.add_port_rules("tcp", port)?;
                }
            }
        }
        Ok(())
    }

    fn add_port_rules(&self, l4: &str, port: u32) -> Result<()> {
        let port_s = port.to_string();
        self.run_nft(&[
            "add",
            "rule",
            "inet",
            "ztna",
            "input",
            "iifname",
            "lo",
            l4,
            "dport",
            &port_s,
            "accept",
        ])?;
        self.run_nft(&[
            "add",
            "rule",
            "inet",
            "ztna",
            "input",
            "iifname",
            &self.tun_name,
            l4,
            "dport",
            &port_s,
            "accept",
        ])?;
        self.run_nft(&[
            "add",
            "rule",
            "inet",
            "ztna",
            "input",
            l4,
            "dport",
            &port_s,
            "drop",
        ])?;
        Ok(())
    }

    fn ensure_base(&self) -> Result<()> {
        self.run_nft_allow_exists(&["add", "table", "inet", "ztna"])?;
        self.run_nft_allow_exists(&[
            "add",
            "chain",
            "inet",
            "ztna",
            "input",
            "{",
            "type",
            "filter",
            "hook",
            "input",
            "priority",
            "0",
            ";",
            "policy",
            "accept",
            ";",
            "}",
        ])?;
        Ok(())
    }

    fn run_nft(&self, args: &[&str]) -> Result<()> {
        let output = Command::new("nft").args(args).output()?;
        if !output.status.success() {
            return Err(anyhow!(
                "nft failed: {}",
                String::from_utf8_lossy(&output.stderr)
            ));
        }
        Ok(())
    }

    fn run_nft_allow_exists(&self, args: &[&str]) -> Result<()> {
        let output = Command::new("nft").args(args).output()?;
        if !output.status.success() {
            let err = String::from_utf8_lossy(&output.stderr).to_string();
            if err.contains("File exists") {
                return Ok(());
            }
            return Err(anyhow!("nft failed: {}", err));
        }
        Ok(())
    }
}

fn normalize_protocol(protocol: &str) -> String {
    match protocol.trim().to_uppercase().as_str() {
        "UDP" => "UDP".to_string(),
        "BOTH" => "BOTH".to_string(),
        _ => "TCP".to_string(),
    }
}
