use nix::ifaddrs::getifaddrs;
use std::net::IpAddr;

#[derive(Debug)]
pub struct Interface {
    pub name: String,
    pub addr: IpAddr,
}

pub fn list_interfaces() -> Vec<Interface> {
    let mut out = Vec::new();

    if let Ok(ifaces) = getifaddrs() {
        for iface in ifaces {
            if let Some(addr) = iface.address {
                if let Some(ip) = addr
                    .as_sockaddr_in()
                    .map(|s| IpAddr::V4(s.ip()))
                    .or_else(|| addr.as_sockaddr_in6().map(|s| IpAddr::V6(s.ip())))
                {
                    out.push(Interface {
                        name: iface.interface_name,
                        addr: ip,
                    });
                }
            }
        }
    }

    out
}
