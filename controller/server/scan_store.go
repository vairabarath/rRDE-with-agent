package server

import (
	"sync"
	"time"
)

type ScanStatus string

const (
	ScanPending   ScanStatus = "pending"
	ScanRunning   ScanStatus = "running"
	ScanCompleted ScanStatus = "completed"
	ScanFailed    ScanStatus = "failed"
)

type ScanRequest struct {
	ID          string
	CommandID   string
	CIDRs       []string
	Ports       []uint32
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Status      string
	ConnectorID string
	Error       string
}

type ScanResult struct {
	ScanID   string
	IP       string
	Port     uint32
	Protocol string
	SeenAt   time.Time
}

type ScanStore struct {
	mu      sync.RWMutex
	scans   map[string]*ScanRequest
	results map[string][]ScanResult
}

func NewScanStore() *ScanStore {
	return &ScanStore{
		scans:   make(map[string]*ScanRequest),
		results: make(map[string][]ScanResult),
	}
}

func (s *ScanStore) Create(scan *ScanRequest) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scans[scan.ID] = scan
}

func (s *ScanStore) UpdateStatus(scanID string, status ScanStatus, errMsg string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if scan, ok := s.scans[scanID]; ok {
		scan.Status = string(status)
		scan.Error = errMsg
		scan.UpdatedAt = time.Now()
	}
}

func (s *ScanStore) MarkSent(scanID, connectorID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if scan, ok := s.scans[scanID]; ok {
		scan.Status = string(ScanRunning)
		scan.ConnectorID = connectorID
		scan.UpdatedAt = time.Now()
	}
}

func (s *ScanStore) SetResults(scanID string, rows []ScanResult) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.results[scanID] = rows
}

func (s *ScanStore) Get(scanID string) (*ScanRequest, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	scan, ok := s.scans[scanID]
	return scan, ok
}

func (s *ScanStore) List() []*ScanRequest {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]*ScanRequest, 0, len(s.scans))
	for _, scan := range s.scans {
		out = append(out, scan)
	}
	return out
}

func (s *ScanStore) Results(scanID string) []ScanResult {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, ok := s.results[scanID]
	if !ok {
		return []ScanResult{}
	}
	return rows
}
