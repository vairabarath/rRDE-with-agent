use crate::config::Config;
use anyhow::{anyhow, Context, Result};
use serde::Deserialize;
use serde_json::json;
use std::fs;
use std::path::Path;
use std::process::Command;
use std::time::{SystemTime, UNIX_EPOCH};

#[derive(Deserialize)]
struct EnrollResponse {
    success: bool,
    cert_pem: Option<String>,
    ca_cert_pem: Option<String>,
    error: Option<String>,
}

pub async fn ensure_agent_identity(cfg: &Config) -> Result<()> {
    let force = env_flag("ZTNA_AGENT_RS_FORCE_ENROLL");
    if !force && cert_material_exists(cfg) {
        return Ok(());
    }

    let enroll_url = std::env::var("ZTNA_AGENT_RS_ENROLL_URL").unwrap_or_else(|_| {
        derive_enroll_url(&cfg.controller.address, 8080)
            .unwrap_or_else(|| "http://127.0.0.1:8080/api/enroll".to_string())
    });
    let enroll_token = std::env::var("ZTNA_ENROLL_TOKEN").ok();
    let enrollment_id = normalize_agent_cn(&cfg.agent.agent_id, &cfg.agent.hostname);

    let temp_base = temp_prefix("agent-enroll");
    let csr_path = format!("{}.csr", temp_base);
    write_private_key_and_csr(&cfg.controller.tls.client_key, &csr_path, &enrollment_id)?;
    let csr_pem = fs::read_to_string(&csr_path).context("read generated agent csr")?;

    let request = json!({
        "component": "agent",
        "id": enrollment_id,
        "csr_pem": csr_pem,
        "token": enroll_token,
    });
    let response_raw = run_curl_post(&enroll_url, &request.to_string())?;
    let body: EnrollResponse = serde_json::from_str(&response_raw)
        .context("invalid enrollment response")?;
    if !body.success {
        return Err(anyhow!(
            "enrollment rejected: {}",
            body.error.unwrap_or_else(|| "unknown error".to_string())
        ));
    }

    let cert_pem = body.cert_pem.ok_or_else(|| anyhow!("missing cert_pem"))?;
    let ca_pem = body
        .ca_cert_pem
        .ok_or_else(|| anyhow!("missing ca_cert_pem"))?;

    write_file(&cfg.controller.tls.client_cert, &cert_pem)?;
    write_file(&cfg.controller.tls.ca_cert, &ca_pem)?;
    write_file(&cfg.connector.tls.client_key, &fs::read_to_string(&cfg.controller.tls.client_key)?)?;
    write_file(&cfg.connector.tls.client_cert, &cert_pem)?;
    write_file(&cfg.connector.tls.ca_cert, &ca_pem)?;

    let _ = fs::remove_file(&csr_path);
    Ok(())
}

fn cert_material_exists(cfg: &Config) -> bool {
    path_exists(&cfg.controller.tls.ca_cert)
        && path_exists(&cfg.controller.tls.client_cert)
        && path_exists(&cfg.controller.tls.client_key)
        && path_exists(&cfg.connector.tls.ca_cert)
        && path_exists(&cfg.connector.tls.client_cert)
        && path_exists(&cfg.connector.tls.client_key)
}

fn write_private_key_and_csr(key_path: &str, csr_path: &str, cn: &str) -> Result<()> {
    if let Some(parent) = Path::new(key_path).parent() {
        fs::create_dir_all(parent)?;
    }
    if let Some(parent) = Path::new(csr_path).parent() {
        fs::create_dir_all(parent)?;
    }

    let subj = format!("/CN={}", cn);
    let status = Command::new("openssl")
        .args([
            "req",
            "-new",
            "-newkey",
            "rsa:2048",
            "-nodes",
            "-keyout",
            key_path,
            "-out",
            csr_path,
            "-subj",
            &subj,
        ])
        .status()
        .context("failed to execute openssl for agent enrollment")?;
    if !status.success() {
        return Err(anyhow!("openssl csr generation failed"));
    }
    Ok(())
}

fn run_curl_post(url: &str, body: &str) -> Result<String> {
    let output = Command::new("curl")
        .args([
            "-sS",
            "-X",
            "POST",
            "-H",
            "Content-Type: application/json",
            "-d",
            body,
            url,
        ])
        .output()
        .context("failed to execute curl enrollment request")?;
    if !output.status.success() {
        return Err(anyhow!(
            "curl enrollment request failed: {}",
            String::from_utf8_lossy(&output.stderr)
        ));
    }
    Ok(String::from_utf8_lossy(&output.stdout).to_string())
}

fn normalize_agent_cn(agent_id: &str, hostname: &str) -> String {
    let base = if agent_id.trim().is_empty() {
        hostname.trim()
    } else {
        agent_id.trim()
    };
    let mut cleaned = String::with_capacity(base.len());
    for c in base.chars() {
        if c.is_ascii_alphanumeric() || c == '-' || c == '_' || c == '.' {
            cleaned.push(c);
        } else {
            cleaned.push('-');
        }
    }
    if cleaned.is_empty() {
        cleaned = "unknown".to_string();
    }
    if cleaned.starts_with("agent-") {
        cleaned
    } else {
        format!("agent-{}", cleaned)
    }
}

fn derive_enroll_url(controller_addr: &str, default_port: u16) -> Option<String> {
    let input = controller_addr.split("://").nth(1).unwrap_or(controller_addr);
    let hostport = input.split('/').next().unwrap_or(input);
    let host = if hostport.starts_with('[') {
        let idx = hostport.find(']')?;
        &hostport[..=idx]
    } else {
        hostport.split(':').next().unwrap_or(hostport)
    };
    let port = std::env::var("ZTNA_AGENT_RS_ENROLL_PORT")
        .ok()
        .and_then(|v| v.parse::<u16>().ok())
        .unwrap_or(default_port);
    Some(format!("http://{}:{}/api/enroll", host, port))
}

fn write_file(path: &str, data: &str) -> Result<()> {
    if let Some(parent) = Path::new(path).parent() {
        fs::create_dir_all(parent).with_context(|| format!("create dir for {}", path))?;
    }
    fs::write(path, data).with_context(|| format!("write {}", path))
}

fn path_exists(path: &str) -> bool {
    Path::new(path).exists()
}

fn env_flag(name: &str) -> bool {
    std::env::var(name)
        .map(|v| matches!(v.as_str(), "1" | "true" | "TRUE" | "yes" | "YES"))
        .unwrap_or(false)
}

fn temp_prefix(label: &str) -> String {
    let ts = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_millis())
        .unwrap_or(0);
    format!("/tmp/{}-{}-{}", label, std::process::id(), ts)
}

