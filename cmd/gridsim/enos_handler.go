package main

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"gridsim/internal/detail"
	"gridsim/pkg/enos"
)

// EnOSHandler handles EnOS-related HTTP requests.
type EnOSHandler struct {
	mu           sync.RWMutex
	configDir    string
	client       *enos.Client
	provider     *enos.Provider
	connConfig   *enos.ConnectionConfig
	replayConfig *enos.ProviderConfig
}

// NewEnOSHandler creates a new EnOS handler.
func NewEnOSHandler(configDir string) *EnOSHandler {
	return &EnOSHandler{
		configDir: filepath.Join(configDir, "enos"),
	}
}

// Register registers EnOS API routes.
func (h *EnOSHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("/api/v1/enos/status", h.handleStatus)
	mux.HandleFunc("/api/v1/enos/start", h.handleStart)
	mux.HandleFunc("/api/v1/enos/stop", h.handleStop)
	mux.HandleFunc("/api/v1/enos/cache-stats", h.handleCacheStats)
	mux.HandleFunc("/api/v1/enos/config", h.handleConfig)
}

// handleStatus returns current EnOS provider status.
func (h *EnOSHandler) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	h.mu.RLock()
	defer h.mu.RUnlock()

	response := map[string]interface{}{
		"initialized": h.provider != nil,
		"running":     h.provider != nil && h.provider.IsRunning(),
	}

	if h.provider != nil {
		response["last_fetch_ok"] = h.provider.LastFetchOK()
		response["last_fetch_time"] = h.provider.LastFetchTime()
		response["cache_stats"] = h.provider.GetCacheStats()
	}

	if h.connConfig != nil {
		response["connection"] = map[string]interface{}{
			"code":         h.connConfig.Code,
			"apigw_address": h.connConfig.ApigwAddress,
			"org_id":       h.connConfig.OrgID,
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(w).Encode(response); err != nil {
		slog.Error("Failed to encode EnOS status response", "error", err)
	}
}

// handleStart starts the EnOS provider.
func (h *EnOSHandler) handleStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	// Already running?
	if h.provider != nil && h.provider.IsRunning() {
		writeJSON(w, http.StatusOK, map[string]string{"status": "already_running"})
		return
	}

	// Load connection config
	connPath := filepath.Join(h.configDir, "connection.json")
	connConfig, err := enos.LoadConnectionConfig(connPath)
	if err != nil {
		slog.Error("Failed to load EnOS connection config", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to load connection config: "+err.Error())
		return
	}

	// Load replay config
	replayPath := filepath.Join(h.configDir, "replay.json")
	replayConfig, err := enos.LoadProviderConfig(replayPath)
	if err != nil {
		slog.Error("Failed to load EnOS replay config", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to load replay config: "+err.Error())
		return
	}

	// Create client
	client := enos.NewClient(
		connConfig.ApigwAddress,
		connConfig.AccessKey,
		connConfig.SecretKey,
		connConfig.OrgID,
	)

	// Create and start provider
	provider := enos.NewProvider(client, *replayConfig)
	provider.Start()

	h.client = client
	h.provider = provider
	h.connConfig = connConfig
	h.replayConfig = replayConfig

	// Set global provider for strategy execution
	detail.GlobalEnOSProvider = provider

	slog.Info("EnOS provider started", "site", connConfig.Code)
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "started",
		"message": "EnOS provider started successfully",
	})
}

// handleStop stops the EnOS provider.
func (h *EnOSHandler) handleStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if h.provider == nil {
		writeJSON(w, http.StatusOK, map[string]string{"status": "not_running"})
		return
	}

	h.provider.Stop()
	detail.GlobalEnOSProvider = nil

	slog.Info("EnOS provider stopped")
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "stopped",
		"message": "EnOS provider stopped successfully",
	})
}

// handleCacheStats returns cache statistics.
func (h *EnOSHandler) handleCacheStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	h.mu.RLock()
	defer h.mu.RUnlock()

	if h.provider == nil {
		writeError(w, http.StatusNotFound, "provider not initialized")
		return
	}

	stats := h.provider.GetCacheStats()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"cache_stats": stats,
	})
}

// handleConfig returns current configuration.
func (h *EnOSHandler) handleConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.handleGetConfig(w, r)
	case http.MethodPut:
		h.handlePutConfig(w, r)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *EnOSHandler) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	response := map[string]interface{}{}

	// Load connection config
	connPath := filepath.Join(h.configDir, "connection.json")
	if data, err := os.ReadFile(connPath); err == nil {
		var conn map[string]interface{}
		if json.Unmarshal(data, &conn) == nil {
			// Don't expose secret key
			if sk, ok := conn["secret_key"].(string); ok && len(sk) > 4 {
				conn["secret_key"] = sk[len(sk)-4:]
			}
			response["connection"] = conn
		}
	}

	// Load replay config
	replayPath := filepath.Join(h.configDir, "replay.json")
	if data, err := os.ReadFile(replayPath); err == nil {
		var replay map[string]interface{}
		if json.Unmarshal(data, &replay) == nil {
			response["replay"] = replay
		}
	}

	writeJSON(w, http.StatusOK, response)
}

func (h *EnOSHandler) handlePutConfig(w http.ResponseWriter, r *http.Request) {
	var req map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	// Stop provider if running
	if h.provider != nil && h.provider.IsRunning() {
		h.provider.Stop()
		detail.GlobalEnOSProvider = nil
	}

	// Save connection config if provided
	if conn, ok := req["connection"].(map[string]interface{}); ok {
		connPath := filepath.Join(h.configDir, "connection.json")
		data, err := json.MarshalIndent(conn, "", "  ")
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to marshal connection config")
			return
		}
		if err := os.WriteFile(connPath, data, 0600); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save connection config")
			return
		}
	}

	// Save replay config if provided
	if replay, ok := req["replay"].(map[string]interface{}); ok {
		replayPath := filepath.Join(h.configDir, "replay.json")
		data, err := json.MarshalIndent(replay, "", "  ")
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to marshal replay config")
			return
		}
		if err := os.WriteFile(replayPath, data, 0644); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save replay config")
			return
		}
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "saved",
		"message": "Configuration saved successfully. Start the provider to apply changes.",
	})
}

// Stop stops the provider (for graceful shutdown).
func (h *EnOSHandler) Stop() {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.provider != nil {
		h.provider.Stop()
		detail.GlobalEnOSProvider = nil
	}
}
