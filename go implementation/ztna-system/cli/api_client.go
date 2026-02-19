package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
)

// APIClient handles HTTP requests to the controller
type APIClient struct {
	BaseURL string
	Client  *http.Client
}

// NewAPIClient creates a new API client
func NewAPIClient(baseURL string) *APIClient {
	return &APIClient{
		BaseURL: baseURL,
		Client:  &http.Client{},
	}
}

// GetDefaultAPIURL returns the default controller API URL
func GetDefaultAPIURL() string {
	if url := os.Getenv("ZTNA_CONTROLLER_URL"); url != "" {
		return url
	}
	return "http://localhost:8080"
}

// ListAgents returns all registered agents
func (c *APIClient) ListAgents() (map[string]interface{}, error) {
	resp, err := c.Client.Get(c.BaseURL + "/api/agents")
	if err != nil {
		return nil, fmt.Errorf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("server error (%d): %s", resp.StatusCode, string(body))
	}

	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to parse response: %v", err)
	}

	return result, nil
}

// GetAgent returns details about a specific agent
func (c *APIClient) GetAgent(agentID string) (map[string]interface{}, error) {
	resp, err := c.Client.Get(c.BaseURL + "/api/agents/" + agentID)
	if err != nil {
		return nil, fmt.Errorf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("server error (%d): %s", resp.StatusCode, string(body))
	}

	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to parse response: %v", err)
	}

	return result, nil
}

// ProtectPort sends a PROTECT command
func (c *APIClient) ProtectPort(agentID string, port int, protocol string) error {
	payload := map[string]interface{}{
		"agent_id": agentID,
		"port":     port,
		"protocol": protocol,
	}

	jsonData, _ := json.Marshal(payload)
	resp, err := c.Client.Post(
		c.BaseURL+"/api/protect",
		"application/json",
		bytes.NewBuffer(jsonData),
	)
	if err != nil {
		return fmt.Errorf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("server error (%d): %s", resp.StatusCode, string(body))
	}

	return nil
}

// UnprotectPort sends an UNPROTECT command
func (c *APIClient) UnprotectPort(agentID string, port int) error {
	payload := map[string]interface{}{
		"agent_id": agentID,
		"port":     port,
	}

	jsonData, _ := json.Marshal(payload)
	resp, err := c.Client.Post(
		c.BaseURL+"/api/unprotect",
		"application/json",
		bytes.NewBuffer(jsonData),
	)
	if err != nil {
		return fmt.Errorf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("server error (%d): %s", resp.StatusCode, string(body))
	}

	return nil
}

// PingAgent sends a PING command
func (c *APIClient) PingAgent(agentID string) error {
	payload := map[string]interface{}{
		"agent_id": agentID,
	}

	jsonData, _ := json.Marshal(payload)
	resp, err := c.Client.Post(
		c.BaseURL+"/api/ping",
		"application/json",
		bytes.NewBuffer(jsonData),
	)
	if err != nil {
		return fmt.Errorf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("server error (%d): %s", resp.StatusCode, string(body))
	}

	return nil
}
