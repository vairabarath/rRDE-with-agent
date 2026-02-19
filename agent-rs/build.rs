fn main() -> Result<(), Box<dyn std::error::Error>> {
    tonic_build::configure()
        .build_server(false)
        .compile(&["../proto/agentrelay.proto", "../proto/ztna.proto"], &["../proto"])?;
    Ok(())
}
