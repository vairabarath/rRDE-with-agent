# Automated Run (LAN)

You no longer need to export many variables manually.

Edit these files once:

- `scripts/env/controller.env`
- `scripts/env/connector.env`
- `scripts/env/agent-rs.env`

Then run with one command per component.

## 1) Controller host

```bash
cd /home/igris/Arise/ztna/resource-side/ztna-system
scripts/run-controller.sh
```

## 2) Connector host

```bash
cd /home/igris/Arise/ztna/resource-side/ztna-system
scripts/run-connector.sh
```

## 3) Agent host (Rust)

```bash
cd /home/igris/Arise/ztna/resource-side/ztna-system
scripts/run-agent-rs.sh
```

## Notes

1. If your host requires root for firewall/TUN, run the script with `sudo`.
2. For local testing without system firewall/TUN changes, set in `scripts/env/agent-rs.env`:
   - `ZTNA_AGENT_RS_SKIP_SYSTEM=1`
   - `ZTNA_AGENT_RS_DRYRUN_SUCCESS=1`
3. Connector certificates are auto-enrolled into `CONNECTOR_CERT_DIR` (default `/tmp/ztna-connector`).
4. Agent certificates are auto-enrolled into `AGENT_CERT_DIR` (default `/tmp/ztna-agent`).

