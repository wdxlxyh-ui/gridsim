package detail

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gridsim/internal/model"
	"gridsim/pkg/config"
	"gridsim/pkg/library"
)

// apiHarness is a detail handler with one AI point (IOA 1), backed by temp files.
func newAPIHarness(t *testing.T) (*DetailHandler, *Engine) {
	t.Helper()
	dir := t.TempDir()
	store := library.NewStore([]*config.Point{{
		IOA: 1, Name: "EnOS测点", ValueType: config.VTFloat, PointType: config.TypeAI, Efficient: 1,
	}})
	acStore := NewAutoChangeStore(dir)
	engine := NewEngine("test", store, &mockPublisher{}, acStore, dir, nil)
	t.Cleanup(engine.StopAll)
	return NewDetailHandler("test", store, engine, dir), engine
}

func callAutoChange(t *testing.T, h *DetailHandler, method string, parts []string, body string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(method, "/api/v1/instances/test/points/auto-change/1", strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.HandleAutoChangeConfig(rec, req, parts)
	return rec.Code, rec.Body.String()
}

func TestSaveEnOSStrategyRejectsIncompleteParams(t *testing.T) {
	h, engine := newAPIHarness(t)
	code, body := callAutoChange(t, h, http.MethodPut, []string{"auto-change", "1"},
		`{"strategy":"enos_replay","enabled":true,"params":{}}`)
	if code != http.StatusBadRequest || !strings.Contains(body, "请选择 EnOS 项目和测点") {
		t.Fatalf("status %d body %s", code, body)
	}
	if _, ok := engine.GetConfig(1); ok {
		t.Fatal("invalid strategy must not be stored")
	}
}

func TestSaveEnOSStrategyRejectsBadHistoryRange(t *testing.T) {
	h, _ := newAPIHarness(t)
	code, body := callAutoChange(t, h, http.MethodPut, []string{"auto-change", "1"},
		`{"strategy":"enos_replay","enabled":true,"params":{
			"enos_project_id":"proj","enos_point_ref":"pt","enos_mode":"history",
			"enos_start_time":"2026-12-13 02:00:00","enos_end_time":"2026-12-13 01:00:00"}}`)
	if code != http.StatusBadRequest || !strings.Contains(body, "必须晚于开始时间") {
		t.Fatalf("status %d body %s", code, body)
	}
}

func TestSaveEnOSStrategyStoresNormalizedParams(t *testing.T) {
	h, engine := newAPIHarness(t)
	code, body := callAutoChange(t, h, http.MethodPut, []string{"auto-change", "1"},
		`{"strategy":"enos_replay","enabled":false,"params":{
			"enos_project_id":"proj","enos_point_ref":"pt","enos_mode":"history",
			"enos_start_time":"2026-12-13 00:00:00","enos_end_time":"2026-12-13 01:00:00",
			"enos_init_value":5}}`)
	if code != http.StatusOK {
		t.Fatalf("status %d body %s", code, body)
	}
	cfg, ok := engine.GetConfig(1)
	if !ok {
		t.Fatal("config not stored")
	}
	if cfg.Params.EnOSProjectID != "proj" || cfg.Params.EnOSPointRef != "pt" || cfg.Params.EnOSMode != "history" {
		t.Fatalf("project params not stored: %+v", cfg.Params)
	}
	if cfg.Params.EnOSBufferMinutes != 30 || cfg.Params.EnOSReplaySpeed != 1 || cfg.Params.PeriodMs != 1000 {
		t.Fatalf("defaults not applied on save: %+v", cfg.Params)
	}
	if cfg.Params.EnOSInitValue != 5 {
		t.Fatalf("init value = %v", cfg.Params.EnOSInitValue)
	}
}

func TestBatchSaveRejectsInvalidEnOSParams(t *testing.T) {
	h, engine := newAPIHarness(t)
	payload := map[string]interface{}{
		"ioas": []uint32{1},
		"config": map[string]interface{}{
			"strategy": "enos_replay",
			"enabled":  true,
			"params":   map[string]interface{}{"enos_project_id": "proj", "enos_point_ref": "pt", "enos_replay_speed": 50},
		},
	}
	raw, _ := json.Marshal(payload)
	code, body := callAutoChange(t, h, http.MethodPut, []string{"auto-change", "batch"}, string(raw))
	if code != http.StatusBadRequest || !strings.Contains(body, "0.1 到 10") {
		t.Fatalf("batch: status %d body %s", code, body)
	}
	if _, ok := engine.GetConfig(1); ok {
		t.Fatal("batch must not store invalid config")
	}
}

func TestBatchSaveAppliesDefaultsToEveryPoint(t *testing.T) {
	h, engine := newAPIHarness(t)
	payload := map[string]interface{}{
		"ioas": []uint32{1},
		"config": map[string]interface{}{
			"strategy": "enos_replay",
			"enabled":  false,
			"params":   map[string]interface{}{"enos_project_id": "proj", "enos_point_ref": "pt"},
		},
	}
	raw, _ := json.Marshal(payload)
	code, body := callAutoChange(t, h, http.MethodPut, []string{"auto-change", "batch"}, string(raw))
	if code != http.StatusOK {
		t.Fatalf("batch: status %d body %s", code, body)
	}
	cfg, ok := engine.GetConfig(1)
	if !ok || cfg.Params.PeriodMs != 1000 || cfg.Params.EnOSMode != "realtime" {
		t.Fatalf("batch defaults: ok=%v cfg=%+v", ok, cfg)
	}
}

// Guard against a silent break of the strategy type used by the API.
func TestEnOSStrategyTypeIsStable(t *testing.T) {
	if model.StrategyEnOSReplay != "enos_replay" {
		t.Fatalf("strategy type changed: %s", model.StrategyEnOSReplay)
	}
}
