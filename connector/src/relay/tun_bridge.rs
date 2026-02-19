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

#[derive(Clone, Debug)]
pub struct TunBridge {
    name: String,
    file: Arc<Mutex<std::fs::File>>,
}

impl TunBridge {
    pub fn init_from_env() -> Result<Option<Self>> {
        let enabled = std::env::var("CONNECTOR_TUN_MODE")
            .map(|v| matches!(v.as_str(), "1" | "true" | "TRUE" | "yes" | "YES"))
            .unwrap_or(false);
        if !enabled {
            return Ok(None);
        }

        let name = std::env::var("CONNECTOR_TUN_NAME").unwrap_or_else(|_| "ztna-c0".to_string());
        let cidr = std::env::var("CONNECTOR_TUN_CIDR").unwrap_or_else(|_| "10.200.0.1/30".to_string());

        let _ = run_ip(&["tuntap", "del", "dev", &name, "mode", "tun"]);
        run_ip(&["tuntap", "add", "dev", &name, "mode", "tun"])?;
        run_ip(&["link", "set", "dev", &name, "up"])?;
        let _ = run_ip(&["addr", "flush", "dev", &name]);
        run_ip(&["addr", "add", &cidr, "dev", &name])?;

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
        for (i, b) in name.bytes().enumerate() {
            if i >= libc::IFNAMSIZ - 1 {
                break;
            }
            ifr.name[i] = b;
        }
        let rc = unsafe { libc::ioctl(file.as_raw_fd(), TUNSETIFF, &ifr as *const IfReq) };
        if rc < 0 {
            return Err(anyhow!("TUNSETIFF failed for {}", name));
        }

        Ok(Some(Self {
            name,
            file: Arc::new(Mutex::new(file)),
        }))
    }

    pub fn spawn_reader(&self) -> mpsc::Receiver<Vec<u8>> {
        let (tx, rx) = mpsc::channel::<Vec<u8>>(256);
        let file = Arc::clone(&self.file);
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
        let file = Arc::clone(&self.file);
        tokio::task::spawn_blocking(move || -> Result<()> {
            let mut guard = file.lock().map_err(|_| anyhow!("tun mutex poisoned"))?;
            guard.write_all(&pkt)?;
            Ok(())
        })
        .await
        .map_err(|e| anyhow!("tun writer task failed: {}", e))?
    }

    pub fn add_route_for_host(&self, ip: &str) -> Result<()> {
        run_ip(&["route", "replace", &format!("{}/32", ip), "dev", &self.name])
    }

    pub fn del_route_for_host(&self, ip: &str) {
        let _ = run_ip(&["route", "del", &format!("{}/32", ip), "dev", &self.name]);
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
