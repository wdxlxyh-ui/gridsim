package detail

import (
	"errors"
	"strings"
	"testing"
	"time"

	"gridsim/internal/model"
	"gridsim/pkg/config"
	"gridsim/pkg/enos"
	"gridsim/pkg/library"
)

// fakeReader is a scripted feed. covered and value decide what the strategy sees.
type fakeReader struct {
	covered func(tMs int64) bool
	value   func(tMs int64) (float64, bool)
	lookups []int64
}

func (r *fakeReader) Lookup(tMs int64) (float64, bool) {
	r.lookups = append(r.lookups, tMs)
	if r.value == nil {
		return 0, false
	}
	return r.value(tMs)
}

func (r *fakeReader) Covered(tMs int64) bool {
	if r.covered == nil {
		return true
	}
	return r.covered(tMs)
}

type fakeSource struct {
	reader   *fakeReader
	acquires []enos.Request
	err      error
	points   map[string][2]string // "asset|point" -> projectID, pointRef
}

func (s *fakeSource) Acquire(req enos.Request) (enos.FeedReader, error) {
	s.acquires = append(s.acquires, req)
	if s.err != nil {
		return nil, s.err
	}
	return s.reader, nil
}

func (s *fakeSource) FindPoint(assetID, pointID string) (string, string, bool) {
	v, ok := s.points[assetID+"|"+pointID]
	return v[0], v[1], ok
}

// enosHarness wires a strategy runner to a store with one AI point (IOA 1) and a fake source.
type enosHarness struct {
	runner *strategyRunner
	store  *library.Store
	pub    *mockPublisher
	src    *fakeSource
	clock  time.Time
}

func newEnOSHarness(t *testing.T, reader *fakeReader) *enosHarness {
	t.Helper()
	store := library.NewStore([]*config.Point{{
		IOA: 1, Name: "EnOS测点", ValueType: config.VTFloat, PointType: config.TypeAI, Efficient: 1,
	}})
	return newEnOSHarnessWithStore(t, reader, store)
}

func newEnOSHarnessWithStore(t *testing.T, reader *fakeReader, store *library.Store) *enosHarness {
	t.Helper()
	pub := &mockPublisher{}
	h := &enosHarness{
		runner: newStrategyRunner(store, pub, t.TempDir(), "inst-1", nil),
		store:  store,
		pub:    pub,
		src:    &fakeSource{reader: reader, points: map[string][2]string{"A1|P1": {"proj-1", "pt-1"}}},
		clock:  time.Date(2026, 12, 13, 12, 0, 0, 0, enos.CST),
	}
	prevSource, prevNow := GlobalEnOSSource, enosNow
	GlobalEnOSSource = h.src
	enosNow = func() time.Time { return h.clock }
	t.Cleanup(func() {
		GlobalEnOSSource = prevSource
		enosNow = prevNow
	})
	return h
}

func (h *enosHarness) value() float64 {
	p, _ := h.store.Get(1)
	return p.Value
}

func realtimeCfg(extra func(p *model.StrategyParams)) *model.AutoChangeConfig {
	p := model.StrategyParams{
		EnOSProjectID: "proj-1",
		EnOSPointRef:  "pt-1",
		EnOSInitValue: -1,
	}
	if extra != nil {
		extra(&p)
	}
	return &model.AutoChangeConfig{PointIOA: 1, Strategy: model.StrategyEnOSReplay, Enabled: true, Params: p}
}

func historyCfg(speed float64) *model.AutoChangeConfig {
	return &model.AutoChangeConfig{PointIOA: 1, Strategy: model.StrategyEnOSReplay, Enabled: true, Params: model.StrategyParams{
		EnOSProjectID:     "proj-1",
		EnOSPointRef:      "pt-1",
		EnOSMode:          "history",
		EnOSStartTime:     "2026-12-13 00:00:00",
		EnOSEndTime:       "2026-12-13 00:10:00",
		EnOSReplaySpeed:   speed,
		EnOSBufferMinutes: 30,
		EnOSInitValue:     0,
	}}
}

// ---- parameter validation -------------------------------------------------------------

func TestNormalizeEnOSParamsDefaultsToRealtime(t *testing.T) {
	p := model.StrategyParams{EnOSProjectID: "proj", EnOSPointRef: "pt"}
	if err := NormalizeEnOSParams(&p); err != nil {
		t.Fatal(err)
	}
	if p.EnOSMode != "realtime" {
		t.Fatalf("mode = %q, want realtime", p.EnOSMode)
	}
	if p.PeriodMs != 1000 {
		t.Fatalf("period = %d, want 1000 ms default for EnOS", p.PeriodMs)
	}
	if p.EnOSReplaySpeed != 1 {
		t.Fatalf("speed default = %v, want 1", p.EnOSReplaySpeed)
	}
}

func TestNormalizeEnOSParamsRejectsBadInput(t *testing.T) {
	base := func() model.StrategyParams {
		return model.StrategyParams{EnOSProjectID: "proj", EnOSPointRef: "pt", EnOSMode: "history",
			EnOSStartTime: "2026-12-13 00:00:00", EnOSEndTime: "2026-12-13 01:00:00", EnOSBufferMinutes: 30}
	}
	cases := []struct {
		name   string
		mutate func(p *model.StrategyParams)
		want   string
	}{
		{"no project or point", func(p *model.StrategyParams) { *p = model.StrategyParams{} }, "请选择 EnOS 项目和测点"},
		{"project without point", func(p *model.StrategyParams) { p.EnOSPointRef = "" }, "请选择 EnOS 测点"},
		{"legacy asset without point", func(p *model.StrategyParams) {
			*p = model.StrategyParams{EnOSMode: "realtime", EnOSAssetID: "A1"}
		}, "同时填写资产 ID 和测点 ID"},
		{"unknown mode", func(p *model.StrategyParams) { p.EnOSMode = "fast" }, "回放模式无效"},
		{"speed too low", func(p *model.StrategyParams) { p.EnOSReplaySpeed = 0.05 }, "0.1 到 10"},
		{"speed too high", func(p *model.StrategyParams) { p.EnOSReplaySpeed = 11 }, "0.1 到 10"},
		{"bad start format", func(p *model.StrategyParams) { p.EnOSStartTime = "2026/12/13" }, "回放开始时间无效"},
		{"missing end", func(p *model.StrategyParams) { p.EnOSEndTime = "" }, "回放结束时间无效"},
		{"end not after start", func(p *model.StrategyParams) { p.EnOSEndTime = "2026-12-13 00:00:00" }, "必须晚于开始时间"},
		{"range too long", func(p *model.StrategyParams) { p.EnOSEndTime = "2028-12-13 00:00:00" }, "不能超过 366 天"},
		{"buffer too large", func(p *model.StrategyParams) { p.EnOSBufferMinutes = 1441 }, "1 到 1440"},
		{"buffer negative", func(p *model.StrategyParams) { p.EnOSBufferMinutes = -5 }, "1 到 1440"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := base()
			tc.mutate(&p)
			err := NormalizeEnOSParams(&p)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want containing %q", err, tc.want)
			}
		})
	}
}

func TestNormalizeEnOSParamsHistoryDefaults(t *testing.T) {
	p := model.StrategyParams{EnOSProjectID: "proj", EnOSPointRef: "pt", EnOSMode: "history",
		EnOSStartTime: "2026-12-13 00:00:00", EnOSEndTime: "2026-12-13 01:00:00"}
	if err := NormalizeEnOSParams(&p); err != nil {
		t.Fatal(err)
	}
	if p.EnOSBufferMinutes != 30 || p.EnOSReplaySpeed != 1 {
		t.Fatalf("defaults: buffer=%d speed=%v", p.EnOSBufferMinutes, p.EnOSReplaySpeed)
	}
}

func TestNormalizeAcceptsLegacyPair(t *testing.T) {
	p := model.StrategyParams{EnOSAssetID: "A1", EnOSPointID: "P1"}
	if err := NormalizeEnOSParams(&p); err != nil {
		t.Fatalf("legacy params must still be accepted: %v", err)
	}
}

// ---- realtime mode --------------------------------------------------------------------

func TestRealtimeReadsValueAtNowMinusLag(t *testing.T) {
	r := &fakeReader{value: func(int64) (float64, bool) { return 7.5, true }}
	h := newEnOSHarness(t, r)
	h.runner.doEnOSReplay(realtimeCfg(nil), &strategyState{})

	if len(r.lookups) != 1 {
		t.Fatalf("lookups = %d, want 1", len(r.lookups))
	}
	want := h.clock.Add(-enos.RealtimeLag).UnixMilli()
	if r.lookups[0] != want {
		t.Fatalf("lookup time = %d, want now - RealtimeLag = %d", r.lookups[0], want)
	}
	if h.value() != 7.5 {
		t.Fatalf("point value = %v, want 7.5", h.value())
	}
	if len(h.src.acquires) != 1 || h.src.acquires[0].Mode != enos.ModeRealtime || h.src.acquires[0].Owner != "" {
		t.Fatalf("acquire request = %+v", h.src.acquires)
	}
	if h.src.acquires[0].ProjectID != "proj-1" || h.src.acquires[0].PointID != "pt-1" {
		t.Fatalf("project/point not passed: %+v", h.src.acquires[0])
	}
}

func TestRealtimeWritesOnlyChanges(t *testing.T) {
	current := 1.0
	r := &fakeReader{value: func(int64) (float64, bool) { return current, true }}
	h := newEnOSHarness(t, r)
	st := &strategyState{}
	cfg := realtimeCfg(nil)

	h.runner.doEnOSReplay(cfg, st)
	h.runner.doEnOSReplay(cfg, st)
	if n := len(h.pub.published); n != 1 {
		t.Fatalf("publishes for unchanged value = %d, want 1", n)
	}
	current = 2.0
	h.runner.doEnOSReplay(cfg, st)
	if n := len(h.pub.published); n != 2 || h.value() != 2 {
		t.Fatalf("after change: publishes=%d value=%v", n, h.value())
	}
}

func TestInitValueAppliedUntilEnOSDataArrives(t *testing.T) {
	r := &fakeReader{covered: func(int64) bool { return false }}
	h := newEnOSHarness(t, r)
	st := &strategyState{}
	cfg := realtimeCfg(nil) // init value -1

	h.runner.doEnOSReplay(cfg, st)
	if h.value() != -1 {
		t.Fatalf("initial value = %v, want -1 (EnOS data not loaded yet)", h.value())
	}
	h.runner.doEnOSReplay(cfg, st)
	if n := len(h.pub.published); n != 1 {
		t.Fatalf("init value must be written once, publishes = %d", n)
	}
}

func TestRealtimeHoldsLastValueWhenFeedIsStale(t *testing.T) {
	covered := true
	r := &fakeReader{
		covered: func(int64) bool { return covered },
		value:   func(int64) (float64, bool) { return 42, true },
	}
	h := newEnOSHarness(t, r)
	st := &strategyState{}
	cfg := realtimeCfg(nil)

	h.runner.doEnOSReplay(cfg, st)
	if h.value() != 42 {
		t.Fatalf("value = %v", h.value())
	}
	covered = false
	r.value = func(int64) (float64, bool) { return 99, true }
	h.runner.doEnOSReplay(cfg, st)
	if h.value() != 42 {
		t.Fatalf("stale feed must hold the last value, got %v", h.value())
	}
}

func TestRealtimeSpeedIsIgnored(t *testing.T) {
	r := &fakeReader{value: func(int64) (float64, bool) { return 3, true }}
	h := newEnOSHarness(t, r)
	st := &strategyState{}
	cfg := realtimeCfg(func(p *model.StrategyParams) { p.EnOSReplaySpeed = 10 })
	h.runner.doEnOSReplay(cfg, st)
	want := h.clock.Add(-enos.RealtimeLag).UnixMilli()
	if r.lookups[0] != want {
		t.Fatal("realtime mode must follow the wall clock, whatever the speed")
	}
}

// ---- history mode ---------------------------------------------------------------------

func TestHistoryClockAdvancesAtSpeed(t *testing.T) {
	r := &fakeReader{value: func(int64) (float64, bool) { return 1, true }}
	h := newEnOSHarness(t, r)
	st := &strategyState{}
	cfg := historyCfg(60) // 1 real second = 1 replay minute
	start := time.Date(2026, 12, 13, 0, 0, 0, 0, enos.CST).UnixMilli()

	h.runner.doEnOSReplay(cfg, st)
	if r.lookups[len(r.lookups)-1] != start {
		t.Fatalf("first tick at %d, want range start %d", r.lookups[len(r.lookups)-1], start)
	}
	h.clock = h.clock.Add(2 * time.Second)
	h.runner.doEnOSReplay(cfg, st)
	if got, want := r.lookups[len(r.lookups)-1], start+120_000; got != want {
		t.Fatalf("after 2 s at 60x, replay time = %d, want %d (2 min in)", got, want)
	}
	h.clock = h.clock.Add(500 * time.Millisecond)
	h.runner.doEnOSReplay(cfg, st)
	if got, want := r.lookups[len(r.lookups)-1], start+150_000; got != want {
		t.Fatalf("after 0.5 s more, replay time = %d, want %d", got, want)
	}
}

func TestHistoryRequestCarriesRangeAndOwner(t *testing.T) {
	r := &fakeReader{value: func(int64) (float64, bool) { return 1, true }}
	h := newEnOSHarness(t, r)
	h.runner.doEnOSReplay(historyCfg(1), &strategyState{})

	req := h.src.acquires[0]
	if req.Mode != enos.ModeHistory {
		t.Fatalf("mode = %q", req.Mode)
	}
	if req.StartMs != time.Date(2026, 12, 13, 0, 0, 0, 0, enos.CST).UnixMilli() ||
		req.EndMs != time.Date(2026, 12, 13, 0, 10, 0, 0, enos.CST).UnixMilli() {
		t.Fatalf("range = [%d, %d]", req.StartMs, req.EndMs)
	}
	if req.BufferMin != 30 {
		t.Fatalf("buffer = %d", req.BufferMin)
	}
	if req.Owner == "" || !strings.Contains(req.Owner, "inst-1#1#") {
		t.Fatalf("owner = %q, want instance and IOA prefix", req.Owner)
	}
}

func TestHistoryPausesWhenDataNotLoaded(t *testing.T) {
	// Data is loaded only up to 30 replay seconds.
	covered := func(tMs int64) bool {
		return tMs <= time.Date(2026, 12, 13, 0, 0, 30, 0, enos.CST).UnixMilli()
	}
	r := &fakeReader{covered: covered, value: func(int64) (float64, bool) { return 5, true }}
	h := newEnOSHarness(t, r)
	st := &strategyState{}
	cfg := historyCfg(1)
	start := time.Date(2026, 12, 13, 0, 0, 0, 0, enos.CST).UnixMilli()

	h.runner.doEnOSReplay(cfg, st)     // clock at start
	h.clock = h.clock.Add(time.Minute) // would reach +60 s, but only +30 s is loaded
	h.runner.doEnOSReplay(cfg, st)
	if got := r.lookups[len(r.lookups)-1]; got != start {
		t.Fatalf("clock moved to %d past loaded data, want paused at %d", got, start)
	}
	// Data arrives. The clock resumes from where it paused, not from the wall time lost.
	r.covered = func(int64) bool { return true }
	h.clock = h.clock.Add(10 * time.Second)
	h.runner.doEnOSReplay(cfg, st)
	if got, want := r.lookups[len(r.lookups)-1], start+10_000; got != want {
		t.Fatalf("resumed clock = %d, want %d", got, want)
	}
}

func TestHistoryFinishesAtRangeEnd(t *testing.T) {
	r := &fakeReader{value: func(int64) (float64, bool) { return 8, true }}
	h := newEnOSHarness(t, r)
	st := &strategyState{}
	cfg := historyCfg(1)
	h.runner.doEnOSReplay(cfg, st)

	h.clock = h.clock.Add(time.Hour) // far past the 10 min range
	h.runner.doEnOSReplay(cfg, st)
	end := time.Date(2026, 12, 13, 0, 10, 0, 0, enos.CST).UnixMilli()
	if got := r.lookups[len(r.lookups)-1]; got != end {
		t.Fatalf("clock = %d, want clamped to range end %d", got, end)
	}
	if !st.enos.finished {
		t.Fatal("run must be marked finished")
	}
	before := len(r.lookups)
	h.clock = h.clock.Add(time.Minute)
	h.runner.doEnOSReplay(cfg, st)
	if len(r.lookups) != before {
		t.Fatal("a finished run must stop reading EnOS data")
	}
}

func TestHistoryRunsHaveSeparateOwners(t *testing.T) {
	r := &fakeReader{value: func(int64) (float64, bool) { return 1, true }}
	h := newEnOSHarness(t, r)
	cfg := historyCfg(1)

	h.runner.doEnOSReplay(cfg, &strategyState{})
	h.clock = h.clock.Add(time.Second)
	h.runner.doEnOSReplay(cfg, &strategyState{})
	if len(h.src.acquires) != 2 || h.src.acquires[0].Owner == h.src.acquires[1].Owner {
		t.Fatalf("two runs must own separate feeds: %+v", h.src.acquires)
	}
}

// ---- source and lookup failures ---------------------------------------------------------

func TestMissingEnOSSourceAppliesInitValueOnly(t *testing.T) {
	r := &fakeReader{}
	h := newEnOSHarness(t, r)
	GlobalEnOSSource = nil
	cfg := realtimeCfg(func(p *model.StrategyParams) { p.EnOSInitValue = 3 })
	h.runner.doEnOSReplay(cfg, &strategyState{})
	if h.value() != 3 {
		t.Fatalf("value = %v, want init value 3", h.value())
	}
}

func TestLegacyAssetPointIsResolvedThroughProjects(t *testing.T) {
	r := &fakeReader{value: func(int64) (float64, bool) { return 2, true }}
	h := newEnOSHarness(t, r)
	cfg := &model.AutoChangeConfig{PointIOA: 1, Strategy: model.StrategyEnOSReplay, Enabled: true,
		Params: model.StrategyParams{EnOSAssetID: "A1", EnOSPointID: "P1"}}
	h.runner.doEnOSReplay(cfg, &strategyState{})
	if len(h.src.acquires) != 1 || h.src.acquires[0].ProjectID != "proj-1" || h.src.acquires[0].PointID != "pt-1" {
		t.Fatalf("legacy params must resolve to project point: %+v", h.src.acquires)
	}
	if h.value() != 2 {
		t.Fatalf("value = %v", h.value())
	}
}

func TestLegacyPointNotInAnyProjectWritesInitAndDoesNotRead(t *testing.T) {
	r := &fakeReader{value: func(int64) (float64, bool) { return 2, true }}
	h := newEnOSHarness(t, r)
	cfg := &model.AutoChangeConfig{PointIOA: 1, Strategy: model.StrategyEnOSReplay, Enabled: true,
		Params: model.StrategyParams{EnOSAssetID: "NOPE", EnOSPointID: "P9", EnOSInitValue: 4}}
	h.runner.doEnOSReplay(cfg, &strategyState{})
	if len(h.src.acquires) != 0 {
		t.Fatal("unresolved point must not acquire a feed")
	}
	if h.value() != 4 {
		t.Fatalf("value = %v, want init 4", h.value())
	}
}

func TestAcquireErrorAppliesInitValue(t *testing.T) {
	r := &fakeReader{}
	h := newEnOSHarness(t, r)
	h.src.err = errors.New("EnOS 项目不存在")
	cfg := realtimeCfg(func(p *model.StrategyParams) { p.EnOSInitValue = 6 })
	h.runner.doEnOSReplay(cfg, &strategyState{})
	if h.value() != 6 {
		t.Fatalf("value = %v, want init 6", h.value())
	}
}

func TestRunOnceDispatchesEnOSStrategy(t *testing.T) {
	r := &fakeReader{value: func(int64) (float64, bool) { return 11, true }}
	h := newEnOSHarness(t, r)
	h.runner.runOnce(realtimeCfg(nil), &strategyState{})
	if h.value() != 11 {
		t.Fatalf("runOnce did not reach the EnOS strategy: value = %v", h.value())
	}
}

func TestNormalizeEnOSParamsOutputMode(t *testing.T) {
	tests := []struct {
		name       string
		params     model.StrategyParams
		wantErr    bool
		wantMode   string
		wantTarget uint32
	}{
		{
			name:     "default_is_direct",
			params:   model.StrategyParams{EnOSProjectID: "p1", EnOSPointRef: "pt1"},
			wantErr:  false,
			wantMode: "direct",
		},
		{
			name:       "min_with_target",
			params:     model.StrategyParams{EnOSProjectID: "p1", EnOSPointRef: "pt1", EnOSOutputMode: "min_with_target", EnOSTargetIOA: 10001},
			wantErr:    false,
			wantMode:   "min_with_target",
			wantTarget: 10001,
		},
		{
			name:       "max_with_target",
			params:     model.StrategyParams{EnOSProjectID: "p1", EnOSPointRef: "pt1", EnOSOutputMode: "max_with_target", EnOSTargetIOA: 10002},
			wantErr:    false,
			wantMode:   "max_with_target",
			wantTarget: 10002,
		},
		{
			name:    "min_without_target",
			params:  model.StrategyParams{EnOSProjectID: "p1", EnOSPointRef: "pt1", EnOSOutputMode: "min_with_target"},
			wantErr: true,
		},
		{
			name:    "unknown_mode",
			params:  model.StrategyParams{EnOSProjectID: "p1", EnOSPointRef: "pt1", EnOSOutputMode: "unknown"},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := tt.params
			err := NormalizeEnOSParams(&p)
			if tt.wantErr {
				if err == nil {
					t.Fatal("want error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if p.EnOSOutputMode != tt.wantMode {
				t.Errorf("EnOSOutputMode = %q, want %q", p.EnOSOutputMode, tt.wantMode)
			}
			if p.EnOSTargetIOA != tt.wantTarget {
				t.Errorf("EnOSTargetIOA = %d, want %d", p.EnOSTargetIOA, tt.wantTarget)
			}
		})
	}
}

func TestEnOSOutputModeMinWithTarget(t *testing.T) {
	// EnOS 回放值 = 100, 目标测点值 = 80, 取小后 = 80
	r := &fakeReader{value: func(int64) (float64, bool) { return 100, true }}
	// 创建包含两个测点的 store
	store := library.NewStore([]*config.Point{
		{IOA: 1, Name: "EnOS测点", ValueType: config.VTFloat, PointType: config.TypeAI, Efficient: 1},
		{IOA: 20001, Name: "目标测点", ValueType: config.VTFloat, PointType: config.TypeAI, Efficient: 1},
	})
	store.SetValue(20001, 80) // 设置目标测点值为 80

	h := newEnOSHarnessWithStore(t, r, store)

	cfg := &model.AutoChangeConfig{PointIOA: 1, Strategy: model.StrategyEnOSReplay, Enabled: true,
		Params: model.StrategyParams{
			EnOSProjectID:     "proj-1",
			EnOSPointRef:      "pt-1",
			EnOSOutputMode:    "min_with_target",
			EnOSTargetIOA:     20001,
		}}
	h.runner.doEnOSReplay(cfg, &strategyState{})
	if h.value() != 80 {
		t.Fatalf("min(100, 80) = %v, want 80", h.value())
	}
}

func TestEnOSOutputModeMaxWithTarget(t *testing.T) {
	// EnOS 回放值 = 50, 目标测点值 = 80, 取大后 = 80
	r := &fakeReader{value: func(int64) (float64, bool) { return 50, true }}
	// 创建包含两个测点的 store
	store := library.NewStore([]*config.Point{
		{IOA: 1, Name: "EnOS测点", ValueType: config.VTFloat, PointType: config.TypeAI, Efficient: 1},
		{IOA: 20001, Name: "目标测点", ValueType: config.VTFloat, PointType: config.TypeAI, Efficient: 1},
	})
	store.SetValue(20001, 80) // 设置目标测点值为 80

	h := newEnOSHarnessWithStore(t, r, store)

	cfg := &model.AutoChangeConfig{PointIOA: 1, Strategy: model.StrategyEnOSReplay, Enabled: true,
		Params: model.StrategyParams{
			EnOSProjectID:     "proj-1",
			EnOSPointRef:      "pt-1",
			EnOSOutputMode:    "max_with_target",
			EnOSTargetIOA:     20001,
		}}
	h.runner.doEnOSReplay(cfg, &strategyState{})
	if h.value() != 80 {
		t.Fatalf("max(50, 80) = %v, want 80", h.value())
	}
}

func TestEnOSOutputModeDirectIgnoresTarget(t *testing.T) {
	// 直接模式忽略目标测点
	r := &fakeReader{value: func(int64) (float64, bool) { return 100, true }}
	h := newEnOSHarness(t, r)
	// 设置目标测点值为 50
	h.store.SetValue(20001, 50)

	cfg := &model.AutoChangeConfig{PointIOA: 1, Strategy: model.StrategyEnOSReplay, Enabled: true,
		Params: model.StrategyParams{
			EnOSProjectID:     "proj-1",
			EnOSPointRef:      "pt-1",
			EnOSOutputMode:    "direct",
			EnOSTargetIOA:     20001, // 应该被忽略
		}}
	h.runner.doEnOSReplay(cfg, &strategyState{})
	if h.value() != 100 {
		t.Fatalf("direct mode = %v, want 100", h.value())
	}
}

func TestEnOSOutputModeMinWithoutTargetValue(t *testing.T) {
	// 目标测点不存在时，使用回放值
	r := &fakeReader{value: func(int64) (float64, bool) { return 100, true }}
	h := newEnOSHarness(t, r)
	// 不设置目标测点

	cfg := &model.AutoChangeConfig{PointIOA: 1, Strategy: model.StrategyEnOSReplay, Enabled: true,
		Params: model.StrategyParams{
			EnOSProjectID:     "proj-1",
			EnOSPointRef:      "pt-1",
			EnOSOutputMode:    "min_with_target",
			EnOSTargetIOA:     99999, // 不存在的测点
		}}
	h.runner.doEnOSReplay(cfg, &strategyState{})
	if h.value() != 100 {
		t.Fatalf("missing target = %v, want 100 (fallback to enos value)", h.value())
	}
}
