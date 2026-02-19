package db

import (
	"database/sql"
	"fmt"
	"time"
)

// CreatePolicy inserts a new policy
func (db *Database) CreatePolicy(policy *Policy) error {
	query := `
		INSERT INTO policies (id, agent_id, action, port, protocol, status)
		VALUES (?, ?, ?, ?, ?, ?)
	`
	_, err := db.conn.Exec(query,
		policy.ID,
		policy.AgentID,
		policy.Action,
		policy.Port,
		policy.Protocol,
		policy.Status,
	)
	return err
}

// GetPolicy retrieves a policy by ID
func (db *Database) GetPolicy(id string) (*Policy, error) {
	query := `
		SELECT id, agent_id, action, port, protocol, status, created_at, applied_at, error_message
		FROM policies WHERE id = ?
	`
	policy := &Policy{}
	err := db.conn.QueryRow(query, id).Scan(
		&policy.ID,
		&policy.AgentID,
		&policy.Action,
		&policy.Port,
		&policy.Protocol,
		&policy.Status,
		&policy.CreatedAt,
		&policy.AppliedAt,
		&policy.ErrorMessage,
	)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("policy not found: %s", id)
	}
	return policy, err
}

// ListPoliciesByAgent returns all policies for a specific agent
func (db *Database) ListPoliciesByAgent(agentID string) ([]*Policy, error) {
	query := `
		SELECT id, agent_id, action, port, protocol, status, created_at, applied_at, error_message
		FROM policies WHERE agent_id = ? ORDER BY created_at DESC
	`
	rows, err := db.conn.Query(query, agentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var policies []*Policy
	for rows.Next() {
		policy := &Policy{}
		err := rows.Scan(
			&policy.ID,
			&policy.AgentID,
			&policy.Action,
			&policy.Port,
			&policy.Protocol,
			&policy.Status,
			&policy.CreatedAt,
			&policy.AppliedAt,
			&policy.ErrorMessage,
		)
		if err != nil {
			return nil, err
		}
		policies = append(policies, policy)
	}
	return policies, rows.Err()
}

// ListActivePoliciesByAgent returns all ACTIVE policies for an agent
func (db *Database) ListActivePoliciesByAgent(agentID string) ([]*Policy, error) {
	query := `
		SELECT id, agent_id, action, port, protocol, status, created_at, applied_at, error_message
		FROM policies WHERE agent_id = ? AND status = 'ACTIVE' ORDER BY created_at DESC
	`
	rows, err := db.conn.Query(query, agentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var policies []*Policy
	for rows.Next() {
		policy := &Policy{}
		err := rows.Scan(
			&policy.ID,
			&policy.AgentID,
			&policy.Action,
			&policy.Port,
			&policy.Protocol,
			&policy.Status,
			&policy.CreatedAt,
			&policy.AppliedAt,
			&policy.ErrorMessage,
		)
		if err != nil {
			return nil, err
		}
		policies = append(policies, policy)
	}
	return policies, rows.Err()
}

// UpdatePolicyStatus updates the status of a policy
func (db *Database) UpdatePolicyStatus(id string, status string, errorMsg *string) error {
	var query string
	var args []interface{}

	if status == "ACTIVE" {
		now := time.Now()
		query = `UPDATE policies SET status = ?, applied_at = ?, error_message = ? WHERE id = ?`
		args = []interface{}{status, now, errorMsg, id}
	} else {
		query = `UPDATE policies SET status = ?, error_message = ? WHERE id = ?`
		args = []interface{}{status, errorMsg, id}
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
		return fmt.Errorf("policy not found: %s", id)
	}
	return nil
}

// GetActivePolicyByPort checks if there's an active PROTECT policy for a port
func (db *Database) GetActivePolicyByPort(agentID string, port int) (*Policy, error) {
	query := `
		SELECT id, agent_id, action, port, protocol, status, created_at, applied_at, error_message
		FROM policies 
		WHERE agent_id = ? AND port = ? AND action = 'PROTECT' AND status = 'ACTIVE'
		LIMIT 1
	`
	policy := &Policy{}
	err := db.conn.QueryRow(query, agentID, port).Scan(
		&policy.ID,
		&policy.AgentID,
		&policy.Action,
		&policy.Port,
		&policy.Protocol,
		&policy.Status,
		&policy.CreatedAt,
		&policy.AppliedAt,
		&policy.ErrorMessage,
	)
	if err == sql.ErrNoRows {
		return nil, nil // No active policy found
	}
	return policy, err
}

// DeletePolicy removes a policy
func (db *Database) DeletePolicy(id string) error {
	query := `DELETE FROM policies WHERE id = ?`
	result, err := db.conn.Exec(query, id)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return fmt.Errorf("policy not found: %s", id)
	}
	return nil
}
