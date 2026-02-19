use anyhow::{anyhow, Result};
use log::{info, warn};
use serde::Deserialize;
use serde_json::json;
use std::collections::HashMap;
use std::process::Command;
use std::sync::Arc;
use std::sync::atomic::{AtomicU64, Ordering};
use std::time::{SystemTime, UNIX_EPOCH};
use tokio::io::{AsyncReadExt, AsyncWriteExt};
use tokio::net::TcpListener;
use tokio::sync::RwLock;
use tokio::time::{Duration, Instant};

use crate::relay::agent_stream::AgentSessionManager;
use crate::relay::dynamic_proxy::SharedRoutes;

#[derive(Debug, Deserialize)]
struct ValidateResp {
    valid: bool,
}

#[derive(Clone)]
struct SessionEntry {
    resource_id: String,
    expires_at: Instant,
}

type SessionStore = Arc<RwLock<HashMap<String, SessionEntry>>>;

pub async fn maybe_run_access_gateway(
    sessions: Arc<AgentSessionManager>,
    routes: SharedRoutes,
) -> Result<()> {
    if !env_flag("CONNECTOR_DYNAMIC_PROXY") {
        return Ok(());
    }
    let listen = std::env::var("CONNECTOR_ACCESS_GATEWAY_LISTEN")
        .unwrap_or_else(|_| "0.0.0.0:18080".to_string());
    let controller_api = std::env::var("CONNECTOR_CONTROLLER_API")
        .unwrap_or_else(|_| "http://127.0.0.1:8080".to_string());
    let connector_id =
        std::env::var("CONNECTOR_ID").unwrap_or_else(|_| "connector.local".to_string());

    let listener = TcpListener::bind(&listen).await?;
    let session_store: SessionStore = Arc::new(RwLock::new(HashMap::new()));
    let sid_counter = Arc::new(AtomicU64::new(1));
    info!("connector access gateway listening on {}", listen);
    loop {
        let (sock, peer) = listener.accept().await?;
        let sessions = Arc::clone(&sessions);
        let routes = Arc::clone(&routes);
        let session_store = Arc::clone(&session_store);
        let sid_counter = Arc::clone(&sid_counter);
        let controller_api = controller_api.clone();
        let connector_id = connector_id.clone();
        tokio::spawn(async move {
            if let Err(e) = handle_http_client(
                sock,
                sessions,
                routes,
                session_store,
                sid_counter,
                &controller_api,
                &connector_id,
            )
            .await
            {
                warn!("access gateway client {} failed: {}", peer, e);
            }
        });
    }
}

async fn handle_http_client(
    mut sock: tokio::net::TcpStream,
    sessions: Arc<AgentSessionManager>,
    routes: SharedRoutes,
    session_store: SessionStore,
    sid_counter: Arc<AtomicU64>,
    controller_api: &str,
    connector_id: &str,
) -> Result<()> {
    let mut buf = vec![0u8; 65536];
    let n = sock.read(&mut buf).await?;
    if n == 0 {
        return Ok(());
    }
    let req = String::from_utf8_lossy(&buf[..n]).to_string();
    let mut lines = req.split("\r\n");
    let first = lines.next().ok_or_else(|| anyhow!("invalid http request"))?;
    let parts: Vec<&str> = first.split_whitespace().collect();
    if parts.len() < 3 {
        return Err(anyhow!("invalid request line"));
    }
    let method = parts[0];
    let path = parts[1];
    let version = parts[2];

    cleanup_sessions(&session_store).await;
    let headers = parse_headers(&req);
    let resource_id = if path.starts_with("/access/") {
        let (rid, redirect_target, token) =
            parse_access_path(path).ok_or_else(|| anyhow!("invalid access path"))?;
        if !validate_token(controller_api, token, &rid, connector_id)? {
            let _ = write_http_status(&mut sock, 403, "Forbidden").await;
            return Ok(());
        }
        let sid = make_sid(&sid_counter);
        session_store.write().await.insert(
            sid.clone(),
            SessionEntry {
                resource_id: rid.clone(),
                expires_at: Instant::now() + Duration::from_secs(600),
            },
        );
        let _ = write_redirect_with_cookie(&mut sock, &redirect_target, &sid).await;
        return Ok(());
    } else {
        let sid = extract_cookie(&headers, "ztna_sid").unwrap_or_default();
        if sid.is_empty() {
            let _ = write_http_status(&mut sock, 403, "Forbidden").await;
            return Ok(());
        }
        let session = session_store.read().await.get(&sid).cloned();
        let Some(session) = session else {
            let _ = write_http_status(&mut sock, 403, "Forbidden").await;
            return Ok(());
        };
        if Instant::now() > session.expires_at {
            session_store.write().await.remove(&sid);
            let _ = write_http_status(&mut sock, 403, "Forbidden").await;
            return Ok(());
        }
        session.resource_id
    };

    let route = {
        let r = routes.read().await;
        r.get(&resource_id).cloned()
    }
    .ok_or_else(|| anyhow!("resource route not available"))?;

    let (conn_id, mut inbound) = sessions
        .open_tcp_proxy(&route.agent_id, &route.target_host, route.target_port)
        .await?;

    let rewritten = rewrite_request_line(&req, method, path, version);
    sessions
        .send_tcp_data(&route.agent_id, &conn_id, rewritten.into_bytes())
        .await?;

    let (mut rd, mut wr) = sock.into_split();
    let sessions_rx = Arc::clone(&sessions);
    let route_rx = route.clone();
    let conn_id_rx = conn_id.clone();
    let writer = tokio::spawn(async move {
        while let Some(chunk) = inbound.recv().await {
            if wr.write_all(&chunk).await.is_err() {
                break;
            }
        }
        let _ = sessions_rx
            .close_tcp_proxy(&route_rx.agent_id, &conn_id_rx, "gateway_writer_closed")
            .await;
    });

    let mut relay_buf = vec![0u8; 16 * 1024];
    loop {
        let n = rd.read(&mut relay_buf).await?;
        if n == 0 {
            break;
        }
        sessions
            .send_tcp_data(&route.agent_id, &conn_id, relay_buf[..n].to_vec())
            .await?;
    }
    let _ = sessions
        .close_tcp_proxy(&route.agent_id, &conn_id, "gateway_reader_closed")
        .await;
    let _ = writer.await;
    Ok(())
}

fn parse_access_path(path: &str) -> Option<(String, String, String)> {
    // /access/{resource_id}/{rest...?}?token=...
    if !path.starts_with("/access/") {
        return None;
    }
    let without_prefix = &path["/access/".len()..];
    let mut split = without_prefix.splitn(2, '/');
    let rid_and_q = split.next()?;
    let rest = split.next().unwrap_or("");

    let (resource_id, first_query) = split_once_q(rid_and_q);
    let (rest_path, rest_query) = split_once_q(rest);

    let query = merge_queries(first_query, rest_query);
    let params = parse_query_map(&query);
    let token = params.get("token")?.to_string();

    let mut remaining = Vec::new();
    for (k, v) in params {
        if k == "token" {
            continue;
        }
        remaining.push(format!("{}={}", k, v));
    }
    let query_out = if remaining.is_empty() {
        String::new()
    } else {
        format!("?{}", remaining.join("&"))
    };
    let redirect_target = if rest_path.is_empty() {
        format!("/{}", query_out)
    } else {
        format!("/{}{}", rest_path, query_out)
    };

    Some((resource_id.to_string(), redirect_target, token))
}

fn rewrite_request_line(req: &str, method: &str, target: &str, version: &str) -> String {
    if let Some(pos) = req.find("\r\n") {
        let mut out = String::new();
        out.push_str(&format!("{} {} {}\r\n", method, target, version));
        out.push_str(&req[pos + 2..]);
        out
    } else {
        req.to_string()
    }
}

async fn write_http_status(sock: &mut tokio::net::TcpStream, code: u16, text: &str) -> Result<()> {
    let body = format!("{}\n", text);
    let resp = format!(
        "HTTP/1.1 {} {}\r\nContent-Length: {}\r\nConnection: close\r\nContent-Type: text/plain\r\n\r\n{}",
        code,
        text,
        body.len(),
        body
    );
    sock.write_all(resp.as_bytes()).await?;
    Ok(())
}

async fn write_redirect_with_cookie(
    sock: &mut tokio::net::TcpStream,
    location: &str,
    sid: &str,
) -> Result<()> {
    let resp = format!(
        "HTTP/1.1 302 Found\r\nLocation: {}\r\nSet-Cookie: ztna_sid={}; HttpOnly; SameSite=Lax; Path=/\r\nContent-Length: 0\r\nConnection: close\r\n\r\n",
        location, sid
    );
    sock.write_all(resp.as_bytes()).await?;
    Ok(())
}

fn validate_token(
    controller_api: &str,
    token: String,
    resource_id: &str,
    connector_id: &str,
) -> Result<bool> {
    let body = json!({
        "token": token,
        "resource_id": resource_id,
        "connector_id": connector_id,
    })
    .to_string();
    let url = format!(
        "{}/api/resources/access/validate",
        controller_api.trim_end_matches('/')
    );
    let output = Command::new("curl")
        .args([
            "-sS",
            "-X",
            "POST",
            "-H",
            "Content-Type: application/json",
            "-d",
            &body,
            &url,
        ])
        .output()
        .map_err(|e| anyhow!("curl validate failed: {}", e))?;
    if !output.status.success() {
        return Err(anyhow!(
            "validate status={} stderr={}",
            output.status,
            String::from_utf8_lossy(&output.stderr)
        ));
    }
    let parsed: ValidateResp = serde_json::from_slice(&output.stdout)
        .map_err(|e| anyhow!("parse validate json failed: {}", e))?;
    Ok(parsed.valid)
}

fn split_once_q(input: &str) -> (&str, &str) {
    if let Some(i) = input.find('?') {
        (&input[..i], &input[i + 1..])
    } else {
        (input, "")
    }
}

fn merge_queries(a: &str, b: &str) -> String {
    if a.is_empty() {
        b.to_string()
    } else if b.is_empty() {
        a.to_string()
    } else {
        format!("{}&{}", a, b)
    }
}

fn parse_query_map(q: &str) -> HashMap<String, String> {
    let mut out = HashMap::new();
    for pair in q.split('&') {
        if pair.is_empty() {
            continue;
        }
        let mut it = pair.splitn(2, '=');
        let k = it.next().unwrap_or("").to_string();
        let v = it.next().unwrap_or("").to_string();
        out.insert(k, v);
    }
    out
}

fn parse_headers(req: &str) -> HashMap<String, String> {
    let mut out = HashMap::new();
    for line in req.split("\r\n").skip(1) {
        if line.is_empty() {
            break;
        }
        if let Some(i) = line.find(':') {
            let k = line[..i].trim().to_lowercase();
            let v = line[i + 1..].trim().to_string();
            out.insert(k, v);
        }
    }
    out
}

fn extract_cookie(headers: &HashMap<String, String>, name: &str) -> Option<String> {
    let cookie = headers.get("cookie")?;
    for seg in cookie.split(';') {
        let mut it = seg.trim().splitn(2, '=');
        let k = it.next().unwrap_or("").trim();
        let v = it.next().unwrap_or("").trim();
        if k == name {
            return Some(v.to_string());
        }
    }
    None
}

async fn cleanup_sessions(store: &SessionStore) {
    let now = Instant::now();
    let mut map = store.write().await;
    let keys: Vec<String> = map
        .iter()
        .filter_map(|(k, v)| if now > v.expires_at { Some(k.clone()) } else { None })
        .collect();
    for k in keys {
        map.remove(&k);
    }
}

fn make_sid(counter: &AtomicU64) -> String {
    let c = counter.fetch_add(1, Ordering::Relaxed);
    let ts = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_nanos())
        .unwrap_or(0);
    format!("sid-{}-{}-{}", std::process::id(), ts, c)
}

fn env_flag(name: &str) -> bool {
    std::env::var(name)
        .map(|v| matches!(v.as_str(), "1" | "true" | "TRUE" | "yes" | "YES"))
        .unwrap_or(false)
}
