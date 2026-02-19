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

CREATE INDEX idx_agents_status ON agents(status);
CREATE INDEX idx_agents_cert ON agents(certificate_cn);
CREATE INDEX idx_agents_heartbeat ON agents(last_heartbeat);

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

CREATE INDEX idx_policies_agent ON policies(agent_id);
CREATE INDEX idx_policies_status ON policies(status);
CREATE INDEX idx_policies_port ON policies(port);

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

CREATE INDEX idx_commands_agent ON commands(agent_id);
CREATE INDEX idx_commands_status ON commands(status);
CREATE INDEX idx_commands_sent_at ON commands(sent_at);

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

CREATE INDEX idx_audit_timestamp ON audit_log(timestamp);
CREATE INDEX idx_audit_agent ON audit_log(agent_id);
CREATE INDEX idx_audit_event_type ON audit_log(event_type);

-- Trigger to update agents.updated_at on any change
CREATE TRIGGER IF NOT EXISTS update_agents_timestamp 
AFTER UPDATE ON agents
BEGIN
    UPDATE agents SET updated_at = CURRENT_TIMESTAMP WHERE id = NEW.id;
END;
