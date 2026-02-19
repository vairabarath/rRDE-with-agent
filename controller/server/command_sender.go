package server

import (
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/ztna-system/controller/db"
	pb "github.com/ztna-system/proto"
	cpb "github.com/ztna-system/proto/controlplane"
)

// CommandSender handles sending commands to agents
type CommandSender struct {
	db                *db.Database
	streamManager     *StreamManager
	connectorRegistry *ConnectorRegistry
}

// NewCommandSender creates a new command sender
func NewCommandSender(database *db.Database, streamMgr *StreamManager, connectorRegistry *ConnectorRegistry) *CommandSender {
	return &CommandSender{
		db:                database,
		streamManager:     streamMgr,
		connectorRegistry: connectorRegistry,
	}
}

// SendProtectCommand sends a PROTECT command to an agent
func (cs *CommandSender) SendProtectCommand(agentID string, port int32, protocol string) error {
	_, err := cs.sendProtectCommand(agentID, port, protocol, nil)
	return err
}

// SendProtectCommandForResource sends a PROTECT command and links it to resource_id.
func (cs *CommandSender) SendProtectCommandForResource(agentID string, port int32, protocol, resourceID string) (string, error) {
	return cs.sendProtectCommand(agentID, port, protocol, &resourceID)
}

func (cs *CommandSender) sendProtectCommand(agentID string, port int32, protocol string, resourceID *string) (string, error) {
	// Check if agent is connected
	if !cs.streamManager.IsConnected(agentID) {
		return "", fmt.Errorf("agent not connected: %s", agentID)
	}

	// Check if port is already protected
	existingPolicy, err := cs.db.GetActivePolicyByPort(agentID, int(port))
	if err != nil {
		return "", fmt.Errorf("failed to check existing policy: %v", err)
	}
	if existingPolicy != nil {
		return "", fmt.Errorf("port %d is already protected (policy: %s)", port, existingPolicy.ID)
	}

	// Create command
	commandID := uuid.New().String()
	policyID := uuid.New().String()

	// Create policy record
	policy := &db.Policy{
		ID:       policyID,
		AgentID:  agentID,
		Action:   "PROTECT",
		Port:     int(port),
		Protocol: protocol,
		Status:   "PENDING",
	}
	if err := cs.db.CreatePolicy(policy); err != nil {
		return "", fmt.Errorf("failed to create policy: %v", err)
	}

	// Create command record
	payload := map[string]interface{}{
		"port":      port,
		"protocol":  protocol,
		"policy_id": policyID,
	}
	if resourceID != nil && *resourceID != "" {
		payload["resource_id"] = *resourceID
	}

	payloadData, _ := json.Marshal(payload)
	payloadStr := string(payloadData)
	command := &db.Command{
		ID:      commandID,
		AgentID: agentID,
		Type:    "PROTECT",
		Payload: &payloadStr,
		Status:  "SENT",
	}
	if err := cs.db.CreateCommand(command); err != nil {
		return "", fmt.Errorf("failed to create command: %v", err)
	}

	// Create gRPC command
	grpcCmd := &pb.Command{
		CommandId: commandID,
		Type:      pb.CommandType_PROTECT,
		Timestamp: time.Now().Unix(),
		Protect: &pb.ProtectRequest{
			Port:      port,
			Protocol:  pb.Protocol(pb.Protocol_value[protocol]),
			Interface: "all",
		},
	}

	// Send via stream
	if err := cs.streamManager.SendCommand(agentID, grpcCmd); err != nil {
		// Mark command as failed
		errMsg := fmt.Sprintf("Failed to send: %v", err)
		cs.db.UpdateCommandStatus(commandID, "FAILED", nil, &errMsg)
		return "", fmt.Errorf("failed to send command: %v", err)
	}

	// Log audit
	cs.auditLog("COMMAND_SENT", &agentID, "PROTECT command sent", map[string]interface{}{
		"command_id": commandID,
		"policy_id":  policyID,
		"port":       port,
		"protocol":   protocol,
	})

	log.Printf("✓ PROTECT command sent: agent=%s, port=%d, command=%s", agentID, port, commandID)
	return commandID, nil
}

// SendUnprotectCommand sends an UNPROTECT command to an agent
func (cs *CommandSender) SendUnprotectCommand(agentID string, port int32) error {
	_, err := cs.sendUnprotectCommand(agentID, port, nil)
	return err
}

// SendUnprotectCommandForResource sends an UNPROTECT command linked to resource_id.
func (cs *CommandSender) SendUnprotectCommandForResource(agentID string, port int32, resourceID string) (string, error) {
	return cs.sendUnprotectCommand(agentID, port, &resourceID)
}

func (cs *CommandSender) sendUnprotectCommand(agentID string, port int32, resourceID *string) (string, error) {
	// Check if agent is connected
	if !cs.streamManager.IsConnected(agentID) {
		return "", fmt.Errorf("agent not connected: %s", agentID)
	}

	// Check if port is protected
	existingPolicy, err := cs.db.GetActivePolicyByPort(agentID, int(port))
	if err != nil {
		return "", fmt.Errorf("failed to check existing policy: %v", err)
	}
	if existingPolicy == nil {
		return "", fmt.Errorf("port %d is not protected", port)
	}

	// Create command
	commandID := uuid.New().String()

	// Create command record
	payload := map[string]interface{}{
		"port":      port,
		"policy_id": existingPolicy.ID,
	}
	if resourceID != nil && *resourceID != "" {
		payload["resource_id"] = *resourceID
	}

	payloadData, _ := json.Marshal(payload)
	payloadStr := string(payloadData)
	command := &db.Command{
		ID:      commandID,
		AgentID: agentID,
		Type:    "UNPROTECT",
		Payload: &payloadStr,
		Status:  "SENT",
	}
	if err := cs.db.CreateCommand(command); err != nil {
		return "", fmt.Errorf("failed to create command: %v", err)
	}

	// Update policy status to PENDING removal
	if err := cs.db.UpdatePolicyStatus(existingPolicy.ID, "PENDING", nil); err != nil {
		log.Printf("⚠️  Failed to update policy status: %v", err)
	}

	// Create gRPC command
	grpcCmd := &pb.Command{
		CommandId: commandID,
		Type:      pb.CommandType_UNPROTECT,
		Timestamp: time.Now().Unix(),
		Unprotect: &pb.UnprotectRequest{
			Port: port,
		},
	}

	// Send via stream
	if err := cs.streamManager.SendCommand(agentID, grpcCmd); err != nil {
		// Mark command as failed
		errMsg := fmt.Sprintf("Failed to send: %v", err)
		cs.db.UpdateCommandStatus(commandID, "FAILED", nil, &errMsg)
		return "", fmt.Errorf("failed to send command: %v", err)
	}

	// Log audit
	cs.auditLog("COMMAND_SENT", &agentID, "UNPROTECT command sent", map[string]interface{}{
		"command_id": commandID,
		"policy_id":  existingPolicy.ID,
		"port":       port,
	})

	log.Printf("✓ UNPROTECT command sent: agent=%s, port=%d, command=%s", agentID, port, commandID)
	return commandID, nil
}

// SendProtectViaConnector sends PROTECT via connector control-plane stream.
func (cs *CommandSender) SendProtectViaConnector(connectorID, agentID string, port int32, protocol, resourceID string) (string, error) {
	if cs.connectorRegistry == nil {
		return "", fmt.Errorf("connector registry not configured")
	}

	connector, ok := cs.connectorRegistry.Get(connectorID)
	if !ok {
		return "", fmt.Errorf("connector not connected: %s", connectorID)
	}

	// Keep policy/command records consistent with direct path.
	existingPolicy, err := cs.db.GetActivePolicyByPort(agentID, int(port))
	if err != nil {
		return "", fmt.Errorf("failed to check existing policy: %v", err)
	}
	if existingPolicy != nil {
		return "", fmt.Errorf("port %d is already protected (policy: %s)", port, existingPolicy.ID)
	}

	commandID := uuid.New().String()
	policyID := uuid.New().String()

	policy := &db.Policy{
		ID:       policyID,
		AgentID:  agentID,
		Action:   "PROTECT",
		Port:     int(port),
		Protocol: protocol,
		Status:   "PENDING",
	}
	if err := cs.db.CreatePolicy(policy); err != nil {
		return "", fmt.Errorf("failed to create policy: %v", err)
	}

	payloadData, _ := json.Marshal(map[string]interface{}{
		"port":         port,
		"protocol":     protocol,
		"policy_id":    policyID,
		"resource_id":  resourceID,
		"delivery":     "CONNECTOR",
		"connector_id": connectorID,
	})
	payloadStr := string(payloadData)
	command := &db.Command{
		ID:      commandID,
		AgentID: agentID,
		Type:    "PROTECT",
		Payload: &payloadStr,
		Status:  "SENT",
	}
	if err := cs.db.CreateCommand(command); err != nil {
		return "", fmt.Errorf("failed to create command: %v", err)
	}

	msg := &cpb.ControllerToConnector{
		Payload: &cpb.ControllerToConnector_Protect{
			Protect: &cpb.ProtectCommand{
				CommandId:     commandID,
				AgentId:       agentID,
				ResourceId:    resourceID,
				Port:          uint32(port),
				Protocol:      protocol,
				InterfaceName: "all",
			},
		},
	}

	if err := connector.Stream.Send(msg); err != nil {
		errMsg := fmt.Sprintf("failed to send connector protect command: %v", err)
		_ = cs.db.UpdateCommandStatus(commandID, "FAILED", nil, &errMsg)
		return "", fmt.Errorf(errMsg)
	}

	log.Printf("✓ PROTECT relay command sent: connector=%s agent=%s port=%d command=%s", connectorID, agentID, port, commandID)
	return commandID, nil
}

// SendUnprotectViaConnector sends UNPROTECT via connector control-plane stream.
func (cs *CommandSender) SendUnprotectViaConnector(connectorID, agentID string, port int32, resourceID string) (string, error) {
	if cs.connectorRegistry == nil {
		return "", fmt.Errorf("connector registry not configured")
	}

	connector, ok := cs.connectorRegistry.Get(connectorID)
	if !ok {
		return "", fmt.Errorf("connector not connected: %s", connectorID)
	}

	existingPolicy, err := cs.db.GetActivePolicyByPort(agentID, int(port))
	if err != nil {
		return "", fmt.Errorf("failed to check existing policy: %v", err)
	}
	if existingPolicy == nil {
		return "", fmt.Errorf("port %d is not protected", port)
	}

	commandID := uuid.New().String()
	payloadData, _ := json.Marshal(map[string]interface{}{
		"port":         port,
		"policy_id":    existingPolicy.ID,
		"resource_id":  resourceID,
		"delivery":     "CONNECTOR",
		"connector_id": connectorID,
	})
	payloadStr := string(payloadData)
	command := &db.Command{
		ID:      commandID,
		AgentID: agentID,
		Type:    "UNPROTECT",
		Payload: &payloadStr,
		Status:  "SENT",
	}
	if err := cs.db.CreateCommand(command); err != nil {
		return "", fmt.Errorf("failed to create command: %v", err)
	}

	if err := cs.db.UpdatePolicyStatus(existingPolicy.ID, "PENDING", nil); err != nil {
		log.Printf("⚠️  Failed to update policy status: %v", err)
	}

	msg := &cpb.ControllerToConnector{
		Payload: &cpb.ControllerToConnector_Unprotect{
			Unprotect: &cpb.UnprotectCommand{
				CommandId:  commandID,
				AgentId:    agentID,
				ResourceId: resourceID,
				Port:       uint32(port),
			},
		},
	}

	if err := connector.Stream.Send(msg); err != nil {
		errMsg := fmt.Sprintf("failed to send connector unprotect command: %v", err)
		_ = cs.db.UpdateCommandStatus(commandID, "FAILED", nil, &errMsg)
		return "", fmt.Errorf(errMsg)
	}

	log.Printf("✓ UNPROTECT relay command sent: connector=%s agent=%s port=%d command=%s", connectorID, agentID, port, commandID)
	return commandID, nil
}

// SendPingCommand sends a PING command to an agent
func (cs *CommandSender) SendPingCommand(agentID string) error {
	// Check if agent is connected
	if !cs.streamManager.IsConnected(agentID) {
		return fmt.Errorf("agent not connected: %s", agentID)
	}

	// Create command
	commandID := uuid.New().String()

	// Create command record
	command := &db.Command{
		ID:      commandID,
		AgentID: agentID,
		Type:    "PING",
		Status:  "SENT",
	}
	if err := cs.db.CreateCommand(command); err != nil {
		return fmt.Errorf("failed to create command: %v", err)
	}

	// Create gRPC command
	grpcCmd := &pb.Command{
		CommandId: commandID,
		Type:      pb.CommandType_PING,
		Timestamp: time.Now().Unix(),
	}

	// Send via stream
	if err := cs.streamManager.SendCommand(agentID, grpcCmd); err != nil {
		errMsg := fmt.Sprintf("Failed to send: %v", err)
		cs.db.UpdateCommandStatus(commandID, "FAILED", nil, &errMsg)
		return fmt.Errorf("failed to send command: %v", err)
	}

	log.Printf("✓ PING command sent: agent=%s, command=%s", agentID, commandID)
	return nil
}

// auditLog writes an entry to the audit log
func (cs *CommandSender) auditLog(eventType string, agentID *string, action string, details map[string]interface{}) {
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

	cs.db.CreateAuditLog(log)
}
