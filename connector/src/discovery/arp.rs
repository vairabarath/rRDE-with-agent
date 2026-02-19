use std::collections::HashSet;
use std::fs;
use std::net::IpAddr;

pub fn arp_alive_hosts() -> HashSet<IpAddr> {
    let mut alive = HashSet::new();

    let content = fs::read_to_string("/proc/net/arp").unwrap_or_default();

    for line in content.lines().skip(1) {
        let parts: Vec<&str> = line.split_whitespace().collect();
        if parts.len() < 6 {
            continue;
        }

        // Columns:
        // 0 = IP address
        // 2 = Flags (0x2 means complete)
        let ip_str = parts[0];
        let flags = parts[2];

        if flags != "0x2" {
            continue;
        }

        if let Ok(ip) = ip_str.parse::<IpAddr>() {
            alive.insert(ip);
        }
    }

    alive
}
