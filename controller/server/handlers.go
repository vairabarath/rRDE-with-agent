package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"

	"github.com/google/uuid"
	"github.com/ztna-system/controller/auth"
	"github.com/ztna-system/controller/db"
	pb "github.com/ztna-system/proto"
)

// ZTNAServer implements the gRPC service
type ZTNAServer struct {
	pb.UnimplementedZTNAServiceServer
	db            *db.Database
	streamManager *StreamManager
}

// NewZTNAServer creates a new ZTNA server
func NewZTNAServer(database *db.Database) *ZTNAServer {
	return &ZTNAServer{
		db:            database,
		streamManager: NewStreamManager(),
	}
}

// RegisterAgent handles agent registration
func (s *ZTNAServer) RegisterAgent(ctx context.Context, info *pb.AgentInfo) (*pb.AgentRegistration, error) {
	log.Printf("=== Agent Registration Request ===")
	log.Printf("  Hostname: %s", info.Hostname)
	log.Printf("  IP: %s", info.IpAddress)
	log.Printf("  OS: %s", info.Os)
	log.Printf("  Version: %s", info.Version)

	// Extract CN from client certificate
	cn, err := auth.ExtractClientCN(ctx)
	if err != nil {
		log.Printf("✗ Authentication failed: %v", err)
		return &pb.AgentRegistration{
			Status:       pb.RegistrationStatus_REJECTED,
			ErrorMessage: "Authentication failed: invalid certificate",
		}, nil
	}

	// Validate agent CN format
	if err := auth.ValidateAgentCN(cn); err != nil {
		log.Printf("✗ Invalid agent CN: %v", err)
		return &pb.AgentRegistration{
			Status:       pb.RegistrationStatus_REJECTED,
			ErrorMessage: fmt.Sprintf("Invalid certificate CN: %v", err),
		}, nil
	}

	// Check if agent already exists
	existingAgent, err := s.db.GetAgentByCN(cn)
	if err == nil && existingAgent != nil {
		// Agent exists, update status to ONLINE
		log.Printf("  Agent already registered: %s", existingAgent.ID)
		if err := s.db.UpdateAgentStatus(existingAgent.ID, "ONLINE"); err != nil {
			log.Printf("✗ Failed to update agent status: %v", err)
		}
		if err := s.db.UpdateAgentHeartbeat(existingAgent.ID); err != nil {
			log.Printf("✗ Failed to update heartbeat: %v", err)
		}

		// Log the event
		s.auditLog("AGENT_RECONNECTED", &existingAgent.ID, "Agent reconnected", nil)

		log.Printf("✓ Agent re-registered: %s", existingAgent.ID)
		return &pb.AgentRegistration{
			AgentId:      existingAgent.ID,
			Status:       pb.RegistrationStatus_REGISTERED,
			PollInterval: 30, // Heartbeat every 30 seconds
		}, nil
	}

	// New agent - create record
	agentID := uuid.New().String()
	agent := &db.Agent{
		ID:            agentID,
		Hostname:      info.Hostname,
		IPAddress:     info.IpAddress,
		OS:            info.Os,
		Version:       info.Version,
		CertificateCN: cn,
		Status:        "ONLINE",
	}

	if err := s.db.CreateAgent(agent); err != nil {
		log.Printf("✗ Failed to create agent: %v", err)
		return &pb.AgentRegistration{
			Status:       pb.RegistrationStatus_REJECTED,
			ErrorMessage: "Internal error: failed to register agent",
		}, nil
	}

	// Update heartbeat
	if err := s.db.UpdateAgentHeartbeat(agentID); err != nil {
		log.Printf("⚠️  Failed to set initial heartbeat: %v", err)
	}

	// Log the event
	details := map[string]string{
		"hostname": info.Hostname,
		"ip":       info.IpAddress,
		"os":       info.Os,
		"version":  info.Version,
		"cn":       cn,
	}

	auditdetails := make(map[string]interface{}, len(details))
	for k, v := range details {
		auditdetails[k] = v
	}

	s.auditLog("AGENT_REGISTERED", &agentID, "New agent registered", auditdetails)

	log.Printf("✓ Agent registered successfully: %s (CN: %s)", agentID, cn)
	return &pb.AgentRegistration{
		AgentId:      agentID,
		Status:       pb.RegistrationStatus_REGISTERED,
		PollInterval: 30, // Heartbeat every 30 seconds
	}, nil
}

// StreamCommands handles bidirectional streaming for commands
func (s *ZTNAServer) StreamCommands(stream pb.ZTNAService_StreamCommandsServer) error {
	ctx := stream.Context()

	// Extract agent CN from certificate
	cn, err := auth.ExtractClientCN(ctx)
	if err != nil {
		log.Printf("✗ Stream authentication failed: %v", err)
		return fmt.Errorf("authentication failed: %v", err)
	}

	// Get agent by CN
	agent, err := s.db.GetAgentByCN(cn)
	if err != nil {
		log.Printf("✗ Agent not found for CN: %s", cn)
		return fmt.Errorf("agent not registered: %s", cn)
	}

	agentID := agent.ID
	log.Printf("=== Stream Established ===")
	log.Printf("  Agent ID: %s", agentID)
	log.Printf("  CN: %s", cn)

	// Register stream
	s.streamManager.RegisterStream(agentID, stream)
	defer func() {
		s.streamManager.UnregisterStream(agentID)
		s.db.UpdateAgentStatus(agentID, "OFFLINE")
		s.auditLog("STREAM_CLOSED", &agentID, "Stream closed", nil)
		log.Printf("✗ Stream closed for agent: %s", agentID)
	}()

	// Update agent status to ONLINE
	s.db.UpdateAgentStatus(agentID, "ONLINE")
	s.auditLog("STREAM_OPENED", &agentID, "Stream opened", nil)

	// Send any pending commands
	if err := s.sendPendingCommands(agentID, stream); err != nil {
		log.Printf("⚠️  Failed to send pending commands: %v", err)
	}

	// Listen for responses from agent
	for {
		response, err := stream.Recv()
		if err == io.EOF {
			log.Printf("Agent %s closed stream", agentID)
			return nil
		}
		if err != nil {
			log.Printf("✗ Stream error for agent %s: %v", agentID, err)
			return err
		}

		// Handle the response
		s.handleCommandResponse(agentID, response)

		// Update heartbeat
		s.db.UpdateAgentHeartbeat(agentID)
	}
}

// ReportStatus handles agent status reports
func (s *ZTNAServer) ReportStatus(ctx context.Context, status *pb.AgentStatus) (*pb.Acknowledgement, error) {
	log.Printf("Status report from agent %s: status=%s, protected_ports=%v",
		status.AgentId, status.Status, status.ProtectedPorts)

	// Update heartbeat
	if err := s.db.UpdateAgentHeartbeat(status.AgentId); err != nil {
		log.Printf("⚠️  Failed to update heartbeat: %v", err)
		return &pb.Acknowledgement{
			Success: false,
			Message: "Failed to update heartbeat",
		}, nil
	}

	return &pb.Acknowledgement{
		Success: true,
		Message: "Status received",
	}, nil
}

// sendPendingCommands sends any commands that were issued while agent was offline
func (s *ZTNAServer) sendPendingCommands(agentID string, stream pb.ZTNAService_StreamCommandsServer) error {
	commands, err := s.db.GetPendingCommands(agentID)
	if err != nil {
		return err
	}

	for _, cmd := range commands {
		// Reconstruct gRPC command
		grpcCmd := &pb.Command{
			CommandId: cmd.ID,
			Type:      pb.CommandType(pb.CommandType_value[cmd.Type]),
			Timestamp: cmd.SentAt.Unix(),
		}

		// Add payload based on type
		if cmd.Payload != nil {
			// Unmarshal payload and populate command
			// (simplified - in production, properly handle all command types)
			log.Printf("Resending pending command %s to agent %s", cmd.ID, agentID)
		}

		if err := stream.Send(grpcCmd); err != nil {
			log.Printf("⚠️  Failed to send pending command %s: %v", cmd.ID, err)
		}
	}

	if len(commands) > 0 {
		log.Printf("✓ Sent %d pending commands to agent %s", len(commands), agentID)
	}

	return nil
}

// handleCommandResponse processes a response from an agent
func (s *ZTNAServer) handleCommandResponse(agentID string, response *pb.CommandResponse) {
	log.Printf("← Response from agent %s: command=%s, status=%s",
		agentID, response.CommandId, response.Status)

	// Convert details map to JSON
	var detailsJSON *string
	if len(response.Details) > 0 {
		data, _ := json.Marshal(response.Details)
		str := string(data)
		detailsJSON = &str
	}

	// Update command status in database
	var errorMsg *string
	if response.ErrorMessage != "" {
		errorMsg = &response.ErrorMessage
	}

	status := "SUCCESS"
	if response.Status == pb.CommandStatus_FAILED {
		status = "FAILED"
	}

	if err := s.db.UpdateCommandStatus(response.CommandId, status, detailsJSON, errorMsg); err != nil {
		log.Printf("⚠️  Failed to update command status: %v", err)
		return
	}

	// Update associated policy status if this was a PROTECT/UNPROTECT command
	cmd, err := s.db.GetCommand(response.CommandId)
	if err == nil && cmd.Payload != nil {
		var payload map[string]interface{}
		if err := json.Unmarshal([]byte(*cmd.Payload), &payload); err == nil {
			policyID, _ := payload["policy_id"].(string)
			resourceID, _ := payload["resource_id"].(string)

			if response.Status == pb.CommandStatus_SUCCESS {
				if cmd.Type == "PROTECT" && policyID != "" {
					if err := s.db.UpdatePolicyStatus(policyID, "ACTIVE", nil); err != nil {
						log.Printf("⚠️  Failed to update policy status: %v", err)
					} else {
						log.Printf("✓ Policy %s marked as ACTIVE", policyID[:8])
					}
				} else if cmd.Type == "UNPROTECT" && policyID != "" {
					if err := s.db.UpdatePolicyStatus(policyID, "REMOVED", nil); err != nil {
						log.Printf("⚠️  Failed to update policy status: %v", err)
					} else {
						log.Printf("✓ Policy %s marked as REMOVED", policyID[:8])
					}
				}

				// Resource lifecycle transitions.
				if resourceID != "" {
					targetStatus := "DISCOVERED"
					if cmd.Type == "PROTECT" {
						targetStatus = "PROTECTED"
					}
					if err := s.db.UpdateDiscoveredResourceStatus(resourceID, targetStatus, nil); err != nil {
						log.Printf("⚠️  Failed to update discovered resource status: resource=%s err=%v", resourceID, err)
					} else {
						log.Printf("✓ Resource %s marked as %s", resourceID[:8], targetStatus)
					}
				}
			} else if response.Status == pb.CommandStatus_FAILED {
				if resourceID != "" {
					errText := response.ErrorMessage
					if errText == "" {
						errText = "command failed"
					}
					if err := s.db.UpdateDiscoveredResourceStatus(resourceID, "ERROR", &errText); err != nil {
						log.Printf("⚠️  Failed to set resource ERROR status: resource=%s err=%v", resourceID, err)
					}
				}
			}
		}
	}

	// Log the event
	action := "Command completed"
	if response.Status == pb.CommandStatus_FAILED {
		action = "Command failed"
	}
	details := map[string]interface{}{
		"command_id": response.CommandId,
		"status":     response.Status.String(),
	}
	if errorMsg != nil {
		details["error"] = *errorMsg
	}
	s.auditLog("COMMAND_COMPLETED", &agentID, action, details)
}

// auditLog writes an entry to the audit log
func (s *ZTNAServer) auditLog(eventType string, agentID *string, action string, details map[string]interface{}) {
	var detailsJSON *string
	if details != nil {
		data, _ := json.Marshal(details)
		str := string(data)
		detailsJSON = &str
	}

	log := &db.AuditLog{
		EventType: eventType,
		AgentID:   agentID,
		Action:    action,
		Details:   detailsJSON,
	}

	if err := s.db.CreateAuditLog(log); err != nil {
		// Don't fail the operation if audit log fails
		log := fmt.Sprintf("⚠️  Failed to write audit log: %v", err)
		_ = log
	}
}

// GetStreamManager returns the stream manager (for external command sending)
func (s *ZTNAServer) GetStreamManager() *StreamManager {
	return s.streamManager
}
