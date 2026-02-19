package server

import (
	"fmt"
	"log"
	"sync"
	"time"

	pb "github.com/ztna-system/proto"
)

// AgentStream wraps a gRPC stream for an agent
type AgentStream struct {
	AgentID     string
	Stream      pb.ZTNAService_StreamCommandsServer
	Connected   time.Time
	LastCommand time.Time
}

// StreamManager manages all active agent streams
type StreamManager struct {
	streams map[string]*AgentStream // agentID -> stream
	mu      sync.RWMutex
}

// NewStreamManager creates a new stream manager
func NewStreamManager() *StreamManager {
	return &StreamManager{
		streams: make(map[string]*AgentStream),
	}
}

// RegisterStream adds a new agent stream
func (sm *StreamManager) RegisterStream(agentID string, stream pb.ZTNAService_StreamCommandsServer) {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	sm.streams[agentID] = &AgentStream{
		AgentID:     agentID,
		Stream:      stream,
		Connected:   time.Now(),
		LastCommand: time.Now(),
	}

	log.Printf("✓ Stream registered for agent: %s (total active: %d)", agentID, len(sm.streams))
}

// UnregisterStream removes an agent stream
func (sm *StreamManager) UnregisterStream(agentID string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	if _, exists := sm.streams[agentID]; exists {
		delete(sm.streams, agentID)
		log.Printf("✗ Stream unregistered for agent: %s (total active: %d)", agentID, len(sm.streams))
	}
}

// GetStream retrieves a stream for an agent
func (sm *StreamManager) GetStream(agentID string) (*AgentStream, bool) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	stream, exists := sm.streams[agentID]
	return stream, exists
}

// IsConnected checks if an agent has an active stream
func (sm *StreamManager) IsConnected(agentID string) bool {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	_, exists := sm.streams[agentID]
	return exists
}

// SendCommand sends a command to an agent via its stream
func (sm *StreamManager) SendCommand(agentID string, command *pb.Command) error {
	sm.mu.RLock()
	agentStream, exists := sm.streams[agentID]
	sm.mu.RUnlock()

	if !exists {
		return fmt.Errorf("agent not connected: %s", agentID)
	}

	// Send command via stream
	if err := agentStream.Stream.Send(command); err != nil {
		// If send fails, unregister the stream
		sm.UnregisterStream(agentID)
		return fmt.Errorf("failed to send command to agent %s: %v", agentID, err)
	}

	// Update last command time
	sm.mu.Lock()
	if stream, exists := sm.streams[agentID]; exists {
		stream.LastCommand = time.Now()
	}
	sm.mu.Unlock()

	log.Printf("→ Command sent to agent %s: type=%s, id=%s", agentID, command.Type, command.CommandId)
	return nil
}

// BroadcastCommand sends a command to all connected agents
func (sm *StreamManager) BroadcastCommand(command *pb.Command) map[string]error {
	sm.mu.RLock()
	agentIDs := make([]string, 0, len(sm.streams))
	for agentID := range sm.streams {
		agentIDs = append(agentIDs, agentID)
	}
	sm.mu.RUnlock()

	results := make(map[string]error)
	for _, agentID := range agentIDs {
		err := sm.SendCommand(agentID, command)
		if err != nil {
			results[agentID] = err
		}
	}

	log.Printf("Broadcast command to %d agents, %d failures", len(agentIDs), len(results))
	return results
}

// GetConnectedAgents returns a list of all connected agent IDs
func (sm *StreamManager) GetConnectedAgents() []string {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	agents := make([]string, 0, len(sm.streams))
	for agentID := range sm.streams {
		agents = append(agents, agentID)
	}
	return agents
}

// GetConnectedCount returns the number of connected agents
func (sm *StreamManager) GetConnectedCount() int {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	return len(sm.streams)
}

// GetStreamInfo returns information about all streams (for monitoring)
func (sm *StreamManager) GetStreamInfo() map[string]time.Time {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	info := make(map[string]time.Time)
	for agentID, stream := range sm.streams {
		info[agentID] = stream.Connected
	}
	return info
}
