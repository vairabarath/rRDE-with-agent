package auth

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"log"
	"os"
	"strings"

	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"golang.org/x/net/context"
)

// MTLSConfig holds the mTLS configuration
type MTLSConfig struct {
	CACertPath     string
	ServerCertPath string
	ServerKeyPath  string
}

// LoadServerCredentials creates TLS credentials for the gRPC server with mTLS
func LoadServerCredentials(config *MTLSConfig) (credentials.TransportCredentials, error) {
	// Load server certificate and key
	serverCert, err := tls.LoadX509KeyPair(config.ServerCertPath, config.ServerKeyPath)
	if err != nil {
		return nil, fmt.Errorf("failed to load server certificate: %v", err)
	}

	// Load CA certificate
	caCert, err := os.ReadFile(config.CACertPath)
	if err != nil {
		return nil, fmt.Errorf("failed to load CA certificate: %v", err)
	}

	// Create certificate pool with our CA
	certPool := x509.NewCertPool()
	if !certPool.AppendCertsFromPEM(caCert) {
		return nil, fmt.Errorf("failed to add CA certificate to pool")
	}

	// Create TLS config
	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{serverCert},
		ClientAuth:   tls.RequireAndVerifyClientCert, // Require client cert (mTLS)
		ClientCAs:    certPool,                       // Verify client cert against our CA
		MinVersion:   tls.VersionTLS12,               // Minimum TLS 1.2
	}

	log.Println("✓ mTLS credentials loaded successfully")
	log.Printf("  - Server cert: %s", config.ServerCertPath)
	log.Printf("  - CA cert: %s", config.CACertPath)
	log.Println("  - Client auth: REQUIRED")

	return credentials.NewTLS(tlsConfig), nil
}

// ExtractClientCN extracts the Common Name from the client's certificate
func ExtractClientCN(ctx context.Context) (string, error) {
	peer, ok := peer.FromContext(ctx)
	if !ok {
		return "", fmt.Errorf("no peer information in context")
	}

	tlsInfo, ok := peer.AuthInfo.(credentials.TLSInfo)
	if !ok {
		return "", fmt.Errorf("no TLS info in peer")
	}

	if len(tlsInfo.State.VerifiedChains) == 0 || len(tlsInfo.State.VerifiedChains[0]) == 0 {
		return "", fmt.Errorf("no verified certificate chains")
	}

	// Get the client certificate (first cert in the first chain)
	clientCert := tlsInfo.State.VerifiedChains[0][0]
	cn := clientCert.Subject.CommonName

	if cn == "" {
		return "", fmt.Errorf("client certificate has no CN")
	}

	log.Printf("Client authenticated: CN=%s", cn)
	return cn, nil
}

// ValidateAgentCN checks if the CN follows the expected pattern for agents
// Expected format: agent-<name>
func ValidateAgentCN(cn string) error {
	if !strings.HasPrefix(cn, "agent-") {
		return fmt.Errorf("invalid agent CN: must start with 'agent-', got: %s", cn)
	}
	if len(cn) < 7 { // "agent-" + at least 1 char
		return fmt.Errorf("invalid agent CN: too short, got: %s", cn)
	}
	return nil
}

// GetAgentName extracts the agent name from CN (removes "agent-" prefix)
func GetAgentName(cn string) string {
	return strings.TrimPrefix(cn, "agent-")
}
