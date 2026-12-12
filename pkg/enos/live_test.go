package enos

import (
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// TestLiveEnOS calls the real EnOS platform. It is skipped unless these variables are set:
//
//	GRIDSIM_ENOS_LIVE=1
//	GRIDSIM_ENOS_LIVE_ASSET=<asset id>
//	GRIDSIM_ENOS_LIVE_POINT=<point id>
//
// The credentials come from config/enos/connection.json (legacy file) or from
// GRIDSIM_ENOS_LIVE_CONFIG. Nothing from the credentials is printed.
func TestLiveEnOS(t *testing.T) {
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
		t.Fatalf("load connection config: %v", err)
	}
	c := NewClient(conn.ApigwAddress, conn.AccessKey, conn.SecretKey, conn.OrgID)

	if err := c.Ping(); err != nil {
		t.Fatalf("authentication failed: %v", err)
	}

	// Recent window: ends 2 minutes ago, because the newest samples arrive with a delay.
	end := time.Now().Add(-2 * time.Minute)
	start := end.Add(-10 * time.Minute)
	pts, truncated, err := c.FetchPoint(asset, point, start, end)
	if err != nil {
		t.Fatalf("FetchPoint: %v", err)
	}
	t.Logf("recent window: %d samples, truncated=%v", len(pts), truncated)
	checkSamples(t, pts, start, end)

	// Historical window: one hour, two hours ago.
	hEnd := time.Now().Add(-2 * time.Hour)
	hStart := hEnd.Add(-time.Hour)
	hist, _, err := c.FetchPoint(asset, point, hStart, hEnd)
	if err != nil {
		t.Fatalf("historical FetchPoint: %v", err)
	}
	t.Logf("historical 1 h window: %d samples", len(hist))
	checkSamples(t, hist, hStart, hEnd)
}

func checkSamples(t *testing.T, pts []DataPoint, start, end time.Time) {
	t.Helper()
	for i, p := range pts {
		if math.IsNaN(p.Value) || math.IsInf(p.Value, 0) {
			t.Fatalf("sample %d has a non-finite value: %v", i, p.Value)
		}
		if i > 0 && pts[i-1].Timestamp >= p.Timestamp {
			t.Fatalf("samples not strictly increasing at %d", i)
		}
		// EnOS may return a sample slightly outside the window. Allow one minute of slack.
		if p.Timestamp < start.Add(-time.Minute).UnixMilli() || p.Timestamp > end.Add(time.Minute).UnixMilli() {
			t.Fatalf("sample %d at %d is outside the requested window", i, p.Timestamp)
		}
	}
}
