package client

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"log"
	"os"
	"time"

	"github.com/ztna-system/agent/enforcer"
	"github.com/ztna-system/agent/state"
	relaypb "github.com/ztna-system/proto/relay"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

// ConnectorStreamConfig controls connector relay stream setup.
type ConnectorStreamConfig struct {
	Address    string
	ServerName string
	CACert     string
	ClientCert string
	ClientKey  string
	Hostname   string
	Version    string
}

// RunConnectorStreamLoop keeps a persistent agent-initiated stream to connector.
func RunConnectorStreamLoop(
	ctx context.Context,
	cfg *ConnectorStreamConfig,
	agentID string,
	firewall *enforcer.FirewallEnforcer,
	st *state.AgentState,
) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		if err := runConnectorStreamOnce(ctx, cfg, agentID, firewall, st); err != nil {
			log.Printf("connector stream error: %v", err)
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}

func runConnectorStreamOnce(
	ctx context.Context,
	cfg *ConnectorStreamConfig,
	agentID string,
	firewall *enforcer.FirewallEnforcer,
	st *state.AgentState,
) error {
	conn, err := createMTLSConn(cfg)
	if err != nil {
		return err
	}
	defer conn.Close()

	client := relaypb.NewAgentRelayServiceClient(conn)
	stream, err := client.StreamAgent(ctx)
	if err != nil {
		return fmt.Errorf("failed to open connector stream: %v", err)
	}

	// Initial hello (required by connector session registration).
	if err := stream.Send(&relaypb.AgentToConnector{
		Payload: &relaypb.AgentToConnector_Hello{
			Hello: &relaypb.AgentHello{
				AgentId:  agentID,
				Hostname: cfg.Hostname,
				Version:  cfg.Version,
			},
		},
	}); err != nil {
		return fmt.Errorf("failed to send hello: %v", err)
	}

	log.Printf("✓ connector stream opened: %s (agent_id=%s)", cfg.Address, agentID)

	// Heartbeat sender.
	heartbeatDone := make(chan struct{})
	go func() {
		defer close(heartbeatDone)
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = stream.Send(&relaypb.AgentToConnector{
					Payload: &relaypb.AgentToConnector_Heartbeat{
						Heartbeat: &relaypb.AgentHeartbeat{Timestamp: time.Now().Unix()},
					},
				})
			}
		}
	}()

	for {
		msg, err := stream.Recv()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("connector stream recv failed: %v", err)
		}

		var result *relaypb.RelayCommandResult
		switch payload := msg.Payload.(type) {
		case *relaypb.ConnectorToAgent_Protect:
			result = handleRelayProtect(payload.Protect, firewall, st)
		case *relaypb.ConnectorToAgent_Unprotect:
			result = handleRelayUnprotect(payload.Unprotect, firewall, st)
		default:
			result = &relaypb.RelayCommandResult{
				CommandId:    "unknown",
				Status:       relaypb.RelayStatus_RELAY_STATUS_FAILED,
				ErrorMessage: "unknown connector command payload",
				Timestamp:    time.Now().Unix(),
			}
		}

		if err := stream.Send(&relaypb.AgentToConnector{
			Payload: &relaypb.AgentToConnector_CommandResult{
				CommandResult: result,
			},
		}); err != nil {
			return fmt.Errorf("failed to send connector command result: %v", err)
		}
	}
}

func handleRelayProtect(req *relaypb.RelayProtectRequest, firewall *enforcer.FirewallEnforcer, st *state.AgentState) *relaypb.RelayCommandResult {
	if req == nil {
		return &relaypb.RelayCommandResult{
			CommandId:    "",
			Status:       relaypb.RelayStatus_RELAY_STATUS_FAILED,
			ErrorMessage: "missing protect request",
			Timestamp:    time.Now().Unix(),
		}
	}

	protocol := req.Protocol
	if protocol == "" {
		protocol = "TCP"
	}

	if err := firewall.ProtectPort(int(req.Port), protocol); err != nil {
		return &relaypb.RelayCommandResult{
			CommandId:    req.CommandId,
			Status:       relaypb.RelayStatus_RELAY_STATUS_FAILED,
			ErrorMessage: err.Error(),
			Timestamp:    time.Now().Unix(),
		}
	}

	st.AddProtectedPort(int(req.Port), protocol, req.CommandId)

	return &relaypb.RelayCommandResult{
		CommandId: req.CommandId,
		Status:    relaypb.RelayStatus_RELAY_STATUS_SUCCESS,
		Timestamp: time.Now().Unix(),
	}
}

func handleRelayUnprotect(req *relaypb.RelayUnprotectRequest, firewall *enforcer.FirewallEnforcer, st *state.AgentState) *relaypb.RelayCommandResult {
	if req == nil {
		return &relaypb.RelayCommandResult{
			CommandId:    "",
			Status:       relaypb.RelayStatus_RELAY_STATUS_FAILED,
			ErrorMessage: "missing unprotect request",
			Timestamp:    time.Now().Unix(),
		}
	}

	if err := firewall.UnprotectPort(int(req.Port)); err != nil {
		return &relaypb.RelayCommandResult{
			CommandId:    req.CommandId,
			Status:       relaypb.RelayStatus_RELAY_STATUS_FAILED,
			ErrorMessage: err.Error(),
			Timestamp:    time.Now().Unix(),
		}
	}

	st.RemoveProtectedPort(int(req.Port))

	return &relaypb.RelayCommandResult{
		CommandId: req.CommandId,
		Status:    relaypb.RelayStatus_RELAY_STATUS_SUCCESS,
		Timestamp: time.Now().Unix(),
	}
}

func createMTLSConn(cfg *ConnectorStreamConfig) (*grpc.ClientConn, error) {
	clientCert, err := tls.LoadX509KeyPair(cfg.ClientCert, cfg.ClientKey)
	if err != nil {
		return nil, fmt.Errorf("failed to load connector stream client cert: %v", err)
	}

	caPem, err := os.ReadFile(cfg.CACert)
	if err != nil {
		return nil, fmt.Errorf("failed to read connector stream CA cert: %v", err)
	}

	caPool := x509.NewCertPool()
	if !caPool.AppendCertsFromPEM(caPem) {
		return nil, fmt.Errorf("failed to parse connector stream CA cert")
	}

	tlsCfg := &tls.Config{
		Certificates: []tls.Certificate{clientCert},
		RootCAs:      caPool,
		ServerName:   cfg.ServerName,
		MinVersion:   tls.VersionTLS12,
	}

	return grpc.Dial(
		cfg.Address,
		grpc.WithTransportCredentials(credentials.NewTLS(tlsCfg)),
		grpc.WithBlock(),
	)
}
