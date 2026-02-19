package server

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/google/uuid"
	cpb "github.com/ztna-system/proto/controlplane"
)

type CreateScanRequest struct {
	CIDRs      []string `json:"cidrs"`
	Ports      []uint32 `json:"ports"`
	MaxHosts   uint32   `json:"max_hosts"`
	TimeoutSec uint32   `json:"timeout_sec"`
	RateLimit  uint32   `json:"rate_limit"`
}

func (s *HTTPServer) handleCreateScan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req CreateScanRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, fmt.Sprintf("invalid json: %v", err), http.StatusBadRequest)
		return
	}
	if len(req.CIDRs) == 0 || len(req.Ports) == 0 {
		http.Error(w, "cidrs and ports are required", http.StatusBadRequest)
		return
	}
	if req.MaxHosts == 0 {
		req.MaxHosts = 256
	}
	if req.TimeoutSec == 0 {
		req.TimeoutSec = 5
	}
	if req.RateLimit == 0 {
		req.RateLimit = 50
	}

	scanID := uuid.NewString()
	if err := s.database.CreateScan(scanID, req.CIDRs, req.Ports); err != nil {
		http.Error(w, fmt.Sprintf("failed to create scan: %v", err), http.StatusInternalServerError)
		return
	}

	connector, ok := s.connectorRegistry.PickAvailable()
	if !ok {
		log.Printf("scan %s created but no connector is currently active", scanID)
		scan, err := s.database.GetScan(scanID)
		if err != nil {
			http.Error(w, fmt.Sprintf("failed to load scan: %v", err), http.StatusInternalServerError)
			return
		}
		s.writeJSON(w, scan)
		return
	}

	cmd := &cpb.ControllerToConnector{
		Payload: &cpb.ControllerToConnector_Scan{
			Scan: &cpb.ScanCommand{
				CommandId:  scanID,
				Cidrs:      req.CIDRs,
				Ports:      req.Ports,
				MaxHosts:   req.MaxHosts,
				TimeoutSec: req.TimeoutSec,
				RateLimit:  req.RateLimit,
			},
		},
	}

	if err := connector.Stream.Send(cmd); err != nil {
		errMsg := err.Error()
		_ = s.database.UpdateScanStatus(scanID, "failed", &errMsg)
		http.Error(w, fmt.Sprintf("failed to dispatch scan: %v", err), http.StatusInternalServerError)
		return
	}

	if err := s.database.MarkScanRunning(scanID, connector.ID); err != nil {
		http.Error(w, fmt.Sprintf("failed to mark scan running: %v", err), http.StatusInternalServerError)
		return
	}

	log.Printf("scan dispatched: scan_id=%s connector=%s", scanID, connector.ID)
	scan, err := s.database.GetScan(scanID)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to load scan: %v", err), http.StatusInternalServerError)
		return
	}
	s.writeJSON(w, scan)
}

func (s *HTTPServer) handleListScans(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	scans, err := s.database.ListScans()
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to list scans: %v", err), http.StatusInternalServerError)
		return
	}
	s.writeJSON(w, scans)
}

func (s *HTTPServer) handleScanResults(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	scanID := r.URL.Query().Get("id")
	if scanID == "" {
		http.Error(w, "missing id", http.StatusBadRequest)
		return
	}

	results, err := s.database.ListScanResults(scanID)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to list scan results: %v", err), http.StatusInternalServerError)
		return
	}
	s.writeJSON(w, results)
}

func (s *HTTPServer) handleScanByIDRoutes(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/scans/")
	path = strings.Trim(path, "/")
	if path == "" {
		http.NotFound(w, r)
		return
	}

	parts := strings.Split(path, "/")
	scanID := parts[0]

	if len(parts) == 1 {
		s.handleGetScanByID(w, r, scanID)
		return
	}

	if len(parts) == 2 && parts[1] == "results" {
		s.handleScanResultsByID(w, r, scanID)
		return
	}

	http.NotFound(w, r)
}

func (s *HTTPServer) handleGetScanByID(w http.ResponseWriter, r *http.Request, scanID string) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	scan, err := s.database.GetScan(scanID)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to get scan: %v", err), http.StatusNotFound)
		return
	}

	s.writeJSON(w, scan)
}

func (s *HTTPServer) handleScanResultsByID(w http.ResponseWriter, r *http.Request, scanID string) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	results, err := s.database.ListDiscoveredResourcesByScan(scanID)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to list discovered resources: %v", err), http.StatusInternalServerError)
		return
	}

	s.writeJSON(w, results)
}

type ProtectResourceHTTPRequest struct {
	AgentID      string `json:"agent_id"`
	Protocol     string `json:"protocol"`
	IFace        string `json:"interface"`
	DeliveryMode string `json:"delivery_mode"` // direct (default), connector
}

type UnprotectResourceHTTPRequest struct {
	DeliveryMode string `json:"delivery_mode"` // direct (default), connector
}

func (s *HTTPServer) handleResourceRoutes(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/resources/")
	path = strings.Trim(path, "/")
	if path == "" {
		http.NotFound(w, r)
		return
	}

	parts := strings.Split(path, "/")
	if len(parts) != 2 {
		http.NotFound(w, r)
		return
	}

	resourceID := parts[0]
	switch parts[1] {
	case "protect":
		s.handleProtectResource(w, r, resourceID)
	case "unprotect":
		s.handleUnprotectResource(w, r, resourceID)
	default:
		http.NotFound(w, r)
	}
}

func (s *HTTPServer) handleProtectResource(w http.ResponseWriter, r *http.Request, resourceID string) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req ProtectResourceHTTPRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, fmt.Sprintf("invalid json: %v", err), http.StatusBadRequest)
		return
	}
	if req.AgentID == "" {
		http.Error(w, "agent_id is required", http.StatusBadRequest)
		return
	}

	resource, err := s.database.GetDiscoveredResource(resourceID)
	if err != nil {
		http.Error(w, fmt.Sprintf("resource not found: %v", err), http.StatusNotFound)
		return
	}

	protocol := strings.ToUpper(strings.TrimSpace(req.Protocol))
	if protocol == "" {
		protocol = strings.ToUpper(resource.Protocol)
	}
	if protocol == "" {
		protocol = "TCP"
	}

	delivery := strings.ToLower(strings.TrimSpace(req.DeliveryMode))
	if delivery == "" {
		delivery = "direct"
	}

	var commandID string
	if delivery == "connector" {
		if resource.ConnectorID == nil || *resource.ConnectorID == "" {
			http.Error(w, "resource has no connector_id for connector delivery", http.StatusBadRequest)
			return
		}
		commandID, err = s.commandSender.SendProtectViaConnector(*resource.ConnectorID, req.AgentID, int32(resource.Port), protocol, resourceID)
	} else {
		commandID, err = s.commandSender.SendProtectCommandForResource(req.AgentID, int32(resource.Port), protocol, resourceID)
	}
	if err != nil {
		msg := err.Error()
		_ = s.database.UpdateDiscoveredResourceStatus(resourceID, "ERROR", &msg)
		http.Error(w, fmt.Sprintf("failed to protect resource: %v", err), http.StatusInternalServerError)
		return
	}

	if err := s.database.AssignDiscoveredResourceAgent(resourceID, req.AgentID); err != nil {
		http.Error(w, fmt.Sprintf("failed to assign resource agent: %v", err), http.StatusInternalServerError)
		return
	}
	if err := s.database.UpdateDiscoveredResourceStatus(resourceID, "PROTECT_PENDING", nil); err != nil {
		http.Error(w, fmt.Sprintf("failed to update resource status: %v", err), http.StatusInternalServerError)
		return
	}

	updated, _ := s.database.GetDiscoveredResource(resourceID)
	s.writeJSON(w, map[string]interface{}{
		"success":  true,
		"message":  "PROTECT command sent",
		"command":  commandID,
		"delivery": delivery,
		"resource": updated,
	})
}

func (s *HTTPServer) handleUnprotectResource(w http.ResponseWriter, r *http.Request, resourceID string) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req UnprotectResourceHTTPRequest
	_ = json.NewDecoder(r.Body).Decode(&req)

	resource, err := s.database.GetDiscoveredResource(resourceID)
	if err != nil {
		http.Error(w, fmt.Sprintf("resource not found: %v", err), http.StatusNotFound)
		return
	}
	if resource.AgentID == nil || *resource.AgentID == "" {
		http.Error(w, "resource has no assigned agent_id, protect first", http.StatusBadRequest)
		return
	}

	delivery := strings.ToLower(strings.TrimSpace(req.DeliveryMode))
	if delivery == "" {
		delivery = "direct"
	}

	var commandID string
	if delivery == "connector" {
		if resource.ConnectorID == nil || *resource.ConnectorID == "" {
			http.Error(w, "resource has no connector_id for connector delivery", http.StatusBadRequest)
			return
		}
		commandID, err = s.commandSender.SendUnprotectViaConnector(*resource.ConnectorID, *resource.AgentID, int32(resource.Port), resourceID)
	} else {
		commandID, err = s.commandSender.SendUnprotectCommandForResource(*resource.AgentID, int32(resource.Port), resourceID)
	}
	if err != nil {
		msg := err.Error()
		_ = s.database.UpdateDiscoveredResourceStatus(resourceID, "ERROR", &msg)
		http.Error(w, fmt.Sprintf("failed to unprotect resource: %v", err), http.StatusInternalServerError)
		return
	}

	if err := s.database.UpdateDiscoveredResourceStatus(resourceID, "UNPROTECT_PENDING", nil); err != nil {
		http.Error(w, fmt.Sprintf("failed to update resource status: %v", err), http.StatusInternalServerError)
		return
	}

	updated, _ := s.database.GetDiscoveredResource(resourceID)
	s.writeJSON(w, map[string]interface{}{
		"success":  true,
		"message":  "UNPROTECT command sent",
		"command":  commandID,
		"delivery": delivery,
		"resource": updated,
	})
}

func (s *HTTPServer) handleListConnectors(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	connectors, err := s.database.ListConnectors()
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to list connectors: %v", err), http.StatusInternalServerError)
		return
	}

	s.writeJSON(w, map[string]interface{}{
		"connectors": connectors,
		"count":      len(connectors),
	})
}

func (s *HTTPServer) handleListResources(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	connectorID := strings.TrimSpace(r.URL.Query().Get("connector_id"))
	rows, err := s.database.ListDiscoveredResources(status, connectorID)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to list resources: %v", err), http.StatusInternalServerError)
		return
	}
	s.writeJSON(w, map[string]interface{}{
		"resources": rows,
		"count":     len(rows),
	})
}

type ResourceAccessView struct {
	ResourceID  string `json:"resource_id"`
	ConnectorID string `json:"connector_id,omitempty"`
	AgentID     string `json:"agent_id,omitempty"`
	TargetIP    string `json:"target_ip"`
	TargetPort  int    `json:"target_port"`
	AccessPort  int    `json:"access_port"`
	AccessHost  string `json:"access_host"`
	AccessURL   string `json:"access_url"`
	AccessToken string `json:"access_token,omitempty"`
	Status      string `json:"status"`
}

func (s *HTTPServer) handleListResourceAccess(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	connectorID := strings.TrimSpace(r.URL.Query().Get("connector_id"))
	accessHost := strings.TrimSpace(r.URL.Query().Get("access_host"))
	if accessHost == "" {
		accessHost = strings.TrimSpace(os.Getenv("CONNECTOR_PUBLIC_HOST"))
	}
	if accessHost == "" {
		accessHost = r.Host
		if strings.Contains(accessHost, ":") {
			accessHost = strings.Split(accessHost, ":")[0]
		}
	}

	basePort := 18080
	if envBase := strings.TrimSpace(os.Getenv("CONNECTOR_ACCESS_GATEWAY_PORT")); envBase != "" {
		var parsed int
		if _, err := fmt.Sscanf(envBase, "%d", &parsed); err == nil && parsed > 0 && parsed < 65535 {
			basePort = parsed
		}
	}

	rows, err := s.database.ListDiscoveredResources("PROTECTED", connectorID)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to list protected resources: %v", err), http.StatusInternalServerError)
		return
	}

	out := make([]ResourceAccessView, 0, len(rows))
	for _, row := range rows {
		connID := ""
		if row.ConnectorID != nil {
			connID = *row.ConnectorID
		}
		agentID := ""
		if row.AgentID != nil {
			agentID = *row.AgentID
		}
		token := ""
		if s.accessTokens != nil {
			token = s.accessTokens.Mint(row.ID, connID)
		}
		accessPort := basePort
		accessURL := fmt.Sprintf("http://%s:%d/access/%s", accessHost, accessPort, row.ID)
		if token != "" {
			accessURL = accessURL + "?token=" + token
		}
		out = append(out, ResourceAccessView{
			ResourceID:  row.ID,
			ConnectorID: connID,
			AgentID:     agentID,
			TargetIP:    row.IP,
			TargetPort:  int(row.Port),
			AccessPort:  accessPort,
			AccessHost:  accessHost,
			AccessURL:   accessURL,
			AccessToken: token,
			Status:      row.Status,
		})
	}

	s.writeJSON(w, map[string]interface{}{
		"items": out,
		"count": len(out),
	})
}

type ValidateAccessRequest struct {
	Token       string `json:"token"`
	ResourceID  string `json:"resource_id"`
	ConnectorID string `json:"connector_id"`
}

func (s *HTTPServer) handleValidateResourceAccess(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.accessTokens == nil {
		http.Error(w, "access token manager unavailable", http.StatusServiceUnavailable)
		return
	}
	var req ValidateAccessRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, fmt.Sprintf("invalid json: %v", err), http.StatusBadRequest)
		return
	}
	ok := s.accessTokens.Validate(
		strings.TrimSpace(req.Token),
		strings.TrimSpace(req.ResourceID),
		strings.TrimSpace(req.ConnectorID),
	)
	s.writeJSON(w, map[string]interface{}{"valid": ok})
}

func (s *HTTPServer) writeJSON(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(data); err != nil {
		http.Error(w, "failed to encode response", http.StatusInternalServerError)
	}
}
