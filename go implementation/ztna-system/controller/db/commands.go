package db

import (
	"database/sql"
	"fmt"
	"time"
)

// CreateCommand inserts a new command
func (db *Database) CreateCommand(cmd *Command) error {
	query := `
		INSERT INTO commands (id, agent_id, type, payload, status)
		VALUES (?, ?, ?, ?, ?)
	`
	_, err := db.conn.Exec(query,
		cmd.ID,
		cmd.AgentID,
		cmd.Type,
		cmd.Payload,
		cmd.Status,
	)
	return err
}

// GetCommand retrieves a command by ID
func (db *Database) GetCommand(id string) (*Command, error) {
	query := `
		SELECT id, agent_id, type, payload, status, sent_at, completed_at, response, error_message
		FROM commands WHERE id = ?
	`
	cmd := &Command{}
	err := db.conn.QueryRow(query, id).Scan(
		&cmd.ID,
		&cmd.AgentID,
		&cmd.Type,
		&cmd.Payload,
		&cmd.Status,
		&cmd.SentAt,
		&cmd.CompletedAt,
		&cmd.Response,
		&cmd.ErrorMessage,
	)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("command not found: %s", id)
	}
	return cmd, err
}

// UpdateCommandStatus updates command status with response
func (db *Database) UpdateCommandStatus(id string, status string, response *string, errorMsg *string) error {
	now := time.Now()
	query := `
		UPDATE commands 
		SET status = ?, completed_at = ?, response = ?, error_message = ? 
		WHERE id = ?
	`
	result, err := db.conn.Exec(query, status, now, response, errorMsg, id)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return fmt.Errorf("command not found: %s", id)
	}
	return nil
}

// ListCommandsByAgent returns all commands for an agent
func (db *Database) ListCommandsByAgent(agentID string, limit int) ([]*Command, error) {
	query := `
		SELECT id, agent_id, type, payload, status, sent_at, completed_at, response, error_message
		FROM commands WHERE agent_id = ? ORDER BY sent_at DESC LIMIT ?
	`
	rows, err := db.conn.Query(query, agentID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var commands []*Command
	for rows.Next() {
		cmd := &Command{}
		err := rows.Scan(
			&cmd.ID,
			&cmd.AgentID,
			&cmd.Type,
			&cmd.Payload,
			&cmd.Status,
			&cmd.SentAt,
			&cmd.CompletedAt,
			&cmd.Response,
			&cmd.ErrorMessage,
		)
		if err != nil {
			return nil, err
		}
		commands = append(commands, cmd)
	}
	return commands, rows.Err()
}

// GetPendingCommands returns commands that were sent but not completed
func (db *Database) GetPendingCommands(agentID string) ([]*Command, error) {
	query := `
		SELECT id, agent_id, type, payload, status, sent_at, completed_at, response, error_message
		FROM commands WHERE agent_id = ? AND status = 'SENT' ORDER BY sent_at ASC
	`
	rows, err := db.conn.Query(query, agentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var commands []*Command
	for rows.Next() {
		cmd := &Command{}
		err := rows.Scan(
			&cmd.ID,
			&cmd.AgentID,
			&cmd.Type,
			&cmd.Payload,
			&cmd.Status,
			&cmd.SentAt,
			&cmd.CompletedAt,
			&cmd.Response,
			&cmd.ErrorMessage,
		)
		if err != nil {
			return nil, err
		}
		commands = append(commands, cmd)
	}
	return commands, rows.Err()
}

// MarkCommandTimeout marks commands as TIMEOUT if they're too old
func (db *Database) MarkCommandTimeout(timeout time.Duration) (int, error) {
	cutoff := time.Now().Add(-timeout)
	query := `
		UPDATE commands 
		SET status = 'TIMEOUT', error_message = 'Command timed out' 
		WHERE status = 'SENT' AND sent_at < ?
	`
	result, err := db.conn.Exec(query, cutoff)
	if err != nil {
		return 0, err
	}
	rows, err := result.RowsAffected()
	return int(rows), err
}

// --- Audit Log Operations ---

// CreateAuditLog inserts a new audit log entry
func (db *Database) CreateAuditLog(log *AuditLog) error {
	query := `
		INSERT INTO audit_log (event_type, agent_id, user, action, details)
		VALUES (?, ?, ?, ?, ?)
	`
	result, err := db.conn.Exec(query,
		log.EventType,
		log.AgentID,
		log.User,
		log.Action,
		log.Details,
	)
	if err != nil {
		return err
	}
	id, err := result.LastInsertId()
	if err == nil {
		log.ID = id
	}
	return nil
}

// ListAuditLogs returns recent audit log entries
func (db *Database) ListAuditLogs(limit int) ([]*AuditLog, error) {
	query := `
		SELECT id, timestamp, event_type, agent_id, user, action, details
		FROM audit_log ORDER BY timestamp DESC LIMIT ?
	`
	rows, err := db.conn.Query(query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var logs []*AuditLog
	for rows.Next() {
		log := &AuditLog{}
		err := rows.Scan(
			&log.ID,
			&log.Timestamp,
			&log.EventType,
			&log.AgentID,
			&log.User,
			&log.Action,
			&log.Details,
		)
		if err != nil {
			return nil, err
		}
		logs = append(logs, log)
	}
	return logs, rows.Err()
}

// ListAuditLogsByAgent returns audit logs for a specific agent
func (db *Database) ListAuditLogsByAgent(agentID string, limit int) ([]*AuditLog, error) {
	query := `
		SELECT id, timestamp, event_type, agent_id, user, action, details
		FROM audit_log WHERE agent_id = ? ORDER BY timestamp DESC LIMIT ?
	`
	rows, err := db.conn.Query(query, agentID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var logs []*AuditLog
	for rows.Next() {
		log := &AuditLog{}
		err := rows.Scan(
			&log.ID,
			&log.Timestamp,
			&log.EventType,
			&log.AgentID,
			&log.User,
			&log.Action,
			&log.Details,
		)
		if err != nil {
			return nil, err
		}
		logs = append(logs, log)
	}
	return logs, rows.Err()
}
