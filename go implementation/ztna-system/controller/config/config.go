package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// Config holds the controller configuration
type Config struct {
	Server   ServerConfig   `yaml:"server"`
	Database DatabaseConfig `yaml:"database"`
	Logging  LoggingConfig  `yaml:"logging"`
}

// ServerConfig holds server-specific configuration
type ServerConfig struct {
	Address  string     `yaml:"address"`
	MTLSConfig MTLSConfig `yaml:"mtls"`
}

// MTLSConfig holds mTLS certificate paths
type MTLSConfig struct {
	CACert     string `yaml:"ca_cert"`
	ServerCert string `yaml:"server_cert"`
	ServerKey  string `yaml:"server_key"`
}

// DatabaseConfig holds database configuration
type DatabaseConfig struct {
	Path string `yaml:"path"`
}

// LoggingConfig holds logging configuration
type LoggingConfig struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
	Output string `yaml:"output"`
}

// LoadConfig loads configuration from a YAML file
func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %v", err)
	}

	var config Config
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %v", err)
	}

	// Validate required fields
	if config.Server.Address == "" {
		return nil, fmt.Errorf("server.address is required")
	}
	if config.Server.MTLSConfig.CACert == "" {
		return nil, fmt.Errorf("server.mtls.ca_cert is required")
	}
	if config.Server.MTLSConfig.ServerCert == "" {
		return nil, fmt.Errorf("server.mtls.server_cert is required")
	}
	if config.Server.MTLSConfig.ServerKey == "" {
		return nil, fmt.Errorf("server.mtls.server_key is required")
	}
	if config.Database.Path == "" {
		return nil, fmt.Errorf("database.path is required")
	}

	return &config, nil
}

// DefaultConfig returns a default configuration
func DefaultConfig() *Config {
	return &Config{
		Server: ServerConfig{
			Address: "0.0.0.0:50051",
			MTLSConfig: MTLSConfig{
				CACert:     "/etc/ztna/ca.crt",
				ServerCert: "/etc/ztna/controller.crt",
				ServerKey:  "/etc/ztna/controller.key",
			},
		},
		Database: DatabaseConfig{
			Path: "/var/lib/ztna/controller.db",
		},
		Logging: LoggingConfig{
			Level:  "info",
			Format: "text",
			Output: "stdout",
		},
	}
}
