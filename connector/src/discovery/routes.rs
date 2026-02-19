use std::fs;

#[derive(Debug)]
pub struct Route {
    pub destination: String,
    pub gateway: String,
    pub iface: String,
}

pub fn list_routes() -> Vec<Route> {
    let content = fs::read_to_string("/proc/net/route").unwrap_or_default();

    let mut routes = Vec::new();

    for line in content.lines().skip(1) {
        let parts: Vec<&str> = line.split_whitespace().collect();
        if parts.len() < 8 {
            continue;
        }

        let iface = parts[0].to_string();
        let dest = parse_hex_ip(parts[1]);
        let gw = parse_hex_ip(parts[2]);

        routes.push(Route {
            destination: dest,
            gateway: gw,
            iface,
        });
    }

    routes
}

fn parse_hex_ip(hex: &str) -> String {
    if hex.len() != 8 {
        return "0.0.0.0".into();
    }

    let bytes: Vec<u8> = (0..8)
        .step_by(2)
        .map(|i| u8::from_str_radix(&hex[i..i + 2], 16).unwrap())
        .collect();

    format!("{}.{}.{}.{}", bytes[3], bytes[2], bytes[1], bytes[0])
}
