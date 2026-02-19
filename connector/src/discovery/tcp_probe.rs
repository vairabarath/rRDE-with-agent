use std::{
    net::{IpAddr, SocketAddr, TcpStream},
    time::Duration,
};

#[derive(Debug)]
pub struct ProbeResult {
    pub ip: IpAddr,
    pub port: u16,
    pub reachable: bool,
}

pub fn probe_tcp(ip: IpAddr, port: u16, timeout: Duration) -> ProbeResult {
    let addr = SocketAddr::new(ip, port);

    let reachable = TcpStream::connect_timeout(&addr, timeout).is_ok();

    ProbeResult {
        ip,
        port,
        reachable,
    }
}
