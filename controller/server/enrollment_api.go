package server

import (
	"crypto"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"strings"
	"time"
)

type EnrollmentSigner struct {
	caCert    *x509.Certificate
	caKey     crypto.Signer
	caCertPEM []byte
	token     string
}

type enrollmentRequest struct {
	Component     string `json:"component"`
	ComponentType string `json:"component_type"`
	ID            string `json:"id"`
	CSRPEM        string `json:"csr_pem"`
	Token         string `json:"token"`
}

type enrollmentResponse struct {
	Success    bool   `json:"success"`
	CN         string `json:"cn,omitempty"`
	CertPEM    string `json:"cert_pem,omitempty"`
	CACertPEM  string `json:"ca_cert_pem,omitempty"`
	ValidUntil string `json:"valid_until,omitempty"`
	Error      string `json:"error,omitempty"`
}

func NewEnrollmentSigner(caCertPath, caKeyPath, token string) (*EnrollmentSigner, error) {
	caCertPEM, err := os.ReadFile(caCertPath)
	if err != nil {
		return nil, fmt.Errorf("read ca cert: %w", err)
	}
	certBlock, _ := pem.Decode(caCertPEM)
	if certBlock == nil {
		return nil, fmt.Errorf("parse ca cert pem: empty")
	}
	caCert, err := x509.ParseCertificate(certBlock.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse ca cert: %w", err)
	}

	keyPEM, err := os.ReadFile(caKeyPath)
	if err != nil {
		return nil, fmt.Errorf("read ca key: %w", err)
	}
	keyBlock, _ := pem.Decode(keyPEM)
	if keyBlock == nil {
		return nil, fmt.Errorf("parse ca key pem: empty")
	}

	var signer crypto.Signer
	if k, err := x509.ParsePKCS1PrivateKey(keyBlock.Bytes); err == nil {
		signer = k
	} else if kAny, err := x509.ParsePKCS8PrivateKey(keyBlock.Bytes); err == nil {
		if k, ok := kAny.(crypto.Signer); ok {
			signer = k
		}
	}
	if signer == nil {
		return nil, fmt.Errorf("unsupported ca key format: expected RSA/ECDSA PKCS#1 or PKCS#8")
	}

	return &EnrollmentSigner{
		caCert:    caCert,
		caKey:     signer,
		caCertPEM: caCertPEM,
		token:     token,
	}, nil
}

func (s *HTTPServer) handleEnrollment(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.enrollmentSigner == nil {
		writeJSON(w, http.StatusServiceUnavailable, enrollmentResponse{
			Success: false,
			Error:   "enrollment signer not configured",
		})
		return
	}

	var req enrollmentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, enrollmentResponse{
			Success: false,
			Error:   fmt.Sprintf("invalid request body: %v", err),
		})
		return
	}

	component := strings.TrimSpace(req.Component)
	if component == "" {
		component = strings.TrimSpace(req.ComponentType)
	}
	component = strings.ToLower(component)

	id := strings.TrimSpace(req.ID)
	if id == "" || req.CSRPEM == "" || component == "" {
		writeJSON(w, http.StatusBadRequest, enrollmentResponse{
			Success: false,
			Error:   "component, id and csr_pem are required",
		})
		return
	}

	if s.enrollmentSigner.token != "" && req.Token != s.enrollmentSigner.token {
		writeJSON(w, http.StatusUnauthorized, enrollmentResponse{
			Success: false,
			Error:   "invalid enrollment token",
		})
		return
	}

	certPEM, cn, validUntil, err := s.enrollmentSigner.SignCSR(component, id, req.CSRPEM)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, enrollmentResponse{
			Success: false,
			Error:   err.Error(),
		})
		return
	}

	writeJSON(w, http.StatusOK, enrollmentResponse{
		Success:    true,
		CN:         cn,
		CertPEM:    certPEM,
		CACertPEM:  string(s.enrollmentSigner.caCertPEM),
		ValidUntil: validUntil.Format(time.RFC3339),
	})
}

func (s *EnrollmentSigner) SignCSR(component, id, csrPEM string) (string, string, time.Time, error) {
	expectedCN, usages, err := expectedIdentity(component, id)
	if err != nil {
		return "", "", time.Time{}, err
	}

	block, _ := pem.Decode([]byte(csrPEM))
	if block == nil {
		return "", "", time.Time{}, fmt.Errorf("invalid csr pem")
	}
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return "", "", time.Time{}, fmt.Errorf("parse csr: %w", err)
	}
	if err := csr.CheckSignature(); err != nil {
		return "", "", time.Time{}, fmt.Errorf("csr signature invalid: %w", err)
	}
	if csr.Subject.CommonName != expectedCN {
		return "", "", time.Time{}, fmt.Errorf("csr cn mismatch: expected %q got %q", expectedCN, csr.Subject.CommonName)
	}

	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return "", "", time.Time{}, fmt.Errorf("serial generation failed: %w", err)
	}

	notBefore := time.Now().Add(-5 * time.Minute)
	notAfter := time.Now().Add(365 * 24 * time.Hour)
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName: expectedCN,
		},
		NotBefore:             notBefore,
		NotAfter:              notAfter,
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           usages,
		BasicConstraintsValid: true,
		DNSNames:              []string{expectedCN},
	}

	der, err := x509.CreateCertificate(rand.Reader, template, s.caCert, csr.PublicKey, s.caKey)
	if err != nil {
		return "", "", time.Time{}, fmt.Errorf("sign certificate: %w", err)
	}

	certPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "CERTIFICATE",
		Bytes: der,
	})
	return string(certPEM), expectedCN, notAfter, nil
}

func expectedIdentity(component, id string) (string, []x509.ExtKeyUsage, error) {
	switch component {
	case "connector":
		return id, []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth}, nil
	case "agent":
		if !strings.HasPrefix(id, "agent-") {
			return "", nil, fmt.Errorf("agent id must start with \"agent-\"")
		}
		return id, []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}, nil
	default:
		return "", nil, fmt.Errorf("unsupported component %q", component)
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
