package server

import (
	"encoding/json"
	"fmt"
	"io"
	"log"

	"github.com/ztna-system/controller/db"
	cpb "github.com/ztna-system/proto/controlplane"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
)

// ConnectorControlServer handles connector-control-plane streams.
type ConnectorControlServer struct {
	cpb.UnimplementedControlPlaneServer
	registry *ConnectorRegistry
	db       *db.Database
}

func NewConnectorControlServer(registry *ConnectorRegistry, database *db.Database) *ConnectorControlServer {
	return &ConnectorControlServer{
		registry: registry,
		db:       database,
	}
}

func (s *ConnectorControlServer) Stream(stream cpb.ControlPlane_StreamServer) error {
	connectorID, err := extractConnectorID(stream)
	if err != nil {
		return err
	}

	s.registry.Register(connectorID, "unknown", stream)
	_ = s.db.UpsertConnectorHeartbeat(connectorID, "unknown", "ONLINE")
	defer func() {
		s.registry.Unregister(connectorID)
		_ = s.db.SetConnectorStatus(connectorID, "OFFLINE")
	}()

	log.Printf("connector connected: %s (active=%d)", connectorID, s.registry.Count())

	for {
		in, err := stream.Recv()
		if err == io.EOF {
			log.Printf("connector stream closed: %s", connectorID)
			return nil
		}
		if err != nil {
			log.Printf("connector recv error: %s err=%v", connectorID, err)
			return nil
		}

		switch msg := in.Payload.(type) {
		case *cpb.ConnectorToController_Hello:
			if msg.Hello != nil {
				s.registry.UpdateVersion(connectorID, msg.Hello.Version)
				_ = s.db.UpsertConnectorHeartbeat(connectorID, msg.Hello.Version, "ONLINE")
				log.Printf("connector hello: id=%s version=%s", connectorID, msg.Hello.Version)
			}
		case *cpb.ConnectorToController_Heartbeat:
			s.registry.Touch(connectorID)
			_ = s.db.UpsertConnectorHeartbeat(connectorID, s.registry.GetVersion(connectorID), "ONLINE")
		case *cpb.ConnectorToController_Report:
			s.handleScanReport(connectorID, msg.Report)
		case *cpb.ConnectorToController_CommandResult:
			s.handleRelayCommandResult(connectorID, msg.CommandResult)
		}
	}
}

func (s *ConnectorControlServer) handleScanReport(connectorID string, report *cpb.ScanReport) {
	if report == nil {
		return
	}

	rows := make([]db.ScanResult, 0, len(report.Resources))
	for _, r := range report.Resources {
		rows = append(rows, db.ScanResult{
			ScanID:   report.CommandId,
			IP:       r.Ip,
			Port:     r.Port,
			Protocol: r.Protocol,
		})
	}

	if err := s.db.ReplaceScanResults(report.CommandId, connectorID, rows); err != nil {
		log.Printf("failed to persist scan results: scan_id=%s err=%v", report.CommandId, err)
		return
	}

	if err := s.db.UpdateScanStatus(report.CommandId, "completed", nil); err != nil {
		log.Printf("failed to update scan status: scan_id=%s err=%v", report.CommandId, err)
		return
	}

	log.Printf("scan completed: scan_id=%s connector=%s resources=%d", report.CommandId, connectorID, len(rows))
}

func (s *ConnectorControlServer) handleRelayCommandResult(connectorID string, result *cpb.CommandResult) {
	if result == nil {
		return
	}

	status := "SUCCESS"
	var errorMsg *string
	if result.Status == cpb.RelayCommandStatus_RELAY_COMMAND_STATUS_FAILED {
		status = "FAILED"
		if result.ErrorMessage != "" {
			errorMsg = &result.ErrorMessage
		}
	}

	if err := s.db.UpdateCommandStatus(result.CommandId, status, nil, errorMsg); err != nil {
		log.Printf("failed to update relay command status: connector=%s command=%s err=%v", connectorID, result.CommandId, err)
		return
	}

	cmd, err := s.db.GetCommand(result.CommandId)
	if err != nil || cmd.Payload == nil {
		return
	}

	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(*cmd.Payload), &payload); err != nil {
		return
	}

	policyID, _ := payload["policy_id"].(string)
	resourceID, _ := payload["resource_id"].(string)

	if status == "SUCCESS" {
		if cmd.Type == "PROTECT" && policyID != "" {
			if err := s.db.UpdatePolicyStatus(policyID, "ACTIVE", nil); err != nil {
				log.Printf("failed policy ACTIVE transition: policy=%s err=%v", policyID, err)
			}
		}
		if cmd.Type == "UNPROTECT" && policyID != "" {
			if err := s.db.UpdatePolicyStatus(policyID, "REMOVED", nil); err != nil {
				log.Printf("failed policy REMOVED transition: policy=%s err=%v", policyID, err)
			}
		}
		if resourceID != "" {
			target := "DISCOVERED"
			if cmd.Type == "PROTECT" {
				target = "PROTECTED"
			}
			if err := s.db.UpdateDiscoveredResourceStatus(resourceID, target, nil); err != nil {
				log.Printf("failed resource transition: resource=%s err=%v", resourceID, err)
			}
		}
		return
	}

	if resourceID != "" {
		msg := "relay command failed"
		if errorMsg != nil && *errorMsg != "" {
			msg = *errorMsg
		}
		if err := s.db.UpdateDiscoveredResourceStatus(resourceID, "ERROR", &msg); err != nil {
			log.Printf("failed resource ERROR transition: resource=%s err=%v", resourceID, err)
		}
	}
}

func extractConnectorID(stream cpb.ControlPlane_StreamServer) (string, error) {
	p, ok := peer.FromContext(stream.Context())
	if !ok {
		return "", fmt.Errorf("missing peer info")
	}

	tlsInfo, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok {
		return "", fmt.Errorf("unexpected auth info type")
	}

	if len(tlsInfo.State.PeerCertificates) == 0 {
		return "", fmt.Errorf("no client certificate presented")
	}

	cn := tlsInfo.State.PeerCertificates[0].Subject.CommonName
	if cn == "" {
		return "", fmt.Errorf("connector certificate CN is empty")
	}
	return cn, nil
}
