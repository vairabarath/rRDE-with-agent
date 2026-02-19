-- ZTNA Controller Database Schema
-- SQLite database for storing agents, policies, commands, and audit logs

-- Agents table: stores registered agents
CREATE TABLE IF NOT EXISTS agents (
    id TEXT PRIMARY KEY,                    -- UUID
    hostname TEXT NOT NULL,
    ip_address TEXT NOT NULL,
    os TEXT NOT NULL,
    version TEXT NOT NULL,
    certificate_cn TEXT UNIQUE NOT NULL,    -- Common Name from mTLS cert
    status TEXT NOT NULL DEFAULT 'OFFLINE', -- ONLINE, OFFLINE, DEGRADED
    last_heartbeat TIMESTAMP,
    registered_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_agents_status ON agents(status);
CREATE INDEX IF NOT EXISTS idx_agents_cert ON agents(certificate_cn);
CREATE INDEX IF NOT EXISTS idx_agents_heartbeat ON agents(last_heartbeat);

-- Policies table: stores protection policies
CREATE TABLE IF NOT EXISTS policies (
    id TEXT PRIMARY KEY,                    -- UUID
    agent_id TEXT NOT NULL,
    action TEXT NOT NULL,                   -- PROTECT, UNPROTECT
    port INTEGER NOT NULL,
    protocol TEXT NOT NULL DEFAULT 'TCP',   -- TCP, UDP, BOTH
    status TEXT NOT NULL DEFAULT 'PENDING', -- PENDING, ACTIVE, FAILED, REMOVED
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    applied_at TIMESTAMP,
    error_message TEXT,
    
    FOREIGN KEY (agent_id) REFERENCES agents(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_policies_agent ON policies(agent_id);
CREATE INDEX IF NOT EXISTS idx_policies_status ON policies(status);
CREATE INDEX IF NOT EXISTS idx_policies_port ON policies(port);

-- Commands table: stores all commands sent to agents
CREATE TABLE IF NOT EXISTS commands (
    id TEXT PRIMARY KEY,                    -- UUID (matches command_id in gRPC)
    agent_id TEXT NOT NULL,
    type TEXT NOT NULL,                     -- PROTECT, UNPROTECT, PING, SHUTDOWN
    payload TEXT,                           -- JSON payload
    status TEXT NOT NULL DEFAULT 'SENT',    -- SENT, SUCCESS, FAILED, TIMEOUT
    sent_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    completed_at TIMESTAMP,
    response TEXT,                          -- JSON response from agent
    error_message TEXT,
    
    FOREIGN KEY (agent_id) REFERENCES agents(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_commands_agent ON commands(agent_id);
CREATE INDEX IF NOT EXISTS idx_commands_status ON commands(status);
CREATE INDEX IF NOT EXISTS idx_commands_sent_at ON commands(sent_at);

-- Connectors table: stores connector registration and liveness
CREATE TABLE IF NOT EXISTS connectors (
    id TEXT PRIMARY KEY,                    -- connector_id
    version TEXT NOT NULL DEFAULT 'unknown',
    status TEXT NOT NULL DEFAULT 'OFFLINE', -- ONLINE, OFFLINE, DEGRADED
    last_heartbeat TIMESTAMP,
    registered_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_connectors_status ON connectors(status);
CREATE INDEX IF NOT EXISTS idx_connectors_heartbeat ON connectors(last_heartbeat);

-- Scans table: stores discovery requests and lifecycle
CREATE TABLE IF NOT EXISTS scans (
    id TEXT PRIMARY KEY,                    -- scan_id
    connector_id TEXT,                      -- selected connector
    cidrs_json TEXT NOT NULL,               -- JSON string array
    ports_json TEXT NOT NULL,               -- JSON number array
    status TEXT NOT NULL DEFAULT 'pending', -- pending, running, completed, failed
    error_message TEXT,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    completed_at TIMESTAMP,

    FOREIGN KEY (connector_id) REFERENCES connectors(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_scans_status ON scans(status);
CREATE INDEX IF NOT EXISTS idx_scans_created_at ON scans(created_at);
CREATE INDEX IF NOT EXISTS idx_scans_connector ON scans(connector_id);

-- Scan results table: discovered services for each scan
CREATE TABLE IF NOT EXISTS scan_results (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    scan_id TEXT NOT NULL,
    ip TEXT NOT NULL,
    port INTEGER NOT NULL,
    protocol TEXT NOT NULL,
    seen_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,

    FOREIGN KEY (scan_id) REFERENCES scans(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_scan_results_scan ON scan_results(scan_id);
CREATE INDEX IF NOT EXISTS idx_scan_results_ip_port ON scan_results(ip, port);

-- Discovered resources table: canonical resources for scan -> protect workflow
CREATE TABLE IF NOT EXISTS discovered_resources (
    id TEXT PRIMARY KEY,                      -- resource_id
    scan_id TEXT NOT NULL,
    connector_id TEXT,
    agent_id TEXT,
    ip TEXT NOT NULL,
    port INTEGER NOT NULL,
    protocol TEXT NOT NULL,                  -- tcp, udp
    status TEXT NOT NULL DEFAULT 'DISCOVERED',
    error_message TEXT,
    last_seen TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,

    FOREIGN KEY (scan_id) REFERENCES scans(id) ON DELETE CASCADE,
    FOREIGN KEY (connector_id) REFERENCES connectors(id) ON DELETE SET NULL,
    FOREIGN KEY (agent_id) REFERENCES agents(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_discovered_resources_scan ON discovered_resources(scan_id);
CREATE INDEX IF NOT EXISTS idx_discovered_resources_status ON discovered_resources(status);
CREATE INDEX IF NOT EXISTS idx_discovered_resources_agent ON discovered_resources(agent_id);

-- Audit log table: immutable log of all events
CREATE TABLE IF NOT EXISTS audit_log (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    timestamp TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    event_type TEXT NOT NULL,               -- AGENT_REGISTERED, POLICY_APPLIED, COMMAND_SENT, etc.
    agent_id TEXT,
    user TEXT,                              -- Who issued the command (for future RBAC)
    action TEXT NOT NULL,
    details TEXT,                           -- JSON details
    
    FOREIGN KEY (agent_id) REFERENCES agents(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_audit_timestamp ON audit_log(timestamp);
CREATE INDEX IF NOT EXISTS idx_audit_agent ON audit_log(agent_id);
CREATE INDEX IF NOT EXISTS idx_audit_event_type ON audit_log(event_type);

-- Trigger to update agents.updated_at on any change
CREATE TRIGGER IF NOT EXISTS update_agents_timestamp 
AFTER UPDATE ON agents
BEGIN
    UPDATE agents SET updated_at = CURRENT_TIMESTAMP WHERE id = NEW.id;
END;

-- Trigger to update connectors.updated_at on any change
CREATE TRIGGER IF NOT EXISTS update_connectors_timestamp
AFTER UPDATE ON connectors
BEGIN
    UPDATE connectors SET updated_at = CURRENT_TIMESTAMP WHERE id = NEW.id;
END;

-- Trigger to update scans.updated_at on any change
CREATE TRIGGER IF NOT EXISTS update_scans_timestamp
AFTER UPDATE ON scans
BEGIN
    UPDATE scans SET updated_at = CURRENT_TIMESTAMP WHERE id = NEW.id;
END;

-- Trigger to update discovered_resources.updated_at on any change
CREATE TRIGGER IF NOT EXISTS update_discovered_resources_timestamp
AFTER UPDATE ON discovered_resources
BEGIN
    UPDATE discovered_resources SET updated_at = CURRENT_TIMESTAMP WHERE id = NEW.id;
END;
