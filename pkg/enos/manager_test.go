package enos

import (
	"errors"
	"sync"
	"testing"
	"time"
)

type managerEnv struct {
	store   *ProjectStore
	m       *Manager
	project Project
	fetch   *fakeFetcher
	built   int // how many fetchers the factory built
	mu      sync.Mutex
}

func newManagerEnv(t *testing.T, idle time.Duration) *managerEnv {
	t.Helper()
	store, err := OpenProjectStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p, err := store.Create(ProjectInput{
		Name: "赤峰",
		Connection: Connection{
			ApigwAddress: "ag.example.test", OrgID: "org", AccessKey: "ak", SecretKey: "sk-0001",
		},
		Points: []Point{
			{ID: "pt-a", Name: "风机", AssetID: "A1", PointID: "P1", Unit: "kW"},
			{ID: "pt-b", Name: "储能", AssetID: "A2", PointID: "P2", Unit: "kW"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	env := &managerEnv{store: store, project: p, fetch: &fakeFetcher{}}
	factory := func(c Connection) Fetcher {
		env.mu.Lock()
		env.built++
		env.mu.Unlock()
		return env.fetch
	}
	env.m = newManager(store, fastTiming(), idle, factory)
	t.Cleanup(env.m.Close)
	return env
}

func (e *managerEnv) buildCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.built
}

func histReq(pointRef, owner string, start, end time.Time) Request {
	return Request{
		ProjectID: "", PointID: pointRef, Mode: ModeHistory,
		StartMs: start.UnixMilli(), EndMs: end.UnixMilli(), BufferMin: 30, Owner: owner,
	}
}

func TestAcquireUnknownProjectOrPoint(t *testing.T) {
	e := newManagerEnv(t, time.Minute)
	if _, err := e.m.Acquire(Request{ProjectID: "nope", PointID: "pt-a", Mode: ModeRealtime}); !errors.Is(err, ErrProjectNotFound) {
		t.Fatalf("unknown project: %v", err)
	}
	if _, err := e.m.Acquire(Request{ProjectID: e.project.ID, PointID: "pt-zzz", Mode: ModeRealtime}); !errors.Is(err, ErrPointNotFound) {
		t.Fatalf("unknown point: %v", err)
	}
}

func TestRealtimeFeedIsSharedBySamePoint(t *testing.T) {
	e := newManagerEnv(t, time.Minute)
	req := Request{ProjectID: e.project.ID, PointID: "pt-a", Mode: ModeRealtime}
	f1, err := e.m.Acquire(req)
	if err != nil {
		t.Fatal(err)
	}
	f2, _ := e.m.Acquire(req)
	if f1 != f2 {
		t.Fatal("same point and mode must share one feed")
	}
	other := req
	other.PointID = "pt-b"
	f3, _ := e.m.Acquire(other)
	if f3 == f1 {
		t.Fatal("different points must have different feeds")
	}
	if n := e.m.FeedCount(); n != 2 {
		t.Fatalf("feed count = %d, want 2", n)
	}
}

func TestRealtimeIgnoresOwner(t *testing.T) {
	e := newManagerEnv(t, time.Minute)
	req := Request{ProjectID: e.project.ID, PointID: "pt-a", Mode: ModeRealtime, Owner: "s1"}
	f1, _ := e.m.Acquire(req)
	req.Owner = "s2"
	f2, _ := e.m.Acquire(req)
	if f1 != f2 {
		t.Fatal("realtime feeds must be shared regardless of owner")
	}
}

func TestHistoryFeedIsOwnedByStrategyRun(t *testing.T) {
	e := newManagerEnv(t, time.Minute)
	start := t0
	end := t0.Add(2 * time.Hour)
	base := Request{ProjectID: e.project.ID, PointID: "pt-a", Mode: ModeHistory, StartMs: start.UnixMilli(), EndMs: end.UnixMilli(), BufferMin: 30}

	r1 := base
	r1.Owner = "run-1"
	a, err := e.m.Acquire(r1)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := e.m.Acquire(r1)
	if a != again {
		t.Fatal("same owner and range must reuse the feed")
	}
	r2 := base
	r2.Owner = "run-2"
	b, _ := e.m.Acquire(r2)
	if a == b {
		t.Fatal("two strategy runs must not share a history feed (each has its own clock)")
	}
}

func TestHistoryRequestValidation(t *testing.T) {
	e := newManagerEnv(t, time.Minute)
	pid := e.project.ID
	cases := map[string]Request{
		"end before start": {ProjectID: pid, PointID: "pt-a", Mode: ModeHistory, StartMs: t0.Add(time.Hour).UnixMilli(), EndMs: t0.UnixMilli(), Owner: "o"},
		"zero start":       {ProjectID: pid, PointID: "pt-a", Mode: ModeHistory, StartMs: 0, EndMs: t0.UnixMilli(), Owner: "o"},
		"no owner":         {ProjectID: pid, PointID: "pt-a", Mode: ModeHistory, StartMs: t0.UnixMilli(), EndMs: t0.Add(time.Hour).UnixMilli()},
		"unknown mode":     {ProjectID: pid, PointID: "pt-a", Mode: "fast-forward"},
	}
	for name, req := range cases {
		if _, err := e.m.Acquire(req); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestRealtimeFeedNeverKeepsOwnerOrRange(t *testing.T) {
	e := newManagerEnv(t, time.Minute)
	f, err := e.m.Acquire(Request{ProjectID: e.project.ID, PointID: "pt-a", Mode: ModeRealtime, StartMs: 5, EndMs: 9, Owner: "x"})
	if err != nil {
		t.Fatal(err)
	}
	st := f.Status()
	if st.StartMs != 0 || st.EndMs != 0 || st.BufferMinutes != 0 {
		t.Fatalf("realtime feed must ignore range and buffer: %+v", st)
	}
}

func TestIdleFeedsAreStopped(t *testing.T) {
	e := newManagerEnv(t, 80*time.Millisecond)
	if _, err := e.m.Acquire(Request{ProjectID: e.project.ID, PointID: "pt-a", Mode: ModeRealtime}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "idle feed reaped", func() bool { return e.m.FeedCount() == 0 })
}

func TestTouchingKeepsFeedAlive(t *testing.T) {
	e := newManagerEnv(t, 120*time.Millisecond)
	req := Request{ProjectID: e.project.ID, PointID: "pt-a", Mode: ModeRealtime}
	deadline := time.Now().Add(400 * time.Millisecond)
	for time.Now().Before(deadline) {
		if _, err := e.m.Acquire(req); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
		if e.m.FeedCount() != 1 {
			t.Fatal("a feed in use must not be reaped")
		}
	}
}

func TestInvalidateProjectStopsItsFeedsOnly(t *testing.T) {
	e := newManagerEnv(t, time.Minute)
	reqA := Request{ProjectID: e.project.ID, PointID: "pt-a", Mode: ModeRealtime}
	reqB := Request{ProjectID: e.project.ID, PointID: "pt-b", Mode: ModeRealtime}
	e.m.Acquire(reqA)
	e.m.Acquire(reqB)
	if e.m.FeedCount() != 2 {
		t.Fatal("setup failed")
	}
	e.m.InvalidateProject(e.project.ID)
	if n := e.m.FeedCount(); n != 0 {
		t.Fatalf("feeds after invalidate = %d, want 0", n)
	}
	// Feeds of another project stay.
	other, _ := e.store.Create(ProjectInput{
		Name:       "其它",
		Connection: Connection{ApigwAddress: "ag.example.test", OrgID: "o", AccessKey: "k", SecretKey: "s"},
		Points:     []Point{{ID: "pt-x", AssetID: "X", PointID: "X1"}},
	})
	e.m.Acquire(Request{ProjectID: other.ID, PointID: "pt-x", Mode: ModeRealtime})
	e.m.InvalidateProject(e.project.ID)
	if n := e.m.FeedCount(); n != 1 {
		t.Fatalf("other project's feed count = %d, want 1", n)
	}
}

func TestConnectionChangeBuildsNewFetcher(t *testing.T) {
	e := newManagerEnv(t, time.Minute)
	req := Request{ProjectID: e.project.ID, PointID: "pt-a", Mode: ModeRealtime}
	e.m.Acquire(req)
	e.m.Acquire(req)
	if n := e.buildCount(); n != 1 {
		t.Fatalf("fetchers built = %d, want 1 (cached)", n)
	}
	in := ProjectInput{
		Name: e.project.Name,
		Connection: Connection{
			ApigwAddress: "ag2.example.test", OrgID: "org", AccessKey: "new-ak", SecretKey: "",
		},
		Points: e.project.Points,
	}
	if _, err := e.store.Update(e.project.ID, in); err != nil {
		t.Fatal(err)
	}
	// Test calls use the saved connection right away, so they get a new fetcher.
	if err := e.m.TestConnection(e.project.ID); err != nil {
		t.Fatal(err)
	}
	if n := e.buildCount(); n != 2 {
		t.Fatalf("fetchers built after connection change = %d, want 2", n)
	}
	// Existing feeds keep their old fetcher until the handler invalidates the project.
	before := e.m.FeedCount()
	e.m.InvalidateProject(e.project.ID)
	if e.m.FeedCount() != 0 || before != 1 {
		t.Fatalf("invalidate must stop the project's feeds (before=%d)", before)
	}
	if _, err := e.m.Acquire(req); err != nil {
		t.Fatal(err)
	}
	if n := e.buildCount(); n != 3 {
		t.Fatalf("invalidate drops the cached fetcher, so a new one is built: built = %d, want 3", n)
	}
}

func TestConcurrentAcquireCreatesOneFeed(t *testing.T) {
	e := newManagerEnv(t, time.Minute)
	req := Request{ProjectID: e.project.ID, PointID: "pt-a", Mode: ModeRealtime}
	var wg sync.WaitGroup
	feeds := make(chan *Feed, 32)
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			f, err := e.m.Acquire(req)
			if err != nil {
				t.Error(err)
				return
			}
			feeds <- f
		}()
	}
	wg.Wait()
	close(feeds)
	var first *Feed
	for f := range feeds {
		if first == nil {
			first = f
		} else if f != first {
			t.Fatal("concurrent Acquire created more than one feed")
		}
	}
	if e.m.FeedCount() != 1 {
		t.Fatalf("feed count = %d", e.m.FeedCount())
	}
}

func TestSourceAdapterReadsThroughFeed(t *testing.T) {
	e := newManagerEnv(t, time.Minute)
	src := e.m.Source()
	pid, ref, ok := src.FindPoint("A1", "P1")
	if !ok || pid != e.project.ID || ref != "pt-a" {
		t.Fatalf("FindPoint = %q %q %v", pid, ref, ok)
	}
	reader, err := src.Acquire(Request{ProjectID: pid, PointID: ref, Mode: ModeRealtime})
	if err != nil {
		t.Fatal(err)
	}
	if reader.Covered(time.Now().UnixMilli()) {
		t.Fatal("a feed that has not polled yet must not be covered")
	}
	eventually(t, "covered", func() bool { return reader.Covered(time.Now().Add(-RealtimeLag).UnixMilli()) })
	if _, ok := reader.Lookup(time.Now().Add(-RealtimeLag).UnixMilli()); !ok {
		t.Fatal("Lookup should succeed once covered")
	}
	if _, err := src.Acquire(Request{ProjectID: "missing", PointID: ref, Mode: ModeRealtime}); err == nil {
		t.Fatal("Acquire must fail for an unknown project")
	}
}

func TestStatusesAreSortedByKey(t *testing.T) {
	e := newManagerEnv(t, time.Minute)
	e.m.Acquire(Request{ProjectID: e.project.ID, PointID: "pt-b", Mode: ModeRealtime})
	e.m.Acquire(Request{ProjectID: e.project.ID, PointID: "pt-a", Mode: ModeRealtime})
	st := e.m.Statuses()
	if len(st) != 2 || st[0].Key > st[1].Key {
		t.Fatalf("statuses not sorted: %+v", st)
	}
}

func TestTestPointReturnsRecentSamples(t *testing.T) {
	e := newManagerEnv(t, time.Minute)
	e.fetch.gen = func(start, end time.Time) []DataPoint {
		var out []DataPoint
		for i := 0; i < 25; i++ {
			out = append(out, DataPoint{Timestamp: start.UnixMilli() + int64(i)*1000, Value: float64(i)})
		}
		return out
	}
	res, err := e.m.TestPoint(e.project.ID, "A1", "P1", 10*time.Minute)
	if err != nil {
		t.Fatalf("TestPoint: %v", err)
	}
	if res.Count != 25 {
		t.Fatalf("count = %d, want 25", res.Count)
	}
	if len(res.Samples) != 20 {
		t.Fatalf("samples = %d, want the newest 20", len(res.Samples))
	}
	if res.Samples[0].Value != 5 || res.Samples[19].Value != 24 {
		t.Fatalf("samples should be the newest 20 in order: first=%v last=%v", res.Samples[0].Value, res.Samples[19].Value)
	}
	if res.Latest == nil || res.Latest.Value != 24 {
		t.Fatalf("latest = %+v", res.Latest)
	}
	if res.Latest.LocalTime == "" || res.WindowStart == "" || res.WindowEnd == "" {
		t.Fatalf("times must be formatted: %+v", res)
	}
	if e.fetch.window(0).end.Sub(e.fetch.window(0).start) != 10*time.Minute {
		t.Fatal("test window must be the requested length")
	}
}

func TestTestPointWithNoDataHasNoLatest(t *testing.T) {
	e := newManagerEnv(t, time.Minute)
	e.fetch.gen = func(start, end time.Time) []DataPoint { return nil }
	res, err := e.m.TestPoint(e.project.ID, "A1", "P1", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if res.Count != 0 || res.Latest != nil || res.Samples == nil {
		t.Fatalf("empty result = %+v", res)
	}
}

func TestTestPointPropagatesFetchError(t *testing.T) {
	e := newManagerEnv(t, time.Minute)
	e.fetch.fail = 1
	if _, err := e.m.TestPoint(e.project.ID, "A1", "P1", time.Minute); err == nil {
		t.Fatal("want fetch error")
	}
}

func TestTestConnectionUsesFetcherPing(t *testing.T) {
	e := newManagerEnv(t, time.Minute)
	if err := e.m.TestConnection(e.project.ID); err != nil {
		t.Fatalf("ping ok expected: %v", err)
	}
	e.fetch.pingErr = errors.New("40100 bad key")
	if err := e.m.TestConnection(e.project.ID); err == nil {
		t.Fatal("want ping error")
	}
	if err := e.m.TestConnection("missing"); !errors.Is(err, ErrProjectNotFound) {
		t.Fatalf("unknown project: %v", err)
	}
}

func TestCloseStopsFeedsAndIsIdempotent(t *testing.T) {
	e := newManagerEnv(t, time.Minute)
	e.m.Acquire(Request{ProjectID: e.project.ID, PointID: "pt-a", Mode: ModeRealtime})
	e.m.Close()
	if n := e.m.FeedCount(); n != 0 {
		t.Fatalf("feeds after Close = %d", n)
	}
	e.m.Close()
}
