package enos

import (
	"encoding/json"
	"fmt"
	"os"
)

// ConnectionConfig is the legacy single-connection file (config/enos/connection.json).
// It is read only to migrate old installations into a project.
type ConnectionConfig struct {
	Code         string `json:"code"`
	ApigwAddress string `json:"apigw_address"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	OrgID        string `json:"org_id"`
}

// LoadConnectionConfig reads the legacy connection file.
func LoadConnectionConfig(path string) (*ConnectionConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read connection config: %w", err)
	}
	var c ConnectionConfig
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parse connection config: %w", err)
	}
	return &c, nil
}
