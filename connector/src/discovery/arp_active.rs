use pnet::datalink::{self, Channel::Ethernet};
use pnet::packet::arp::{ArpHardwareTypes, ArpOperations, MutableArpPacket};
use pnet::packet::ethernet::{EtherTypes, MutableEthernetPacket};
use pnet::packet::Packet;
use std::net::Ipv4Addr;
use std::thread::sleep;
use std::time::Duration;

pub fn arp_probe(
    iface_name: &str,
    source_ip: Ipv4Addr,
    source_mac: [u8; 6],
    targets: Vec<Ipv4Addr>,
    rate_ms: u64,
) -> Result<(), String> {
    let interfaces = datalink::interfaces();
    let interface = interfaces
        .into_iter()
        .find(|i| i.name == iface_name)
        .ok_or("interface not found")?;

    let (mut tx, _) = match datalink::channel(&interface, Default::default()) {
        Ok(Ethernet(tx, rx)) => (tx, rx),
        _ => return Err("failed to open datalink channel".into()),
    };

    for target_ip in targets {
        let mut eth_buf = [0u8; 42];
        let mut arp_buf = [0u8; 28];

        let mut arp = MutableArpPacket::new(&mut arp_buf).unwrap();
        arp.set_hardware_type(ArpHardwareTypes::Ethernet);
        arp.set_protocol_type(EtherTypes::Ipv4);
        arp.set_hw_addr_len(6);
        arp.set_proto_addr_len(4);
        arp.set_operation(ArpOperations::Request);
        arp.set_sender_hw_addr(source_mac.into());
        arp.set_sender_proto_addr(source_ip);
        arp.set_target_hw_addr([0, 0, 0, 0, 0, 0].into());
        arp.set_target_proto_addr(target_ip);

        let mut eth = MutableEthernetPacket::new(&mut eth_buf).unwrap();
        eth.set_destination([0xff; 6].into());
        eth.set_source(source_mac.into());
        eth.set_ethertype(EtherTypes::Arp);
        eth.set_payload(arp.packet());

        tx.send_to(eth.packet(), None)
            .ok_or("send failed")?
            .map_err(|e| e.to_string())?;

        sleep(Duration::from_millis(rate_ms));
    }

    Ok(())
}
