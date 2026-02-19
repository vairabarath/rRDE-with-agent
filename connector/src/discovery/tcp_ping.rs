use std::{
    net::{IpAddr, SocketAddr, TcpStream},
    time::Duration,
};

#[derive(Debug)]
pub struct HostPing {
    pub ip: IpAddr,
    pub alive: bool,
}

pub fn tcp_connect_ping(ip: IpAddr, port: u16, timeout: Duration) -> HostPing {
    let addr = SocketAddr::new(ip, port);

    let alive = match TcpStream::connect_timeout(&addr, timeout) {
        Ok(_) => true,
        Err(e) => {
            matches!(e.kind(), std::io::ErrorKind::ConnectionRefused)
        }
    };

    HostPing { ip, alive }
}
