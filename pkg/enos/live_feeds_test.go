package enos

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// TestLiveFeeds runs the real realtime and history feeds through the manager. It uses the same
// environment variables and skip rule as TestLiveEnOS.
func TestLiveFeeds(t *testing.T) {
	if os.Getenv("GRIDSIM_ENOS_LIVE") != "1" {
		t.Skip("set GRIDSIM_ENOS_LIVE=1 to run against the real EnOS platform")
	}
	asset := os.Getenv("GRIDSIM_ENOS_LIVE_ASSET")
	point := os.Getenv("GRIDSIM_ENOS_LIVE_POINT")
	if asset == "" || point == "" {
		t.Fatal("GRIDSIM_ENOS_LIVE_ASSET and GRIDSIM_ENOS_LIVE_POINT are required")
	}
	cfgPath := os.Getenv("GRIDSIM_ENOS_LIVE_CONFIG")
	if cfgPath == "" {
		_, file, _, _ := runtime.Caller(0)
		cfgPath = filepath.Join(filepath.Dir(file), "..", "..", "config", "enos", "connection.json")
	}
	conn, err := LoadConnectionConfig(cfgPath)
	if err != nil {
		t.Fatal(err)
	}

	store, err := OpenProjectStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p, err := store.Create(ProjectInput{
		Name: "live",
		Connection: Connection{
			ApigwAddress: conn.ApigwAddress, OrgID: conn.OrgID, AccessKey: conn.AccessKey, SecretKey: conn.SecretKey,
		},
		Points: []Point{{ID: "pt-live", AssetID: asset, PointID: point}},
	})
	if err != nil {
		t.Fatal(err)
	}
	m := NewManager(store)
	t.Cleanup(m.Close)

	// Realtime: the feed must cover now minus the lag within a minute.
	rt, err := m.Acquire(Request{ProjectID: p.ID, PointID: "pt-live", Mode: ModeRealtime})
	if err != nil {
		t.Fatal(err)
	}
	lagMs := time.Now().Add(-RealtimeLag).UnixMilli()
	deadline := time.Now().Add(90 * time.Second)
	for !rt.Covered(lagMs) && time.Now().Before(deadline) {
		time.Sleep(time.Second)
	}
	if !rt.Covered(lagMs) {
		t.Fatalf("realtime feed did not cover now-%v within 90 s: %+v", RealtimeLag, rt.Status())
	}
	v, ok := rt.Lookup(lagMs)
	t.Logf("realtime: value at now-2min = %v ok=%v, samples=%d, last_error=%q", v, ok, rt.Status().Samples, rt.Status().LastError)
	if !ok {
		t.Fatal("realtime Lookup found no value")
	}

	// History: a 2-hour range, 2 hours ago. It needs two one-hour chunks.
	hEnd := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	hStart := hEnd.Add(-2 * time.Hour)
	hist, err := m.Acquire(Request{
		ProjectID: p.ID, PointID: "pt-live", Mode: ModeHistory,
		StartMs: hStart.UnixMilli(), EndMs: hEnd.UnixMilli(), BufferMin: 10, Owner: "live-test",
	})
	if err != nil {
		t.Fatal(err)
	}
	mid := hStart.Add(90 * time.Minute).UnixMilli()
	deadline = time.Now().Add(90 * time.Second)
	for !hist.Complete() && time.Now().Before(deadline) {
		hist.Lookup(mid) // demand the middle of the range, so the loader keeps fetching
		time.Sleep(200 * time.Millisecond)
	}
	if !hist.Complete() {
		t.Fatalf("history feed did not complete within 90 s: %+v", hist.Status())
	}
	st := hist.Status()
	t.Logf("history: complete=%v samples=%d earliest=%d latest=%d truncated=%v", st.Complete, st.Samples, st.EarliestMs, st.LatestMs, st.Truncated)
	if st.Samples == 0 {
		t.Fatal("history range has no samples")
	}
	if _, ok := hist.Lookup(mid); !ok {
		t.Fatal("history Lookup at the middle of the range found no value")
	}
}
