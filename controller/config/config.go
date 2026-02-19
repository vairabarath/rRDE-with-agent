package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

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
	Address    string     `yaml:"address"`
	MTLSConfig MTLSConfig `yaml:"mtls"`
}

// MTLSConfig holds mTLS certificate paths
type MTLSConfig struct {
	CACert     string `yaml:"ca_cert"`
	CAKey      string `yaml:"ca_key"`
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
	configDir := filepath.Dir(path)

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
	if config.Server.MTLSConfig.CAKey == "" {
		if strings.HasSuffix(config.Server.MTLSConfig.CACert, ".crt") {
			config.Server.MTLSConfig.CAKey = strings.TrimSuffix(config.Server.MTLSConfig.CACert, ".crt") + ".key"
		} else if strings.HasSuffix(config.Server.MTLSConfig.CACert, ".pem") {
			config.Server.MTLSConfig.CAKey = strings.TrimSuffix(config.Server.MTLSConfig.CACert, ".pem") + ".key"
		} else {
			config.Server.MTLSConfig.CAKey = config.Server.MTLSConfig.CACert + ".key"
		}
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

	config.Server.MTLSConfig.CACert = resolvePath(configDir, config.Server.MTLSConfig.CACert)
	config.Server.MTLSConfig.CAKey = resolvePath(configDir, config.Server.MTLSConfig.CAKey)
	config.Server.MTLSConfig.ServerCert = resolvePath(configDir, config.Server.MTLSConfig.ServerCert)
	config.Server.MTLSConfig.ServerKey = resolvePath(configDir, config.Server.MTLSConfig.ServerKey)
	config.Database.Path = resolvePath(configDir, config.Database.Path)

	return &config, nil
}

func resolvePath(baseDir, p string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	return filepath.Clean(filepath.Join(baseDir, p))
}

// DefaultConfig returns a default configuration
func DefaultConfig() *Config {
	return &Config{
		Server: ServerConfig{
			Address: "0.0.0.0:50051",
			MTLSConfig: MTLSConfig{
				CACert:     "/etc/ztna/ca.crt",
				CAKey:      "/etc/ztna/ca.key",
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
