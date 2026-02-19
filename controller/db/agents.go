package db

import (
	"database/sql"
	"fmt"
	"time"
)

// CreateAgent inserts a new agent into the database
func (db *Database) CreateAgent(agent *Agent) error {
	query := `
		INSERT INTO agents (id, hostname, ip_address, os, version, certificate_cn, status)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`
	_, err := db.conn.Exec(query,
		agent.ID,
		agent.Hostname,
		agent.IPAddress,
		agent.OS,
		agent.Version,
		agent.CertificateCN,
		agent.Status,
	)
	return err
}

// GetAgent retrieves an agent by ID
func (db *Database) GetAgent(id string) (*Agent, error) {
	query := `
		SELECT id, hostname, ip_address, os, version, certificate_cn, status,
		       last_heartbeat, registered_at, updated_at
		FROM agents WHERE id = ?
	`
	agent := &Agent{}
	err := db.conn.QueryRow(query, id).Scan(
		&agent.ID,
		&agent.Hostname,
		&agent.IPAddress,
		&agent.OS,
		&agent.Version,
		&agent.CertificateCN,
		&agent.Status,
		&agent.LastHeartbeat,
		&agent.RegisteredAt,
		&agent.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("agent not found: %s", id)
	}
	return agent, err
}

// GetAgentByCN retrieves an agent by certificate common name
func (db *Database) GetAgentByCN(cn string) (*Agent, error) {
	query := `
		SELECT id, hostname, ip_address, os, version, certificate_cn, status,
		       last_heartbeat, registered_at, updated_at
		FROM agents WHERE certificate_cn = ?
	`
	agent := &Agent{}
	err := db.conn.QueryRow(query, cn).Scan(
		&agent.ID,
		&agent.Hostname,
		&agent.IPAddress,
		&agent.OS,
		&agent.Version,
		&agent.CertificateCN,
		&agent.Status,
		&agent.LastHeartbeat,
		&agent.RegisteredAt,
		&agent.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("agent not found with CN: %s", cn)
	}
	return agent, err
}

// ListAgents returns all agents
func (db *Database) ListAgents() ([]*Agent, error) {
	query := `
		SELECT id, hostname, ip_address, os, version, certificate_cn, status,
		       last_heartbeat, registered_at, updated_at
		FROM agents ORDER BY registered_at DESC
	`
	rows, err := db.conn.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var agents []*Agent
	for rows.Next() {
		agent := &Agent{}
		err := rows.Scan(
			&agent.ID,
			&agent.Hostname,
			&agent.IPAddress,
			&agent.OS,
			&agent.Version,
			&agent.CertificateCN,
			&agent.Status,
			&agent.LastHeartbeat,
			&agent.RegisteredAt,
			&agent.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		agents = append(agents, agent)
	}
	return agents, rows.Err()
}

// UpdateAgentStatus updates the status of an agent
func (db *Database) UpdateAgentStatus(id string, status string) error {
	query := `UPDATE agents SET status = ? WHERE id = ?`
	result, err := db.conn.Exec(query, status, id)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return fmt.Errorf("agent not found: %s", id)
	}
	return nil
}

// UpdateAgentHeartbeat updates the last heartbeat timestamp
func (db *Database) UpdateAgentHeartbeat(id string) error {
	query := `UPDATE agents SET last_heartbeat = ?, status = 'ONLINE' WHERE id = ?`
	now := time.Now()
	result, err := db.conn.Exec(query, now, id)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return fmt.Errorf("agent not found: %s", id)
	}
	return nil
}

// DeleteAgent removes an agent (cascade deletes policies and commands)
func (db *Database) DeleteAgent(id string) error {
	query := `DELETE FROM agents WHERE id = ?`
	result, err := db.conn.Exec(query, id)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return fmt.Errorf("agent not found: %s", id)
	}
	return nil
}

// GetOnlineAgents returns all agents with ONLINE status
func (db *Database) GetOnlineAgents() ([]*Agent, error) {
	query := `
		SELECT id, hostname, ip_address, os, version, certificate_cn, status,
		       last_heartbeat, registered_at, updated_at
		FROM agents WHERE status = 'ONLINE' ORDER BY registered_at DESC
	`
	rows, err := db.conn.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var agents []*Agent
	for rows.Next() {
		agent := &Agent{}
		err := rows.Scan(
			&agent.ID,
			&agent.Hostname,
			&agent.IPAddress,
			&agent.OS,
			&agent.Version,
			&agent.CertificateCN,
			&agent.Status,
			&agent.LastHeartbeat,
			&agent.RegisteredAt,
			&agent.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		agents = append(agents, agent)
	}
	return agents, rows.Err()
}

// MarkStaleAgentsOffline marks agents as OFFLINE if they haven't sent heartbeat in threshold duration
func (db *Database) MarkStaleAgentsOffline(threshold time.Duration) (int, error) {
	cutoff := time.Now().Add(-threshold)
	query := `
		UPDATE agents 
		SET status = 'OFFLINE' 
		WHERE status = 'ONLINE' 
		  AND last_heartbeat < ?
	`
	result, err := db.conn.Exec(query, cutoff)
	if err != nil {
		return 0, err
	}
	rows, err := result.RowsAffected()
	return int(rows), err
}
