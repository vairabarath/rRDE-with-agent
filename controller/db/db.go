package db

import (
	"database/sql"
	_ "embed"
	"fmt"
	"log"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

//go:embed schema.sql
var schema string

// Database wraps the SQL database connection
type Database struct {
	conn *sql.DB
}

// NewDatabase creates a new database connection and initializes schema
func NewDatabase(dbPath string) (*Database, error) {
	conn, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %v", err)
	}

	// Enable foreign keys
	if _, err := conn.Exec("PRAGMA foreign_keys = ON"); err != nil {
		conn.Close()
		return nil, fmt.Errorf("failed to enable foreign keys: %v", err)
	}

	// Enable WAL mode for better concurrency
	if _, err := conn.Exec("PRAGMA journal_mode=WAL"); err != nil {
		log.Printf("Warning: Failed to enable WAL mode: %v", err)
	}

	// Set busy timeout (milliseconds)
	if _, err := conn.Exec("PRAGMA busy_timeout = 5000"); err != nil {
		log.Printf("Warning: Failed to set busy timeout: %v", err)
	}

	db := &Database{conn: conn}

	// Initialize schema
	if err := db.initSchema(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("failed to initialize schema: %v", err)
	}

	log.Println("Database initialized successfully")
	return db, nil
}

// initSchema creates all tables if they don't exist
func (db *Database) initSchema() error {
	_, err := db.conn.Exec(schema)
	return err
}

// Close closes the database connection
func (db *Database) Close() error {
	if db.conn != nil {
		return db.conn.Close()
	}
	return nil
}

// Agent represents an agent in the database
type Agent struct {
	ID            string
	Hostname      string
	IPAddress     string
	OS            string
	Version       string
	CertificateCN string
	Status        string
	LastHeartbeat *time.Time
	RegisteredAt  time.Time
	UpdatedAt     time.Time
}

// Policy represents a protection policy
type Policy struct {
	ID           string
	AgentID      string
	Action       string
	Port         int
	Protocol     string
	Status       string
	CreatedAt    time.Time
	AppliedAt    *time.Time
	ErrorMessage *string
}

// Command represents a command sent to an agent
type Command struct {
	ID           string
	AgentID      string
	Type         string
	Payload      *string
	Status       string
	SentAt       time.Time
	CompletedAt  *time.Time
	Response     *string
	ErrorMessage *string
}

// AuditLog represents an audit log entry
type AuditLog struct {
	ID        int64
	Timestamp time.Time
	EventType string
	AgentID   *string
	User      *string
	Action    string
	Details   *string
}

// Connector represents a discovery connector in the database.
type Connector struct {
	ID            string
	Version       string
	Status        string
	LastHeartbeat *time.Time
	RegisteredAt  time.Time
	UpdatedAt     time.Time
}

// Scan represents a discovery scan request lifecycle.
type Scan struct {
	ID          string
	ConnectorID *string
	CIDRs       []string
	Ports       []uint32
	Status      string
	Error       *string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	CompletedAt *time.Time
}

// ScanResult represents a single discovered resource for a scan.
type ScanResult struct {
	ScanID   string
	IP       string
	Port     uint32
	Protocol string
	SeenAt   time.Time
}

// DiscoveredResource is the resource model used by scan->protect workflows.
type DiscoveredResource struct {
	ID          string
	ScanID      string
	ConnectorID *string
	AgentID     *string
	IP          string
	Port        uint32
	Protocol    string
	Status      string
	Error       *string
	LastSeen    time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Ping checks database connectivity
func (db *Database) Ping() error {
	return db.conn.Ping()
}

// GetConnection returns the underlying database connection
// Use with caution - prefer using the typed methods
func (db *Database) GetConnection() *sql.DB {
	return db.conn
}
