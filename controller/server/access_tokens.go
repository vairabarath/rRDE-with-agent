package server

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

type AccessTokenManager struct {
	mu     sync.Mutex
	tokens map[string]AccessGrant
	ttl    time.Duration
}

type AccessGrant struct {
	ResourceID  string
	ConnectorID string
	ExpiresAt   time.Time
}

func NewAccessTokenManager(ttl time.Duration) *AccessTokenManager {
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	return &AccessTokenManager{
		tokens: make(map[string]AccessGrant),
		ttl:    ttl,
	}
}

func (m *AccessTokenManager) Mint(resourceID, connectorID string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked()
	tok := uuid.NewString()
	m.tokens[tok] = AccessGrant{
		ResourceID:  resourceID,
		ConnectorID: connectorID,
		ExpiresAt:   time.Now().Add(m.ttl),
	}
	return tok
}

func (m *AccessTokenManager) Validate(token, resourceID, connectorID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	grant, ok := m.tokens[token]
	if !ok {
		return false
	}
	if time.Now().After(grant.ExpiresAt) {
		delete(m.tokens, token)
		return false
	}
	if grant.ResourceID != resourceID || grant.ConnectorID != connectorID {
		return false
	}
	return true
}

func (m *AccessTokenManager) cleanupLocked() {
	now := time.Now()
	for k, v := range m.tokens {
		if now.After(v.ExpiresAt) {
			delete(m.tokens, k)
		}
	}
}
