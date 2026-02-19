package db

import (
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// UpsertConnectorHeartbeat creates or updates connector liveness information.
func (db *Database) UpsertConnectorHeartbeat(id, version, status string) error {
	now := time.Now()
	query := `
		INSERT INTO connectors (id, version, status, last_heartbeat)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			version = excluded.version,
			status = excluded.status,
			last_heartbeat = excluded.last_heartbeat
	`
	_, err := db.conn.Exec(query, id, version, status, now)
	return err
}

// SetConnectorStatus updates connector status only.
func (db *Database) SetConnectorStatus(id, status string) error {
	query := `UPDATE connectors SET status = ? WHERE id = ?`
	result, err := db.conn.Exec(query, status, id)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return fmt.Errorf("connector not found: %s", id)
	}
	return nil
}

// ListConnectors returns connectors by last heartbeat descending.
func (db *Database) ListConnectors() ([]*Connector, error) {
	query := `
		SELECT id, version, status, last_heartbeat, registered_at, updated_at
		FROM connectors
		ORDER BY last_heartbeat DESC
	`
	rows, err := db.conn.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*Connector
	for rows.Next() {
		c := &Connector{}
		if err := rows.Scan(
			&c.ID,
			&c.Version,
			&c.Status,
			&c.LastHeartbeat,
			&c.RegisteredAt,
			&c.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// MarkStaleConnectorsOffline marks connectors with stale heartbeat as OFFLINE.
func (db *Database) MarkStaleConnectorsOffline(threshold time.Duration) (int, error) {
	cutoff := time.Now().Add(-threshold)
	query := `
		UPDATE connectors
		SET status = 'OFFLINE'
		WHERE status = 'ONLINE' AND last_heartbeat < ?
	`
	result, err := db.conn.Exec(query, cutoff)
	if err != nil {
		return 0, err
	}
	rows, err := result.RowsAffected()
	return int(rows), err
}

// CreateScan inserts a new scan request.
func (db *Database) CreateScan(scanID string, cidrs []string, ports []uint32) error {
	cidrsJSON, err := json.Marshal(cidrs)
	if err != nil {
		return err
	}
	portsJSON, err := json.Marshal(ports)
	if err != nil {
		return err
	}

	query := `
		INSERT INTO scans (id, cidrs_json, ports_json, status)
		VALUES (?, ?, ?, 'pending')
	`
	_, err = db.conn.Exec(query, scanID, string(cidrsJSON), string(portsJSON))
	return err
}

// MarkScanRunning marks scan as running and records assigned connector.
func (db *Database) MarkScanRunning(scanID, connectorID string) error {
	query := `
		UPDATE scans
		SET status = 'running', connector_id = ?, error_message = NULL
		WHERE id = ?
	`
	result, err := db.conn.Exec(query, connectorID, scanID)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return fmt.Errorf("scan not found: %s", scanID)
	}
	return nil
}

// UpdateScanStatus updates scan status and optional error.
func (db *Database) UpdateScanStatus(scanID, status string, errMsg *string) error {
	now := time.Now()

	var query string
	var args []interface{}
	if status == "completed" || status == "failed" {
		query = `
			UPDATE scans
			SET status = ?, error_message = ?, completed_at = ?
			WHERE id = ?
		`
		args = []interface{}{status, errMsg, now, scanID}
	} else {
		query = `
			UPDATE scans
			SET status = ?, error_message = ?
			WHERE id = ?
		`
		args = []interface{}{status, errMsg, scanID}
	}

	result, err := db.conn.Exec(query, args...)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return fmt.Errorf("scan not found: %s", scanID)
	}
	return nil
}

// GetScan returns one scan by id.
func (db *Database) GetScan(scanID string) (*Scan, error) {
	query := `
		SELECT id, connector_id, cidrs_json, ports_json, status, error_message,
		       created_at, updated_at, completed_at
		FROM scans
		WHERE id = ?
	`
	var cidrsJSON string
	var portsJSON string
	scan := &Scan{}
	err := db.conn.QueryRow(query, scanID).Scan(
		&scan.ID,
		&scan.ConnectorID,
		&cidrsJSON,
		&portsJSON,
		&scan.Status,
		&scan.Error,
		&scan.CreatedAt,
		&scan.UpdatedAt,
		&scan.CompletedAt,
	)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("scan not found: %s", scanID)
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(cidrsJSON), &scan.CIDRs); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(portsJSON), &scan.Ports); err != nil {
		return nil, err
	}
	return scan, nil
}

// ListScans returns scan requests ordered by creation time descending.
func (db *Database) ListScans() ([]*Scan, error) {
	query := `
		SELECT id, connector_id, cidrs_json, ports_json, status, error_message,
		       created_at, updated_at, completed_at
		FROM scans
		ORDER BY created_at DESC
	`
	rows, err := db.conn.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*Scan
	for rows.Next() {
		var cidrsJSON string
		var portsJSON string
		scan := &Scan{}
		if err := rows.Scan(
			&scan.ID,
			&scan.ConnectorID,
			&cidrsJSON,
			&portsJSON,
			&scan.Status,
			&scan.Error,
			&scan.CreatedAt,
			&scan.UpdatedAt,
			&scan.CompletedAt,
		); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(cidrsJSON), &scan.CIDRs); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(portsJSON), &scan.Ports); err != nil {
			return nil, err
		}
		out = append(out, scan)
	}
	return out, rows.Err()
}

// ReplaceScanResults overwrites scan results atomically.
func (db *Database) ReplaceScanResults(scanID, connectorID string, rows []ScanResult) error {
	tx, err := db.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM scan_results WHERE scan_id = ?`, scanID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM discovered_resources WHERE scan_id = ?`, scanID); err != nil {
		return err
	}

	stmt, err := tx.Prepare(`
		INSERT INTO scan_results (scan_id, ip, port, protocol, seen_at)
		VALUES (?, ?, ?, ?, ?)
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	now := time.Now()
	for _, row := range rows {
		if _, err := stmt.Exec(scanID, row.IP, row.Port, row.Protocol, now); err != nil {
			return err
		}
	}

	resourceStmt, err := tx.Prepare(`
		INSERT INTO discovered_resources (
			id, scan_id, connector_id, ip, port, protocol, status, last_seen
		) VALUES (?, ?, ?, ?, ?, ?, 'DISCOVERED', ?)
	`)
	if err != nil {
		return err
	}
	defer resourceStmt.Close()

	for _, row := range rows {
		resourceID := makeResourceID(scanID, row.IP, row.Port, row.Protocol)
		if _, err := resourceStmt.Exec(resourceID, scanID, connectorID, row.IP, row.Port, row.Protocol, now); err != nil {
			return err
		}
	}

	if err := tx.Commit(); err != nil {
		return err
	}
	return nil
}

func makeResourceID(scanID, ip string, port uint32, protocol string) string {
	sum := sha1.Sum([]byte(fmt.Sprintf("%s|%s|%d|%s", scanID, ip, port, protocol)))
	return hex.EncodeToString(sum[:])
}

// ListScanResults returns discovered resources for a scan.
func (db *Database) ListScanResults(scanID string) ([]*ScanResult, error) {
	query := `
		SELECT scan_id, ip, port, protocol, seen_at
		FROM scan_results
		WHERE scan_id = ?
		ORDER BY ip ASC, port ASC
	`
	rows, err := db.conn.Query(query, scanID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*ScanResult
	for rows.Next() {
		row := &ScanResult{}
		if err := rows.Scan(
			&row.ScanID,
			&row.IP,
			&row.Port,
			&row.Protocol,
			&row.SeenAt,
		); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// ListDiscoveredResourcesByScan returns discovered resources for a scan.
func (db *Database) ListDiscoveredResourcesByScan(scanID string) ([]*DiscoveredResource, error) {
	query := `
		SELECT id, scan_id, connector_id, agent_id, ip, port, protocol, status, error_message,
		       last_seen, created_at, updated_at
		FROM discovered_resources
		WHERE scan_id = ?
		ORDER BY ip ASC, port ASC
	`
	rows, err := db.conn.Query(query, scanID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*DiscoveredResource
	for rows.Next() {
		r := &DiscoveredResource{}
		if err := rows.Scan(
			&r.ID,
			&r.ScanID,
			&r.ConnectorID,
			&r.AgentID,
			&r.IP,
			&r.Port,
			&r.Protocol,
			&r.Status,
			&r.Error,
			&r.LastSeen,
			&r.CreatedAt,
			&r.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetDiscoveredResource returns one resource by id.
func (db *Database) GetDiscoveredResource(resourceID string) (*DiscoveredResource, error) {
	query := `
		SELECT id, scan_id, connector_id, agent_id, ip, port, protocol, status, error_message,
		       last_seen, created_at, updated_at
		FROM discovered_resources
		WHERE id = ?
	`
	r := &DiscoveredResource{}
	err := db.conn.QueryRow(query, resourceID).Scan(
		&r.ID,
		&r.ScanID,
		&r.ConnectorID,
		&r.AgentID,
		&r.IP,
		&r.Port,
		&r.Protocol,
		&r.Status,
		&r.Error,
		&r.LastSeen,
		&r.CreatedAt,
		&r.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("resource not found: %s", resourceID)
	}
	return r, err
}

// UpdateDiscoveredResourceStatus updates resource status and optional error.
func (db *Database) UpdateDiscoveredResourceStatus(resourceID, status string, errMsg *string) error {
	query := `
		UPDATE discovered_resources
		SET status = ?, error_message = ?, last_seen = ?
		WHERE id = ?
	`
	now := time.Now()
	result, err := db.conn.Exec(query, status, errMsg, now, resourceID)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return fmt.Errorf("resource not found: %s", resourceID)
	}
	return nil
}

// AssignDiscoveredResourceAgent binds a resource to an agent.
func (db *Database) AssignDiscoveredResourceAgent(resourceID, agentID string) error {
	query := `
		UPDATE discovered_resources
		SET agent_id = ?, last_seen = ?
		WHERE id = ?
	`
	now := time.Now()
	result, err := db.conn.Exec(query, agentID, now, resourceID)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return fmt.Errorf("resource not found: %s", resourceID)
	}
	return nil
}

// ListDiscoveredResources returns discovered resources with optional status and connector filters.
func (db *Database) ListDiscoveredResources(status, connectorID string) ([]*DiscoveredResource, error) {
	query := `
		SELECT id, scan_id, connector_id, agent_id, ip, port, protocol, status, error_message,
		       last_seen, created_at, updated_at
		FROM discovered_resources
	`
	args := make([]interface{}, 0, 2)
	conds := make([]string, 0, 2)
	if status != "" {
		conds = append(conds, "status = ?")
		args = append(args, status)
	}
	if connectorID != "" {
		conds = append(conds, "connector_id = ?")
		args = append(args, connectorID)
	}
	if len(conds) > 0 {
		query += " WHERE " + strings.Join(conds, " AND ")
	}
	query += " ORDER BY updated_at DESC, ip ASC, port ASC"

	rows, err := db.conn.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*DiscoveredResource
	for rows.Next() {
		r := &DiscoveredResource{}
		if err := rows.Scan(
			&r.ID,
			&r.ScanID,
			&r.ConnectorID,
			&r.AgentID,
			&r.IP,
			&r.Port,
			&r.Protocol,
			&r.Status,
			&r.Error,
			&r.LastSeen,
			&r.CreatedAt,
			&r.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
