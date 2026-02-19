package server

import (
	"sync"
	"time"

	cpb "github.com/ztna-system/proto/controlplane"
)

// ConnectorSession tracks an active connector control-plane stream.
type ConnectorSession struct {
	ID          string
	Version     string
	ConnectedAt time.Time
	LastSeen    time.Time
	Stream      cpb.ControlPlane_StreamServer
}

type ConnectorView struct {
	ID          string    `json:"id"`
	Version     string    `json:"version"`
	ConnectedAt time.Time `json:"connected_at"`
	LastSeen    time.Time `json:"last_seen"`
}

// ConnectorRegistry maintains active connector sessions.
type ConnectorRegistry struct {
	mu       sync.RWMutex
	sessions map[string]*ConnectorSession
}

func NewConnectorRegistry() *ConnectorRegistry {
	return &ConnectorRegistry{
		sessions: make(map[string]*ConnectorSession),
	}
}

func (r *ConnectorRegistry) Register(id, version string, stream cpb.ControlPlane_StreamServer) {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := time.Now()
	r.sessions[id] = &ConnectorSession{
		ID:          id,
		Version:     version,
		ConnectedAt: now,
		LastSeen:    now,
		Stream:      stream,
	}
}

func (r *ConnectorRegistry) Touch(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if s, ok := r.sessions[id]; ok {
		s.LastSeen = time.Now()
	}
}

func (r *ConnectorRegistry) UpdateVersion(id, version string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if s, ok := r.sessions[id]; ok {
		s.Version = version
		s.LastSeen = time.Now()
	}
}

func (r *ConnectorRegistry) Unregister(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	delete(r.sessions, id)
}

func (r *ConnectorRegistry) PickAvailable() (*ConnectorSession, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var selected *ConnectorSession
	for _, s := range r.sessions {
		if selected == nil || s.ConnectedAt.Before(selected.ConnectedAt) {
			selected = s
		}
	}

	if selected == nil {
		return nil, false
	}
	return selected, true
}

func (r *ConnectorRegistry) Count() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.sessions)
}

func (r *ConnectorRegistry) List() []ConnectorView {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]ConnectorView, 0, len(r.sessions))
	for _, s := range r.sessions {
		out = append(out, ConnectorView{
			ID:          s.ID,
			Version:     s.Version,
			ConnectedAt: s.ConnectedAt,
			LastSeen:    s.LastSeen,
		})
	}
	return out
}

func (r *ConnectorRegistry) GetVersion(id string) string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if s, ok := r.sessions[id]; ok && s.Version != "" {
		return s.Version
	}
	return "unknown"
}

func (r *ConnectorRegistry) Get(id string) (*ConnectorSession, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	s, ok := r.sessions[id]
	return s, ok
}
