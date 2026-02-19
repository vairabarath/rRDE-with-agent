package server

import (
	"context"
	"time"
)

// UnifiedControlPlane defines the controller-side orchestration contract for
// the new controller -> connector -> agent model.
//
// This interface is introduced for Phase 1 scaffolding so we can migrate
// existing HTTP handlers gradually without breaking legacy paths.
type UnifiedControlPlane interface {
	StartScan(ctx context.Context, req StartScanRequest) (*StartScanResponse, error)
	GetScan(ctx context.Context, scanID string) (*ScanView, error)
	ListScans(ctx context.Context) ([]*ScanView, error)
	ListScanResources(ctx context.Context, scanID string) ([]*DiscoveredResourceView, error)

	ProtectResource(ctx context.Context, req ProtectResourceRequest) (*CommandView, error)
	UnprotectResource(ctx context.Context, req UnprotectResourceRequest) (*CommandView, error)
}

// StartScanRequest captures operator input for network discovery.
type StartScanRequest struct {
	CIDRs      []string
	Ports      []uint32
	MaxHosts   uint32
	TimeoutSec uint32
	RateLimit  uint32
}

type StartScanResponse struct {
	ScanID      string
	CommandID   string
	Status      string
	CreatedAt   time.Time
	ConnectorID string
}

type ScanView struct {
	ScanID      string
	Status      string
	CIDRs       []string
	Ports       []uint32
	CreatedAt   time.Time
	UpdatedAt   time.Time
	ConnectorID string
	Error       string
}

type DiscoveredResourceView struct {
	ResourceID  string
	ScanID      string
	ConnectorID string
	AgentID     string
	IP          string
	Port        uint32
	Protocol    string
	Status      string
	LastSeenAt  time.Time
}

type ProtectResourceRequest struct {
	ResourceID string
	AgentID    string
	Interface  string
}

type UnprotectResourceRequest struct {
	ResourceID string
	AgentID    string
}

type CommandView struct {
	CommandID   string
	PolicyID    string
	ResourceID  string
	AgentID     string
	ConnectorID string
	Type        string
	Status      string
	Error       string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}
