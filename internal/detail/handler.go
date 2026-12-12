package detail

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gridsim/internal/model"
	"gridsim/pkg/config"
	apierrors "gridsim/pkg/errors"
	"gridsim/pkg/library"
)

type DetailHandler struct {
	store  *library.Store
	engine *Engine
	cfgDir string
	instID string

	// sortedOrderCache 缓存按 (PointType, IOA) 排序后的 IOA 顺序。
	// 点集不变时排序顺序固定，避免每次轮询都做全量 sort.Slice。
	sortMu         sync.Mutex
	sortedIOAs     []uint32
	sortedForCount int
}

func NewDetailHandler(instID string, store *library.Store, engine *Engine, cfgDir string) *DetailHandler {
	return &DetailHandler{
		store:  store,
		engine: engine,
		cfgDir: cfgDir,
		instID: instID,
	}
}

func (h *DetailHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("/api/v1/instances/"+h.instID+"/points", h.handlePoints)
	mux.HandleFunc("/api/v1/instances/"+h.instID+"/points/", h.handlePointsByIOA)
	mux.HandleFunc("/api/v1/instances/"+h.instID+"/upload-csv", h.handleUploadCSV)
	mux.HandleFunc("/api/v1/instances/"+h.instID+"/csv-files", h.handleListCSVFiles)
}

func (h *DetailHandler) handlePoints(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.listSnapshots(w, r)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (h *DetailHandler) handlePointsByIOA(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/instances/"+h.instID+"/points/")
	parts := strings.Split(path, "/")
	if len(parts) == 0 || parts[0] == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing IOA"})
		return
	}

	// Handle sub-routes
	if parts[0] == "export" {
		h.exportCSV(w, r)
		return
	}
	if parts[0] == "auto-change" {
		h.handleAutoChangeConfig(w, r, parts)
		return
	}
	if parts[0] == "batch" && r.Method == http.MethodPost {
		h.batchSetValue(w, r)
		return
	}

	ioa, err := strconv.ParseUint(parts[0], 10, 32)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid IOA: " + parts[0]})
		return
	}

	switch r.Method {
	case http.MethodGet:
		h.getSnapshot(w, uint32(ioa))
	case http.MethodPut:
		if len(parts) >= 2 && parts[1] == "qds" {
			h.setQDS(w, r, uint32(ioa))
		} else {
			h.setValue(w, r, uint32(ioa))
		}
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (h *DetailHandler) handleAutoChangeConfig(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) >= 2 && parts[1] == "batch" {
		h.batchAutoChange(w, r)
		return
	}
	if len(parts) >= 2 && parts[1] == "export" {
		h.exportAutoConfig(w, r)
		return
	}
	if len(parts) >= 2 && parts[1] == "import" {
		h.importAutoConfig(w, r)
		return
	}

	if len(parts) < 2 || parts[1] == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing IOA for auto-change"})
		return
	}

	ioa, err := strconv.ParseUint(parts[1], 10, 32)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid IOA"})
		return
	}

	p, ok := h.store.Get(uint32(ioa))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "point not found"})
		return
	}
	if IsAODO(p.PointType) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "AO/DO does not support auto-change"})
		return
	}

	switch r.Method {
	case http.MethodGet:
		h.getAutoChange(w, uint32(ioa))
	case http.MethodPut:
		h.putAutoChange(w, r, uint32(ioa))
	case http.MethodDelete:
		h.deleteAutoChange(w, uint32(ioa))
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (h *DetailHandler) listSnapshots(w http.ResponseWriter, r *http.Request) {
	points := h.store.GetAll()

	// 建立 IOA → snapshot 映射，并按缓存的排序顺序输出。
	byIOA := make(map[uint32]model.PointSnapshot, len(points))
	for _, p := range points {
		byIOA[p.IOA] = pointToSnapshot(p)
	}

	order := h.sortedOrder(points)
	snapshots := make([]model.PointSnapshot, 0, len(order))
	for _, ioa := range order {
		if snap, ok := byIOA[ioa]; ok {
			snapshots = append(snapshots, snap)
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"points":       snapshots,
		"refreshed_at": time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
	})
}

// sortedOrder 返回按 (AI优先, 然后 IOA 升序) 排序的 IOA 序列。
// 仅在点集数量变化时重新计算并缓存，避免每次轮询全量排序。
func (h *DetailHandler) sortedOrder(points []*config.Point) []uint32 {
	h.sortMu.Lock()
	defer h.sortMu.Unlock()

	if h.sortedIOAs != nil && h.sortedForCount == len(points) {
		return h.sortedIOAs
	}

	sorted := make([]*config.Point, len(points))
	copy(sorted, points)
	sort.Slice(sorted, func(i, j int) bool {
		pi, pj := sorted[i], sorted[j]
		if pi.PointType != pj.PointType {
			if pi.PointType == config.TypeAI {
				return true
			}
			if pj.PointType == config.TypeAI {
				return false
			}
		}
		return pi.IOA < pj.IOA
	})

	order := make([]uint32, len(sorted))
	for i, p := range sorted {
		order[i] = p.IOA
	}
	h.sortedIOAs = order
	h.sortedForCount = len(points)
	return order
}

func (h *DetailHandler) getSnapshot(w http.ResponseWriter, ioa uint32) {
	p, ok := h.store.Get(ioa)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "point not found"})
		return
	}
	writeJSON(w, http.StatusOK, pointToSnapshot(p))
}

// handleBatchRead handles GET /points/batch?ioas=16385,16386,16387
func (h *DetailHandler) handleBatchRead(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	ioasStr := r.URL.Query().Get("ioas")
	if ioasStr == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing ioas query parameter"})
		return
	}
	parts := strings.Split(ioasStr, ",")
	snapshots := make([]model.PointSnapshot, 0, len(parts))
	for _, s := range parts {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		ioa, err := strconv.ParseUint(s, 10, 32)
		if err != nil {
			continue
		}
		if p, ok := h.store.Get(uint32(ioa)); ok {
			snapshots = append(snapshots, pointToSnapshot(p))
		}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"points":       snapshots,
		"refreshed_at": time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
	})
}

func (h *DetailHandler) setValue(w http.ResponseWriter, r *http.Request, ioa uint32) {
	p, ok := h.store.Get(ioa)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "point not found"})
		return
	}

	// Check API update policy
	if !h.engine.CheckAPIWriteAllowed(ioa) {
		writeJSON(w, http.StatusForbidden, map[string]string{
			"error": "该点已配置自动变化策略，不允许通过接口写入",
		})
		return
	}

	if !IsSetValueAllowed(p.PointType) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "AO/DO does not support set-value"})
		return
	}

	var body struct {
		Value     *float64 `json:"value"`
		BoolValue *bool    `json:"bool_value"`
		IntValue  *int32   `json:"int_value"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}

	var changed bool
	switch p.PointType {
	case config.TypeAI:
		if body.Value != nil {
			if _, err := h.store.SetValue(ioa, *body.Value); err == nil {
				changed = true
			}
		}
	case config.TypeDI:
		if body.BoolValue != nil {
			if _, err := h.store.SetBoolValue(ioa, *body.BoolValue); err == nil {
				changed = true
			}
		} else if body.Value != nil {
			bv := int64(*body.Value) != 0
			if _, err := h.store.SetBoolValue(ioa, bv); err == nil {
				changed = true
			}
		}
	case config.TypePI:
		if body.IntValue != nil {
			if _, err := h.store.SetIntValue(ioa, *body.IntValue); err == nil {
				changed = true
			}
		} else if body.Value != nil {
			if _, err := h.store.SetIntValue(ioa, int32(*body.Value)); err == nil {
				changed = true
			}
		}
	}

	if changed {
		h.engine.HandleAOFollow(ioa)
		pub, ok := h.store.Get(ioa)
		if ok {
			// We need the publisher from the engine. Since Handler owns engine reference,
			// we call publish via the same publisher interface stored in engine.
			h.engine.pub.Publish(pub)
		}
		slog.Info("置数成功", "ioa", ioa, "instance", h.instID)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"ioa":     ioa,
		"changed": changed,
	})
}

func (h *DetailHandler) setQDS(w http.ResponseWriter, r *http.Request, ioa uint32) {
	var qds config.QualityDescriptor
	if err := json.NewDecoder(r.Body).Decode(&qds); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}

	p, err := h.store.SetQDS(ioa, qds)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}

	h.engine.pub.Publish(p)
	slog.Info("QDS更新", "ioa", ioa, "instance", h.instID, "qds", qds)

	writeJSON(w, http.StatusOK, pointToSnapshot(p))
}

// batchSetValue handles POST /points/batch — write multiple point values in one request.
// This is the core interface for automated testing: it ensures all points are written
// within a single request, so EGC polls see consistent data.
func (h *DetailHandler) batchSetValue(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Points []struct {
			IOA       uint32   `json:"ioa"`
			Value     *float64 `json:"value"`
			BoolValue *bool    `json:"bool_value"`
			IntValue  *int32   `json:"int_value"`
		} `json:"points"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}
	if len(body.Points) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "empty points array"})
		return
	}

	type result struct {
		IOA     uint32 `json:"ioa"`
		Success bool   `json:"success"`
		Changed bool   `json:"changed,omitempty"`
		Error   string `json:"error,omitempty"`
	}
	results := make([]result, 0, len(body.Points))
	succeeded := 0

	for _, pt := range body.Points {
		p, ok := h.store.Get(pt.IOA)
		if !ok {
			results = append(results, result{IOA: pt.IOA, Success: false, Error: "point not found"})
			continue
		}
		if !IsSetValueAllowed(p.PointType) {
			results = append(results, result{IOA: pt.IOA, Success: false, Error: "AO/DO does not support set-value"})
			continue
		}
		if !h.engine.CheckAPIWriteAllowed(pt.IOA) {
			results = append(results, result{IOA: pt.IOA, Success: false, Error: "point has auto-change strategy that blocks API writes"})
			continue
		}

		var changed bool
		switch p.PointType {
		case config.TypeAI:
			if pt.Value != nil {
				if _, err := h.store.SetValue(pt.IOA, *pt.Value); err == nil {
					changed = true
				}
			}
		case config.TypeDI:
			if pt.BoolValue != nil {
				if _, err := h.store.SetBoolValue(pt.IOA, *pt.BoolValue); err == nil {
					changed = true
				}
			} else if pt.Value != nil {
				bv := int64(*pt.Value) != 0
				if _, err := h.store.SetBoolValue(pt.IOA, bv); err == nil {
					changed = true
				}
			}
		case config.TypePI:
			if pt.IntValue != nil {
				if _, err := h.store.SetIntValue(pt.IOA, *pt.IntValue); err == nil {
					changed = true
				}
			} else if pt.Value != nil {
				if _, err := h.store.SetIntValue(pt.IOA, int32(*pt.Value)); err == nil {
					changed = true
				}
			}
		}

		if changed {
			h.engine.HandleAOFollow(pt.IOA)
			pub, ok := h.store.Get(pt.IOA)
			if ok {
				h.engine.pub.Publish(pub)
			}
			succeeded++
		}
		results = append(results, result{
			IOA:     pt.IOA,
			Success: true,
			Changed: changed,
		})
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success":   true,
		"results":   results,
		"total":     len(body.Points),
		"succeeded": succeeded,
		"failed":    len(body.Points) - succeeded,
	})
}

func (h *DetailHandler) getAutoChange(w http.ResponseWriter, ioa uint32) {
	cfg, ok := h.engine.GetConfig(ioa)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no auto-change config"})
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (h *DetailHandler) putAutoChange(w http.ResponseWriter, r *http.Request, ioa uint32) {
	var req struct {
		Strategy string               `json:"strategy"`
		Enabled  bool                 `json:"enabled"`
		Params   model.StrategyParams `json:"params"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}

	if req.Params.PeriodMs > 0 && req.Params.PeriodMs < 100 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "period_ms must be >= 100"})
		return
	}

	if model.StrategyType(req.Strategy) == model.StrategyEnOSReplay {
		if err := NormalizeEnOSParams(&req.Params); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	}

	if model.StrategyType(req.Strategy) == model.StrategyCustomFormula {
		ioas := parseCrossIOAList(req.Params.CustomIOAs)
		if len(ioas) < 2 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "custom formula requires at least 2 associated IOAs"})
			return
		}
		if len(ioas) > 50 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "custom formula supports at most 50 associated IOAs"})
			return
		}
		if req.Params.CustomFormula == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "custom formula cannot be empty"})
			return
		}
	}

	cfg := &model.AutoChangeConfig{
		PointIOA:  ioa,
		Strategy:  model.StrategyType(req.Strategy),
		Enabled:   req.Enabled,
		Params:    req.Params,
		UpdatedAt: time.Now(),
	}

	if err := h.engine.StartOrUpdate(cfg); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "ioa": ioa})
}

func (h *DetailHandler) deleteAutoChange(w http.ResponseWriter, ioa uint32) {
	if err := h.engine.Remove(ioa); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true})
}

func (h *DetailHandler) batchAutoChange(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var req struct {
		IOAs   []uint32        `json:"ioas"`
		Config json.RawMessage `json:"config"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}

	var autoCfg struct {
		Strategy string               `json:"strategy"`
		Enabled  bool                 `json:"enabled"`
		Params   model.StrategyParams `json:"params"`
	}
	if err := json.Unmarshal(req.Config, &autoCfg); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid config: " + err.Error()})
		return
	}

	if autoCfg.Params.PeriodMs > 0 && autoCfg.Params.PeriodMs < 100 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "period_ms must be >= 100"})
		return
	}

	if model.StrategyType(autoCfg.Strategy) == model.StrategyEnOSReplay {
		if err := NormalizeEnOSParams(&autoCfg.Params); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	}

	success := 0
	failed := 0
	var errors []string

	for _, ioa := range req.IOAs {
		p, ok := h.store.Get(ioa)
		if !ok {
			failed++
			errors = append(errors, fmt.Sprintf("IOA %d: point not found", ioa))
			continue
		}
		if IsAODO(p.PointType) {
			failed++
			errors = append(errors, fmt.Sprintf("IOA %d: AO/DO not supported", ioa))
			continue
		}

		cfg := &model.AutoChangeConfig{
			PointIOA:  ioa,
			Strategy:  model.StrategyType(autoCfg.Strategy),
			Enabled:   autoCfg.Enabled,
			Params:    autoCfg.Params,
			UpdatedAt: time.Now(),
		}
		if err := h.engine.StartOrUpdate(cfg); err != nil {
			failed++
			errors = append(errors, fmt.Sprintf("IOA %d: %s", ioa, err.Error()))
			continue
		}
		success++
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"total":   len(req.IOAs),
		"ok":      success,
		"failed":  failed,
		"errors":  errors,
	})
}

func (h *DetailHandler) exportAutoConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	points := h.store.GetAll()
	configs := h.engine.AllConfigs()

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="auto_changes_%s.csv"`, h.instID))
	// BOM for Excel UTF-8
	w.Write([]byte{0xEF, 0xBB, 0xBF})

	writer := csv.NewWriter(w)
	defer writer.Flush()

	// Header: IOA, name, mode code, then A~G param columns
	writer.Write([]string{"信息体地址", "测点名称", "自动变化模式", "A", "B", "C", "D", "E", "F", "G"})

	// Legend rows: explain codes and A~G mapping per strategy
	writer.Write([]string{"", "代码说明", "1=递增 2=随机 3=CSV 4=取大 5=取小 6=SOC 7=电量 8=AO关联 9=接口更新 10=手动", "", "", "", "", "", "", ""})
	writer.Write([]string{"", "递增(A~D)", "A=起始值 B=步长 C=周期(ms) D=最大值", "", "", "", "", "", "", ""})
	writer.Write([]string{"", "随机(A~D)", "A=最小值 B=最大值 C=周期(ms) D=小数位数", "", "", "", "", "", "", ""})
	writer.Write([]string{"", "MAX/MIN(A~B)", "A=IOA列表(分号分隔) B=关联IOA", "", "", "", "", "", "", ""})
	writer.Write([]string{"", "SOC(A~D)", "A=初始SOC(%) B=额定容量(kWh) C=功率AI点号 D=积分周期(ms)", "", "", "", "", "", "", ""})
	writer.Write([]string{"", "电量(A~D)", "A=初始电量(kWh) B=统计类别(0充电/1放电) C=功率AI点号 D=积分周期(ms)", "", "", "", "", "", "", ""})
	writer.Write([]string{"", "AO关联(A)", "A=关联AO点号", "", "", "", "", "", "", ""})
	writer.Write([]string{"", "接口更新(A)", "A=初始值", "", "", "", "", "", "", ""})
	writer.Write([]string{"", "手动", "不自动计算，需通过API置数", "", "", "", "", "", "", ""})

	// Sort points by IOA ascending for consistent output
	sort.Slice(points, func(i, j int) bool {
		return points[i].IOA < points[j].IOA
	})

	for _, p := range points {
		code := ""
		var a, b, c, d, e, f, g string
		if cfg, ok := configs[p.IOA]; ok && cfg.Enabled {
			code = strategyToCode(cfg.Strategy)
			a, b, c, d, e, f, g = paramsToABCDEFG(cfg.Strategy, &cfg.Params)
		}
		writer.Write([]string{
			strconv.FormatUint(uint64(p.IOA), 10),
			p.Name,
			code,
			a, b, c, d, e, f, g,
		})
	}
}

func (h *DetailHandler) importAutoConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	r.ParseMultipartForm(32 << 20)
	file, _, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "no CSV file provided"})
		return
	}
	defer file.Close()

	reader := csv.NewReader(file)
	records, err := reader.ReadAll()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "failed to parse CSV: " + err.Error()})
		return
	}

	if len(records) < 3 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "CSV file is empty or missing data rows"})
		return
	}

	// Skip header (row 0), legend rows (rows 1~9), process data rows
	legendCount := 0
	for i, row := range records {
		if i == 0 {
			continue
		}
		code := ""
		if len(row) > 2 {
			code = strings.TrimSpace(row[2])
		}
		if code == "" || strings.ContainsAny(code, "=") {
			legendCount++
			continue
		}
		break
	}

	configs := make(map[uint32]*model.AutoChangeConfig)
	success := 0
	skipped := 0
	dataRows := records[legendCount+1:]
	for _, row := range dataRows {
		if len(row) < 3 {
			skipped++
			continue
		}
		ioa, err := strconv.ParseUint(strings.TrimSpace(row[0]), 10, 32)
		if err != nil {
			skipped++
			continue
		}
		code := strings.TrimSpace(row[2])
		if code == "" {
			skipped++
			continue
		}
		strategy := codeToStrategy(code)
		if strategy == "" {
			skipped++
			continue
		}
		p, ok := h.store.Get(uint32(ioa))
		if !ok {
			skipped++
			continue
		}
		if IsAODO(p.PointType) {
			skipped++
			continue
		}

		// Parse A~G columns
		cols := make([]string, 7)
		for j := 0; j < 7 && j+3 < len(row); j++ {
			cols[j] = strings.TrimSpace(row[j+3])
		}
		params := abcdefgToParams(strategy, cols[0], cols[1], cols[2], cols[3], cols[4], cols[5], cols[6])

		configs[uint32(ioa)] = &model.AutoChangeConfig{
			PointIOA:  uint32(ioa),
			Strategy:  strategy,
			Enabled:   true,
			Params:    params,
			UpdatedAt: time.Now(),
		}
		success++
	}

	if err := h.engine.SaveAll(configs); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"total":   len(records) - 2,
		"applied": success,
		"skipped": skipped,
	})
}

func (h *DetailHandler) exportCSV(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	points := h.store.GetAll()

	// Sort: AI first, then by IOA ascending (match UI display order)
	sort.Slice(points, func(i, j int) bool {
		if (points[i].PointType == config.TypeAI) != (points[j].PointType == config.TypeAI) {
			return points[i].PointType == config.TypeAI
		}
		return points[i].IOA < points[j].IOA
	})

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="points_%s.csv"`, h.instID))
	// BOM for Excel UTF-8
	w.Write([]byte{0xEF, 0xBB, 0xBF})

	writer := csv.NewWriter(w)
	defer writer.Flush()

	writer.Write([]string{"信息体地址", "测点名称", "测点类型", "实时值", "测点值更新时间"})
	for _, p := range points {
		val := formatPointValueStr(p)
		ts := p.Timestamp.Format("2006-01-02 15:04:05.000")
		writer.Write([]string{
			strconv.FormatUint(uint64(p.IOA), 10),
			p.Name,
			string(p.PointType),
			val,
			ts,
		})
	}
}

func (h *DetailHandler) handleUploadCSV(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	r.ParseMultipartForm(32 << 20)
	file, header, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "no file provided"})
		return
	}
	defer file.Close()

	csvDir := filepath.Join(h.cfgDir, "csv", h.instID)
	os.MkdirAll(csvDir, 0755)

	filename := filepath.Base(header.Filename)
	dst := filepath.Join(csvDir, filename)
	dstFile, err := os.Create(dst)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save file"})
		return
	}
	defer dstFile.Close()

	if _, err := io.Copy(dstFile, file); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to write file"})
		return
	}

	slog.Info("CSV上传成功", "instance", h.instID, "filename", filename)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success":  true,
		"filename": filename,
		"path":     "csv/" + h.instID + "/" + filename,
	})
}

func (h *DetailHandler) handleListCSVFiles(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	seen := make(map[string]bool)
	var files []map[string]interface{}

	sharedDir := filepath.Join(h.cfgDir, "csv")
	instDir := filepath.Join(h.cfgDir, "csv", h.instID)

	// Read shared directory first (files visible to all instances)
	if entries, err := os.ReadDir(sharedDir); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".csv") {
				continue
			}
			info, _ := e.Info()
			files = append(files, map[string]interface{}{
				"name":    e.Name(),
				"size":    info.Size(),
				"modtime": info.ModTime().Format("2006-01-02T15:04:05Z"),
				"shared":  true,
			})
			seen[e.Name()] = true
		}
	}

	// Read instance-specific directory
	if entries, err := os.ReadDir(instDir); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".csv") {
				continue
			}
			if seen[e.Name()] {
				continue
			}
			info, _ := e.Info()
			files = append(files, map[string]interface{}{
				"name":    e.Name(),
				"size":    info.Size(),
				"modtime": info.ModTime().Format("2006-01-02T15:04:05Z"),
				"shared":  false,
			})
		}
	}

	// Sort by modtime descending (newest first)
	sort.Slice(files, func(i, j int) bool {
		ti, _ := files[i]["modtime"].(string)
		tj, _ := files[j]["modtime"].(string)
		return ti > tj
	})

	writeJSON(w, http.StatusOK, map[string]interface{}{"files": files})
}

type csvReplayMapping struct {
	Column int    `json:"column"`
	IOA    uint32 `json:"ioa"`
}

type configCSVReplayReq struct {
	CSVFile    string             `json:"csv_file"`
	TimeFormat string             `json:"time_format"`
	TimeUnit   string             `json:"time_unit"`
	CSVLoop    *bool              `json:"csv_loop"`
	Loop       *bool              `json:"loop"`
	Mappings   []csvReplayMapping `json:"mappings"`
}

func (h *DetailHandler) handleConfigCSVReplay(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var req configCSVReplayReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}

	if req.CSVFile == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "csv_file is required"})
		return
	}
	if len(req.Mappings) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "mappings is required"})
		return
	}
	if len(req.Mappings) > 10 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "max 10 mappings allowed"})
		return
	}

	timeFmt := req.TimeFormat
	if timeFmt == "" {
		timeFmt = "relative"
	}
	timeUnit := req.TimeUnit
	if timeUnit == "" {
		timeUnit = "ms"
	}

	type result struct {
		IOA     uint32 `json:"ioa"`
		Success bool   `json:"success"`
		Error   string `json:"error,omitempty"`
	}
	results := make([]result, 0, len(req.Mappings))
	succeeded := 0

	for _, m := range req.Mappings {
		if _, ok := h.store.Get(m.IOA); !ok {
			results = append(results, result{IOA: m.IOA, Success: false, Error: "point not found"})
			continue
		}

		colMap := map[int]uint32{m.Column: m.IOA}
		colMapJSON, _ := json.Marshal(colMap)

		loop := req.CSVLoop
		if loop == nil {
			loop = req.Loop
		}
		cfg := &model.AutoChangeConfig{
			PointIOA: m.IOA,
			Strategy: model.StrategyCSV,
			Enabled:  true,
			Params: model.StrategyParams{
				CSVFileName:  req.CSVFile,
				TimeFormat:   timeFmt,
				TimeUnit:     timeUnit,
				CSVColumnMap: string(colMapJSON),
				CSVLoop:      loop,
			},
			UpdatedAt: time.Now(),
		}

		if err := h.engine.StartOrUpdate(cfg); err != nil {
			results = append(results, result{IOA: m.IOA, Success: false, Error: err.Error()})
			continue
		}
		succeeded++
		results = append(results, result{IOA: m.IOA, Success: true})
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success":   true,
		"total":     len(req.Mappings),
		"succeeded": succeeded,
		"failed":    len(req.Mappings) - succeeded,
		"results":   results,
	})
}

func (h *DetailHandler) handleReadCSVHeaders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	// Path: /api/v1/instances/{id}/csv-content/{filename}
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/instances/")
	parts := strings.Split(path, "/")
	if len(parts) < 3 || parts[2] == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing filename"})
		return
	}
	filename := filepath.Base(parts[2])

	// Try instance directory first, then shared
	csvPath := filepath.Join(h.cfgDir, "csv", h.instID, filename)
	if _, err := os.Stat(csvPath); os.IsNotExist(err) {
		csvPath = filepath.Join(h.cfgDir, "csv", filename)
	}
	if _, err := os.Stat(csvPath); os.IsNotExist(err) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "CSV file not found"})
		return
	}

	data, err := os.ReadFile(csvPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to read CSV"})
		return
	}

	// Return first 100 lines max (header + data sample)
	lines := strings.SplitN(string(data), "\n", 102)
	if len(lines) > 101 {
		lines = lines[:101]
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"filename": filename,
		"content":  strings.Join(lines, "\n"),
	})
}

func pointToSnapshot(p *config.Point) model.PointSnapshot {
	return model.PointSnapshot{
		IOA:       p.IOA,
		Name:      p.Name,
		PointType: string(p.PointType),
		Value:     p.Value,
		BoolValue: p.BoolValue,
		IntValue:  p.IntValue,
		UpdatedAt: p.Timestamp,
		QDS: model.QualityDescriptor{
			Invalid:     p.QDS.Invalid,
			NotTopical:  p.QDS.NotTopical,
			Substituted: p.QDS.Substituted,
			Overflow:    p.QDS.Overflow,
			Blocked:     p.QDS.Blocked,
		},
		Unit: "",

		FunctionCode:    p.FunctionCode,
		RegisterAddress: p.RegisterAddress,
		ByteOrder:       p.ByteOrder,
	}
}

func formatPointValueStr(p *config.Point) string {
	switch p.PointType {
	case config.TypeAI, config.TypeAO:
		return strconv.FormatFloat(p.Value, 'f', 2, 64)
	case config.TypeDI, config.TypeDO:
		if p.BoolValue {
			return "1"
		}
		return "0"
	case config.TypePI:
		return strconv.Itoa(int(p.IntValue))
	default:
		return ""
	}
}

func strategyToCode(s model.StrategyType) string {
	m := map[model.StrategyType]string{
		model.StrategyIncrement:     "1",
		model.StrategyRandom:        "2",
		model.StrategyCSV:           "3",
		model.StrategyMax:           "4",
		model.StrategyMin:           "5",
		model.StrategySOC:           "6",
		model.StrategyEnergy:        "7",
		model.StrategyAOFollow:      "8",
		model.StrategyAPIUpdate:     "9",
		model.StrategyManual:        "10",
		model.StrategyCustomFormula: "11",
		model.StrategyTimestamp:     "12",
	}
	return m[s]
}

func floatToStr(v float64) string {
	if v == float64(int64(v)) {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func paramsToABCDEFG(strategy model.StrategyType, p *model.StrategyParams) (a, b, c, d, e, f, g string) {
	switch strategy {
	case model.StrategyIncrement:
		return floatToStr(p.StartValue), floatToStr(p.Step),
			strconv.Itoa(p.PeriodMs), floatToStr(p.MaxValue), "", "", ""
	case model.StrategyRandom:
		return floatToStr(p.MinValue), floatToStr(p.MaxValueR),
			strconv.Itoa(p.PeriodMs), strconv.Itoa(p.DecimalPlaces), "", "", ""
	case model.StrategyMax, model.StrategyMin:
		return p.ParaA, p.ParaB, "", "", "", "", ""
	case model.StrategySOC:
		return floatToStr(p.InitSOC), floatToStr(p.RatedCap),
			strconv.FormatUint(uint64(p.PowerIOA), 10), strconv.Itoa(p.IntegralMs), "", "", ""
	case model.StrategyEnergy:
		return floatToStr(p.InitEnergy), strconv.Itoa(p.StatType),
			strconv.FormatUint(uint64(p.EnergyPowerIOA), 10), strconv.Itoa(p.EnergyPeriodMs), "", "", ""
	case model.StrategyAOFollow:
		return strconv.FormatUint(uint64(p.FollowAOIOA), 10), "", "", "", "", "", ""
	case model.StrategyAPIUpdate:
		return floatToStr(p.APIInitValue), "", "", "", "", "", ""
	case model.StrategyCustomFormula:
		return p.CustomIOAs, p.CustomFormula, strconv.Itoa(p.PeriodMs), "", "", "", ""
	case model.StrategyTimestamp:
		return strconv.FormatUint(uint64(p.TimestampHighIOA), 10),
			strconv.FormatUint(uint64(p.TimestampLowIOA), 10),
			p.TimestampMode,
			p.TimestampFormat,
			strconv.Itoa(p.PeriodMs), "", ""
	}
	return "", "", "", "", "", "", ""
}

func parseFloatCol(s string) float64 {
	v, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return v
}

func parseIntCol(s string) int {
	v, _ := strconv.Atoi(strings.TrimSpace(s))
	return v
}

func parseUint32Col(s string) uint32 {
	v, _ := strconv.ParseUint(strings.TrimSpace(s), 10, 32)
	return uint32(v)
}

func abcdefgToParams(strategy model.StrategyType, a, b, c, d, e, f, g string) model.StrategyParams {
	p := model.StrategyParams{}
	switch strategy {
	case model.StrategyIncrement:
		p.StartValue = parseFloatCol(a)
		p.Step = parseFloatCol(b)
		p.PeriodMs = parseIntCol(c)
		p.MaxValue = parseFloatCol(d)
	case model.StrategyRandom:
		p.MinValue = parseFloatCol(a)
		p.MaxValueR = parseFloatCol(b)
		p.PeriodMs = parseIntCol(c)
		p.DecimalPlaces = parseIntCol(d)
	case model.StrategyMax, model.StrategyMin:
		p.ParaA = strings.TrimSpace(a)
		p.ParaB = strings.TrimSpace(b)
	case model.StrategySOC:
		p.InitSOC = parseFloatCol(a)
		p.RatedCap = parseFloatCol(b)
		p.PowerIOA = parseUint32Col(c)
		p.IntegralMs = parseIntCol(d)
	case model.StrategyEnergy:
		p.InitEnergy = parseFloatCol(a)
		p.StatType = parseIntCol(b)
		p.EnergyPowerIOA = parseUint32Col(c)
		p.EnergyPeriodMs = parseIntCol(d)
	case model.StrategyAOFollow:
		p.FollowAOIOA = parseUint32Col(a)
	case model.StrategyAPIUpdate:
		p.APIInitValue = parseFloatCol(a)
	case model.StrategyCustomFormula:
		p.CustomIOAs = strings.TrimSpace(a)
		p.CustomFormula = strings.TrimSpace(b)
		p.PeriodMs = parseIntCol(c)
	case model.StrategyTimestamp:
		p.TimestampHighIOA = parseUint32Col(a)
		p.TimestampLowIOA = parseUint32Col(b)
		p.TimestampMode = strings.TrimSpace(c)
		p.TimestampFormat = strings.TrimSpace(d)
		p.PeriodMs = parseIntCol(e)
	}
	return p
}

func codeToStrategy(code string) model.StrategyType {
	switch strings.TrimSpace(code) {
	case "1":
		return model.StrategyIncrement
	case "2":
		return model.StrategyRandom
	case "3":
		return model.StrategyCSV
	case "4":
		return model.StrategyMax
	case "5":
		return model.StrategyMin
	case "6":
		return model.StrategySOC
	case "7":
		return model.StrategyEnergy
	case "8":
		return model.StrategyAOFollow
	case "9":
		return model.StrategyAPIUpdate
	case "10":
		return model.StrategyManual
	case "11":
		return model.StrategyCustomFormula
	case "12":
		return model.StrategyTimestamp
	}
	// Also match by name (case-insensitive)
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "increment":
		return model.StrategyIncrement
	case "random":
		return model.StrategyRandom
	case "csv":
		return model.StrategyCSV
	case "max":
		return model.StrategyMax
	case "min":
		return model.StrategyMin
	case "soc":
		return model.StrategySOC
	case "energy":
		return model.StrategyEnergy
	case "aofollow":
		return model.StrategyAOFollow
	case "apiupdate":
		return model.StrategyAPIUpdate
	case "manual":
		return model.StrategyManual
	case "custom":
		return model.StrategyCustomFormula
	case "timestamp":
		return model.StrategyTimestamp
	}
	return ""
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if m, ok := v.(map[string]string); ok {
		if msg, exists := m["error"]; exists {
			json.NewEncoder(w).Encode(apierrors.Response{
				Error: apierrors.APIError{
					Code:    apierrors.CodeFromMessage(msg),
					Message: msg,
				},
			})
			return
		}
	}
	json.NewEncoder(w).Encode(v)
}

// Public wrappers for external routing (called from main.go management server)
func (h *DetailHandler) HandlePoints(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.listSnapshots(w, r)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (h *DetailHandler) HandleGetSnapshot(w http.ResponseWriter, ioa uint32) {
	h.getSnapshot(w, ioa)
}

func (h *DetailHandler) HandleSetValue(w http.ResponseWriter, r *http.Request, ioa uint32) {
	h.setValue(w, r, ioa)
}

func (h *DetailHandler) HandleExportCSV(w http.ResponseWriter, r *http.Request) {
	h.exportCSV(w, r)
}

func (h *DetailHandler) HandleUploadCSV(w http.ResponseWriter, r *http.Request) {
	h.handleUploadCSV(w, r)
}

func (h *DetailHandler) HandleAutoChangeConfig(w http.ResponseWriter, r *http.Request, parts []string) {
	defer h.recoverPanic(w)
	h.handleAutoChangeConfig(w, r, parts)
}

func (h *DetailHandler) HandleBatchSetValue(w http.ResponseWriter, r *http.Request) {
	defer h.recoverPanic(w)
	h.batchSetValue(w, r)
}

func (h *DetailHandler) HandleBatchRead(w http.ResponseWriter, r *http.Request) {
	defer h.recoverPanic(w)
	h.handleBatchRead(w, r)
}

func (h *DetailHandler) HandleListCSVFiles(w http.ResponseWriter, r *http.Request) {
	defer h.recoverPanic(w)
	h.handleListCSVFiles(w, r)
}

func (h *DetailHandler) HandleReadCSVHeaders(w http.ResponseWriter, r *http.Request) {
	defer h.recoverPanic(w)
	h.handleReadCSVHeaders(w, r)
}

func (h *DetailHandler) HandleConfigCSVReplay(w http.ResponseWriter, r *http.Request) {
	defer h.recoverPanic(w)
	h.handleConfigCSVReplay(w, r)
}

func (h *DetailHandler) recoverPanic(w http.ResponseWriter) {
	if rec := recover(); rec != nil {
		slog.Error("panic recovered in detail handler", "instance", h.instID, "recover", rec)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal server error"})
	}
}

// ─── Batch CSV Replay ───

type batchReplayReq struct {
	CSVFiles           []string           `json:"csv_files"`
	Sequential         bool               `json:"sequential"`
	AutoCleanup        bool               `json:"auto_cleanup"`
	PauseBetweenFilesS int                `json:"pause_between_files_s"`
	Mappings           []csvReplayMapping `json:"mappings"`
	OnError            string             `json:"on_error"`
	Loop               bool               `json:"loop"`
}

type batchState struct {
	mu           sync.Mutex
	ID           string                 `json:"batch_id"`
	Status       string                 `json:"status"`
	Total        int                    `json:"total"`
	Completed    int                    `json:"completed"`
	Failed       int                    `json:"failed"`
	FileResults  map[string]*fileResult `json:"per_file_results"`
	CSVFiles     []string               `json:"-"`
	Mappings     []csvReplayMapping     `json:"-"`
	PauseBetween int                    `json:"-"`
	AutoCleanup  bool                   `json:"-"`
	OnError      string                 `json:"-"`
	cancel       chan struct{}
}

type fileResult struct {
	Status  string                 `json:"status"`
	Metrics map[string]interface{} `json:"metrics_snapshot,omitempty"`
	Error   string                 `json:"error,omitempty"`
}

var (
	batchStates   = make(map[string]*batchState)
	batchStatesMu sync.Mutex
	batchIDSeq    int64
)

func (h *DetailHandler) HandleBatchReplay(w http.ResponseWriter, r *http.Request) {
	defer h.recoverPanic(w)
	if r.Method == http.MethodGet {
		h.handleBatchProgress(w, r)
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var req batchReplayReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}
	if len(req.CSVFiles) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "csv_files is required"})
		return
	}
	if len(req.Mappings) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "mappings is required"})
		return
	}
	if req.OnError == "" {
		req.OnError = "continue"
	}

	batchID := fmt.Sprintf("batch_%s_%d", h.instID[:8], atomic.AddInt64(&batchIDSeq, 1))

	bs := &batchState{
		ID: batchID, Status: "running", Total: len(req.CSVFiles),
		CSVFiles: req.CSVFiles, Mappings: req.Mappings,
		PauseBetween: req.PauseBetweenFilesS, AutoCleanup: req.AutoCleanup,
		OnError: req.OnError, cancel: make(chan struct{}),
		FileResults: make(map[string]*fileResult),
	}
	for _, f := range req.CSVFiles {
		bs.FileResults[f] = &fileResult{Status: "pending"}
	}

	batchStatesMu.Lock()
	batchStates[batchID] = bs
	batchStatesMu.Unlock()

	go h.runBatchReplay(bs)

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"batch_id": batchID, "status": "running",
		"total": bs.Total, "completed": 0, "failed": 0,
	})
}

func (h *DetailHandler) handleBatchProgress(w http.ResponseWriter, r *http.Request) {
	batchID := strings.TrimPrefix(r.URL.Path, "/api/v1/instances/"+h.instID+"/batch-replay/")
	batchStatesMu.Lock()
	bs, ok := batchStates[batchID]
	batchStatesMu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "batch not found"})
		return
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	writeJSON(w, http.StatusOK, bs)
}

func (h *DetailHandler) runBatchReplay(bs *batchState) {
	defer func() {
		bs.mu.Lock()
		if bs.Status == "running" {
			bs.Status = "done"
		}
		bs.mu.Unlock()
	}()

	for _, csvFile := range bs.CSVFiles {
		select {
		case <-bs.cancel:
			return
		default:
		}

		bs.mu.Lock()
		if fr, ok := bs.FileResults[csvFile]; ok {
			fr.Status = "running"
		}
		bs.mu.Unlock()

		// Auto cleanup: delete old auto-change configs for mapped IOAs
		if bs.AutoCleanup {
			for _, m := range bs.Mappings {
				if h.engine != nil {
					h.engine.Remove(m.IOA)
				}
			}
			time.Sleep(2 * time.Second)
		}

		err := h.playOneCSVFile(csvFile, bs.Mappings)
		bs.mu.Lock()
		if err != nil {
			bs.Failed++
			bs.FileResults[csvFile].Status = "failed"
			bs.FileResults[csvFile].Error = err.Error()
			if bs.OnError == "stop" {
				bs.Status = "failed"
				bs.mu.Unlock()
				return
			}
		} else {
			bs.Completed++
			bs.FileResults[csvFile].Status = "done"
			bs.FileResults[csvFile].Metrics = h.collectMetrics()
		}
		bs.mu.Unlock()

		if bs.PauseBetween > 0 {
			select {
			case <-bs.cancel:
				return
			case <-time.After(time.Duration(bs.PauseBetween) * time.Second):
			}
		}
	}
}

func (h *DetailHandler) playOneCSVFile(fileName string, mappings []csvReplayMapping) error {
	if h.engine == nil {
		return fmt.Errorf("engine not available")
	}
	for _, m := range mappings {
		if _, ok := h.store.Get(m.IOA); !ok {
			continue
		}
		colMap := map[int]uint32{m.Column: m.IOA}
		colMapJSON, _ := json.Marshal(colMap)
		cfg := &model.AutoChangeConfig{
			PointIOA: m.IOA, Strategy: model.StrategyCSV, Enabled: true,
			Params: model.StrategyParams{
				CSVFileName:  fileName,
				TimeFormat:   "relative",
				TimeUnit:     "ms",
				CSVColumnMap: string(colMapJSON),
			},
		}
		if err := h.engine.StartOrUpdate(cfg); err != nil {
			return fmt.Errorf("IOA %d: %w", m.IOA, err)
		}
	}
	return nil
}

// ─── Metrics ───

func (h *DetailHandler) HandleMetrics(w http.ResponseWriter, r *http.Request) {
	defer h.recoverPanic(w)

	pEDC := 0.0
	count := 0
	cmd := 0.0
	pulseStatus := "INACTIVE"

	if h.store != nil {
		if p, ok := h.store.Get(16385); ok {
			pEDC = p.Value
		}
		if p, ok := h.store.Get(16386); ok {
			count = int(p.Value)
		}
		if p, ok := h.store.Get(16387); ok {
			cmd = p.Value
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"p_edc":        pEDC,
		"count":        count,
		"cmd":          cmd,
		"pulse_status": pulseStatus,
	})
}

func (h *DetailHandler) collectMetrics() map[string]interface{} {
	pEDC := 0.0
	count := 0
	cmd := 0.0
	pulseStatus := "IDLE_PERIOD"
	if h.store != nil {
		if p, ok := h.store.Get(16385); ok {
			pEDC = p.Value
		}
		if p, ok := h.store.Get(16386); ok {
			count = int(p.Value)
		}
		if p, ok := h.store.Get(16387); ok {
			cmd = p.Value
		}
	}
	return map[string]interface{}{"p_edc": pEDC, "count": count, "cmd": cmd, "pulse_status": pulseStatus}
}
