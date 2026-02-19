package server

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/ztna-system/controller/db"
)

// HTTPServer provides an HTTP API for Controller UI and automation commands.
type HTTPServer struct {
	database          *db.Database
	streamManager     *StreamManager
	commandSender     *CommandSender
	connectorRegistry *ConnectorRegistry
	scanStore         *ScanStore
	enrollmentSigner  *EnrollmentSigner
	accessTokens      *AccessTokenManager
	port              string
}

// NewHTTPServer creates a new HTTP API server.
func NewHTTPServer(
	database *db.Database,
	streamMgr *StreamManager,
	connectorRegistry *ConnectorRegistry,
	scanStore *ScanStore,
	enrollmentSigner *EnrollmentSigner,
	port string,
) *HTTPServer {
	cmdSender := NewCommandSender(database, streamMgr, connectorRegistry)

	return &HTTPServer{
		database:          database,
		streamManager:     streamMgr,
		commandSender:     cmdSender,
		connectorRegistry: connectorRegistry,
		scanStore:         scanStore,
		enrollmentSigner:  enrollmentSigner,
		accessTokens:      NewAccessTokenManager(10 * time.Minute),
		port:              port,
	}
}

// Start starts the HTTP server
func (s *HTTPServer) Start() error {
	mux := http.NewServeMux()

	// Register routes
	mux.HandleFunc("/api/agents", s.handleListAgents)
	mux.HandleFunc("/api/agents/", s.handleGetAgent)
	mux.HandleFunc("/api/protect", s.handleProtect)
	mux.HandleFunc("/api/unprotect", s.handleUnprotect)
	mux.HandleFunc("/api/ping", s.handlePing)
	mux.HandleFunc("/api/scans", s.handleCreateScan)
	mux.HandleFunc("/api/scans/", s.handleScanByIDRoutes)
	mux.HandleFunc("/api/scans/list", s.handleListScans)
	mux.HandleFunc("/api/scans/results", s.handleScanResults)
	mux.HandleFunc("/api/connectors", s.handleListConnectors)
	mux.HandleFunc("/api/resources", s.handleListResources)
	mux.HandleFunc("/api/resources/access", s.handleListResourceAccess)
	mux.HandleFunc("/api/resources/access/validate", s.handleValidateResourceAccess)
	mux.HandleFunc("/api/resources/", s.handleResourceRoutes)
	mux.HandleFunc("/api/enroll", s.handleEnrollment)

	// Listen on all interfaces (0.0.0.0) instead of just localhost
	addr := "0.0.0.0:" + s.port
	log.Printf("✓ HTTP API listening on %s", addr)
	log.Printf("  Access from LAN: http://<controller-ip>:%s", s.port)

	return http.ListenAndServe(addr, withCORS(mux))
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// handleListAgents returns list of all agents
func (s *HTTPServer) handleListAgents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	agents, err := s.database.ListAgents()
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to list agents: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"agents": agents,
		"count":  len(agents),
	})
}

// handleGetAgent returns details about a specific agent
func (s *HTTPServer) handleGetAgent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Extract agent ID from path: /api/agents/{id}
	agentID := r.URL.Path[len("/api/agents/"):]
	if agentID == "" {
		http.Error(w, "Agent ID required", http.StatusBadRequest)
		return
	}

	agent, err := s.database.GetAgent(agentID)
	if err != nil {
		http.Error(w, fmt.Sprintf("Agent not found: %v", err), http.StatusNotFound)
		return
	}

	// Get policies (always return empty array, not nil)
	policies, err := s.database.ListActivePoliciesByAgent(agentID)
	if err != nil || policies == nil {
		policies = []*db.Policy{}
	}

	// Get recent commands (always return empty array, not nil)
	commands, err := s.database.ListCommandsByAgent(agentID, 10)
	if err != nil || commands == nil {
		commands = []*db.Command{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"agent":    agent,
		"policies": policies,
		"commands": commands,
	})
}

// ProtectRequest represents a protect command request
type ProtectRequest struct {
	AgentID  string `json:"agent_id"`
	Port     int32  `json:"port"`
	Protocol string `json:"protocol"`
}

// handleProtect handles PROTECT command
func (s *HTTPServer) handleProtect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req ProtectRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, fmt.Sprintf("Invalid request: %v", err), http.StatusBadRequest)
		return
	}

	// Validate request
	if req.AgentID == "" {
		http.Error(w, "agent_id is required", http.StatusBadRequest)
		return
	}
	if req.Port == 0 {
		http.Error(w, "port is required", http.StatusBadRequest)
		return
	}
	if req.Protocol == "" {
		req.Protocol = "TCP"
	}

	// Send command
	err := s.commandSender.SendProtectCommand(req.AgentID, req.Port, req.Protocol)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to send command: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": fmt.Sprintf("PROTECT command sent for port %d", req.Port),
	})
}

// UnprotectRequest represents an unprotect command request
type UnprotectRequest struct {
	AgentID string `json:"agent_id"`
	Port    int32  `json:"port"`
}

// handleUnprotect handles UNPROTECT command
func (s *HTTPServer) handleUnprotect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req UnprotectRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, fmt.Sprintf("Invalid request: %v", err), http.StatusBadRequest)
		return
	}

	// Validate request
	if req.AgentID == "" {
		http.Error(w, "agent_id is required", http.StatusBadRequest)
		return
	}
	if req.Port == 0 {
		http.Error(w, "port is required", http.StatusBadRequest)
		return
	}

	// Send command
	err := s.commandSender.SendUnprotectCommand(req.AgentID, req.Port)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to send command: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": fmt.Sprintf("UNPROTECT command sent for port %d", req.Port),
	})
}

// PingRequest represents a ping command request
type PingRequest struct {
	AgentID string `json:"agent_id"`
}

// handlePing handles PING command
func (s *HTTPServer) handlePing(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req PingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, fmt.Sprintf("Invalid request: %v", err), http.StatusBadRequest)
		return
	}

	if req.AgentID == "" {
		http.Error(w, "agent_id is required", http.StatusBadRequest)
		return
	}

	// Send ping
	err := s.commandSender.SendPingCommand(req.AgentID)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to send ping: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "PING sent",
	})
}
