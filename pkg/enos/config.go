package enos

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// ConnectionConfig holds EnOS connection credentials.
type ConnectionConfig struct {
	Code              string `json:"code"`                 // Site code
	ApigwAddress      string `json:"apigw_address"`        // e.g., "ag-cn5.envisioniot.com"
	AccessKey         string `json:"access_key"`           // EnOS access key
	SecretKey         string `json:"secret_key"`           // EnOS secret key
	OrgID             string `json:"org_id"`               // Organization ID
	AccessKeyEncrypted string `json:"access_key_encrypted,omitempty"` // Encrypted AK (if using encryption)
	SecretKeyEncrypted string `json:"secret_key_encrypted,omitempty"` // Encrypted SK (if using encryption)
}

// LoadConnectionConfig loads connection config from JSON file.
func LoadConnectionConfig(path string) (*ConnectionConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read connection config: %w", err)
	}

	var config ConnectionConfig
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse connection config: %w", err)
	}

	// Use encrypted values if present (decryption should be done by caller)
	if config.AccessKeyEncrypted != "" && config.AccessKey == "" {
		config.AccessKey = config.AccessKeyEncrypted // Caller should decrypt
	}
	if config.SecretKeyEncrypted != "" && config.SecretKey == "" {
		config.SecretKey = config.SecretKeyEncrypted // Caller should decrypt
	}

	return &config, nil
}

// SaveConnectionConfig saves connection config to JSON file.
func SaveConnectionConfig(path string, config *ConnectionConfig) error {
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal connection config: %w", err)
	}

	// Ensure directory exists
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	if err := os.WriteFile(path, data, 0600); err != nil {
		return fmt.Errorf("failed to write connection config: %w", err)
	}

	return nil
}

// LoadConfigsFromDirectory loads all connection configs from a directory.
// Files should be named *.json
func LoadConfigsFromDirectory(dir string) (map[string]*ConnectionConfig, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("failed to read config directory: %w", err)
	}

	configs := make(map[string]*ConnectionConfig)
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}

		path := filepath.Join(dir, entry.Name())
		config, err := LoadConnectionConfig(path)
		if err != nil {
			return nil, fmt.Errorf("failed to load %s: %w", entry.Name(), err)
		}

		if config.Code == "" {
			config.Code = entry.Name()[:len(entry.Name())-5] // Strip .json
		}

		configs[config.Code] = config
	}

	return configs, nil
}
