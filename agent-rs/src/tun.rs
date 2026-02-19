use anyhow::{anyhow, Context, Result};
use nix::libc;
use std::fs::OpenOptions;
use std::io::{Read, Write};
use std::os::fd::AsRawFd;
use std::sync::{Arc, Mutex};
use tokio::sync::mpsc;

const IFF_TUN: libc::c_short = 0x0001;
const IFF_NO_PI: libc::c_short = 0x1000;
const TUNSETIFF: libc::c_ulong = 0x400454ca;

#[repr(C)]
#[derive(Clone, Copy)]
struct IfReq {
    name: [u8; libc::IFNAMSIZ],
    flags: libc::c_short,
    _pad: [u8; 24],
}

#[derive(Clone)]
pub struct TunManager {
    name: String,
    dry_run: bool,
}

#[derive(Clone)]
pub struct TunDevice {
    name: String,
    dry_run: bool,
    file: Option<Arc<Mutex<std::fs::File>>>,
}

impl TunManager {
    pub fn new(name: String) -> Self {
        let dry_run = std::env::var("ZTNA_AGENT_RS_SKIP_SYSTEM")
            .map(|v| matches!(v.as_str(), "1" | "true" | "TRUE" | "yes" | "YES"))
            .unwrap_or(false);
        Self { name, dry_run }
    }

    pub fn create(&self) -> Result<()> {
        if self.dry_run {
            return Ok(());
        }
        let _ = self.destroy();
        run_ip(&["tuntap", "add", "dev", &self.name, "mode", "tun"])?;
        run_ip(&["link", "set", "dev", &self.name, "up"])?;
        let cidr = std::env::var("ZTNA_AGENT_RS_TUN_CIDR").unwrap_or_else(|_| "10.200.0.2/30".to_string());
        let _ = run_ip(&["addr", "flush", "dev", &self.name]);
        run_ip(&["addr", "add", &cidr, "dev", &self.name])?;
        Ok(())
    }

    pub fn destroy(&self) -> Result<()> {
        if self.dry_run {
            return Ok(());
        }
        let output = std::process::Command::new("ip")
            .args(["tuntap", "del", "dev", &self.name, "mode", "tun"])
            .output()?;
        if !output.status.success() {
            let err = String::from_utf8_lossy(&output.stderr).to_string();
            if err.contains("Cannot find device") || err.contains("No such device") {
                return Ok(());
            }
            return Err(anyhow!("failed to destroy tun {}: {}", self.name, err));
        }
        Ok(())
    }

    pub fn open(&self) -> Result<TunDevice> {
        if self.dry_run {
            return Ok(TunDevice {
                name: self.name.clone(),
                dry_run: true,
                file: None,
            });
        }
        let file = OpenOptions::new()
            .read(true)
            .write(true)
            .open("/dev/net/tun")
            .context("open /dev/net/tun failed")?;

        let mut ifr = IfReq {
            name: [0; libc::IFNAMSIZ],
            flags: IFF_TUN | IFF_NO_PI,
            _pad: [0; 24],
        };
        for (i, b) in self.name.bytes().enumerate() {
            if i >= libc::IFNAMSIZ - 1 {
                break;
            }
            ifr.name[i] = b;
        }
        let rc = unsafe { libc::ioctl(file.as_raw_fd(), TUNSETIFF, &ifr as *const IfReq) };
        if rc < 0 {
            return Err(anyhow!("TUNSETIFF failed for {}", self.name));
        }

        Ok(TunDevice {
            name: self.name.clone(),
            dry_run: false,
            file: Some(Arc::new(Mutex::new(file))),
        })
    }
}

impl TunDevice {
    pub fn spawn_reader(&self) -> mpsc::Receiver<Vec<u8>> {
        let (tx, rx) = mpsc::channel::<Vec<u8>>(256);
        if self.dry_run {
            return rx;
        }
        let file = self.file.as_ref().unwrap().clone();
        tokio::task::spawn_blocking(move || {
            let mut buf = vec![0u8; 65535];
            loop {
                let n = {
                    let mut guard = match file.lock() {
                        Ok(g) => g,
                        Err(_) => break,
                    };
                    match guard.read(&mut buf) {
                        Ok(n) => n,
                        Err(_) => break,
                    }
                };
                if n == 0 {
                    continue;
                }
                if tx.blocking_send(buf[..n].to_vec()).is_err() {
                    break;
                }
            }
        });
        rx
    }

    pub async fn write_packet(&self, pkt: Vec<u8>) -> Result<()> {
        if self.dry_run {
            return Ok(());
        }
        let file = self.file.as_ref().unwrap().clone();
        tokio::task::spawn_blocking(move || -> Result<()> {
            let mut guard = file.lock().map_err(|_| anyhow!("tun mutex poisoned"))?;
            guard.write_all(&pkt)?;
            Ok(())
        })
        .await
        .map_err(|e| anyhow!("tun writer task failed: {}", e))?
    }

    pub fn name(&self) -> &str {
        &self.name
    }
}

fn run_ip(args: &[&str]) -> Result<()> {
    let output = std::process::Command::new("ip").args(args).output()?;
    if !output.status.success() {
        return Err(anyhow!(
            "ip command failed (ip {}): {}",
            args.join(" "),
            String::from_utf8_lossy(&output.stderr)
        ));
    }
    Ok(())
}

