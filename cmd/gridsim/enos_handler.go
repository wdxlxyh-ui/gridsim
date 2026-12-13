package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"gridsim/internal/detail"
	"gridsim/pkg/enos"
)

// EnOSHandler serves the EnOS project API. Projects hold the connection and the point list.
// Strategies start the feeds they need, so no separate start/stop step exists.
type EnOSHandler struct {
	manager *enos.Manager
	initErr error
}

// NewEnOSHandler loads the project store from configDir/enos and sets detail.GlobalEnOSSource.
// A load error does not stop the server. The EnOS endpoints then return 503 with the error.
func NewEnOSHandler(configDir string) *EnOSHandler {
	store, err := enos.OpenProjectStore(configDirEnOS(configDir))
	if err != nil {
		slog.Error("EnOS: failed to open project store", "error", err)
		return &EnOSHandler{initErr: err}
	}
	m := enos.NewManager(store)
	detail.GlobalEnOSSource = m.Source()
	return &EnOSHandler{manager: m}
}

func configDirEnOS(configDir string) string {
	return filepath.Join(configDir, "enos")
}

// Register registers the EnOS routes.
func (h *EnOSHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("/api/v1/enos/projects", h.handleProjects)
	mux.HandleFunc("/api/v1/enos/projects/", h.handleProject)
	mux.HandleFunc("/api/v1/enos/feeds", h.handleFeeds)
	mux.HandleFunc("/api/v1/enos/value", h.handleValue)
}

// Stop stops all EnOS feeds. Call it on shutdown.
func (h *EnOSHandler) Stop() {
	if h.manager != nil {
		h.manager.Close()
		detail.GlobalEnOSSource = nil
	}
}

// enosConnectionDTO is a connection as returned by the API. The secret key is masked to its last 4 characters.
type enosConnectionDTO struct {
	ApigwAddress  string `json:"apigw_address"`
	OrgID         string `json:"org_id"`
	AccessKey     string `json:"access_key"`
	SecretKeyHint string `json:"secret_key_hint"`
	HasSecret     bool   `json:"has_secret"`
}

type enosProjectDTO struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Connection enosConnectionDTO `json:"connection"`
	Points     []enos.Point      `json:"points"`
	UpdatedAt  time.Time         `json:"updated_at"`
}

// enosProjectInputDTO is the body of create and update. An empty secret_key keeps the stored key.
type enosProjectInputDTO struct {
	Name       string `json:"name"`
	Connection struct {
		ApigwAddress string `json:"apigw_address"`
		OrgID        string `json:"org_id"`
		AccessKey    string `json:"access_key"`
		SecretKey    string `json:"secret_key"`
	} `json:"connection"`
	Points []enos.Point `json:"points"`
}

func (in enosProjectInputDTO) toInput() enos.ProjectInput {
	return enos.ProjectInput{
		Name: in.Name,
		Connection: enos.Connection{
			ApigwAddress: in.Connection.ApigwAddress,
			OrgID:        in.Connection.OrgID,
			AccessKey:    in.Connection.AccessKey,
			SecretKey:    in.Connection.SecretKey,
		},
		Points: in.Points,
	}
}

func toProjectDTO(p enos.Project) enosProjectDTO {
	hint := ""
	if n := len(p.Connection.SecretKey); n > 0 {
		if n > 4 {
			hint = "****" + p.Connection.SecretKey[n-4:]
		} else {
			hint = "****"
		}
	}
	points := p.Points
	if points == nil {
		points = []enos.Point{}
	}
	return enosProjectDTO{
		ID:   p.ID,
		Name: p.Name,
		Connection: enosConnectionDTO{
			ApigwAddress:  p.Connection.ApigwAddress,
			OrgID:         p.Connection.OrgID,
			AccessKey:     p.Connection.AccessKey,
			SecretKeyHint: hint,
			HasSecret:     p.Connection.SecretKey != "",
		},
		Points:    points,
		UpdatedAt: p.UpdatedAt,
	}
}

// ready reports whether the store loaded. It writes the error response when it did not.
func (h *EnOSHandler) ready(w http.ResponseWriter) bool {
	if h.manager == nil {
		writeError(w, http.StatusServiceUnavailable, "EnOS 项目配置加载失败: "+h.initErr.Error())
		return false
	}
	return true
}

// writeEnOSError maps store and manager errors to HTTP status codes.
func writeEnOSError(w http.ResponseWriter, err error) {
	var ve *enos.ValidationError
	switch {
	case errors.As(err, &ve):
		writeError(w, http.StatusBadRequest, ve.Msg)
	case errors.Is(err, enos.ErrNotFound), errors.Is(err, enos.ErrProjectNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

func (h *EnOSHandler) handleProjects(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		list := h.manager.Store().List()
		out := make([]enosProjectDTO, 0, len(list))
		for _, p := range list {
			out = append(out, toProjectDTO(p))
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"projects": out})
	case http.MethodPost:
		var in enosProjectInputDTO
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}
		p, err := h.manager.Store().Create(in.toInput())
		if err != nil {
			writeEnOSError(w, err)
			return
		}
		slog.Info("EnOS project created", "id", p.ID, "name", p.Name)
		writeJSON(w, http.StatusCreated, toProjectDTO(p))
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// handleProject routes /api/v1/enos/projects/{id} and its actions.
func (h *EnOSHandler) handleProject(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w) {
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/enos/projects/")
	parts := strings.SplitN(rest, "/", 2)
	id := parts[0]
	if id == "" {
		writeError(w, http.StatusNotFound, "project id required")
		return
	}

	if len(parts) == 2 {
		switch parts[1] {
		case "test-connection":
			h.testConnection(w, r, id)
		case "test-point":
			h.testPoint(w, r, id)
		default:
			writeError(w, http.StatusNotFound, "unknown action")
		}
		return
	}

	switch r.Method {
	case http.MethodGet:
		p, ok := h.manager.Store().Get(id)
		if !ok {
			writeError(w, http.StatusNotFound, enos.ErrNotFound.Error())
			return
		}
		writeJSON(w, http.StatusOK, toProjectDTO(p))
	case http.MethodPut:
		var in enosProjectInputDTO
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}
		p, err := h.manager.Store().Update(id, in.toInput())
		if err != nil {
			writeEnOSError(w, err)
			return
		}
		// Feeds built on the old connection or point list must not keep running.
		h.manager.InvalidateProject(id)
		slog.Info("EnOS project updated", "id", p.ID, "name", p.Name)
		writeJSON(w, http.StatusOK, toProjectDTO(p))
	case http.MethodDelete:
		if err := h.manager.Store().Delete(id); err != nil {
			writeEnOSError(w, err)
			return
		}
		h.manager.InvalidateProject(id)
		slog.Info("EnOS project deleted", "id", id)
		writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *EnOSHandler) testConnection(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if err := h.manager.TestConnection(id); err != nil {
		if errors.Is(err, enos.ErrProjectNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusBadGateway, "连接 EnOS 失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "message": "鉴权通过"})
}

type enosTestPointDTO struct {
	AssetID       string `json:"asset_id"`
	PointID       string `json:"point_id"`
	WindowMinutes int    `json:"window_minutes"`
}

func (h *EnOSHandler) testPoint(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var in enosTestPointDTO
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	in.AssetID = strings.TrimSpace(in.AssetID)
	in.PointID = strings.TrimSpace(in.PointID)
	if in.AssetID == "" || in.PointID == "" {
		writeError(w, http.StatusBadRequest, "资产 ID 和测点 ID 不能为空")
		return
	}
	if in.WindowMinutes <= 0 {
		in.WindowMinutes = 10
	}
	if in.WindowMinutes > 60 {
		writeError(w, http.StatusBadRequest, "测试时间窗口不能超过 60 分钟")
		return
	}
	res, err := h.manager.TestPoint(id, in.AssetID, in.PointID, time.Duration(in.WindowMinutes)*time.Minute)
	if err != nil {
		if errors.Is(err, enos.ErrProjectNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusBadGateway, fmt.Sprintf("拉取测点数据失败: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *EnOSHandler) handleFeeds(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !h.ready(w) {
		return
	}
	feeds := h.manager.Statuses()
	writeJSON(w, http.StatusOK, map[string]interface{}{"feeds": feeds, "count": len(feeds)})
}

// handleValue returns the latest value of an EnOS point for Python microgrid simulator.
// GET /api/v1/enos/value?project_id=xxx&point_id=xxx
func (h *EnOSHandler) handleValue(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !h.ready(w) {
		return
	}

	projectID := r.URL.Query().Get("project_id")
	pointID := r.URL.Query().Get("point_id")
	if projectID == "" || pointID == "" {
		writeError(w, http.StatusBadRequest, "project_id and point_id are required")
		return
	}

	// Acquire a realtime feed
	req := enos.Request{
		ProjectID: projectID,
		PointID:   pointID,
		Mode:      enos.ModeRealtime,
	}
	feed, err := h.manager.Acquire(req)
	if err != nil {
		writeEnOSError(w, err)
		return
	}

	// Get the latest value (current time in milliseconds)
	nowMs := time.Now().UnixMilli()
	value, ok := feed.Lookup(nowMs)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"value":     nil,
			"timestamp": time.Now().UTC().Format(time.RFC3339),
			"ok":        false,
			"error":     "no data available",
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"value":     value,
		"timestamp": time.Now().UTC().Format(time.RFC3339),
		"ok":        true,
	})
}
