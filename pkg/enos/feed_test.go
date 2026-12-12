package enos

import (
	"errors"
	"sync"
	"testing"
	"time"
)

// t0 is 2026-12-13 00:00:00 CST, aligned to the sample step used below.
var t0 = time.Date(2026, 12, 13, 0, 0, 0, 0, CST)

const testStep = 10 * time.Second

type window struct{ start, end time.Time }

// fakeFetcher returns one sample every testStep, with value = epoch seconds.
// It can fail the first `fail` calls and records every window it was asked for.
type fakeFetcher struct {
	mu       sync.Mutex
	calls    []window
	fail     int
	truncate bool
	pingErr  error
	gen      func(start, end time.Time) []DataPoint
}

func (f *fakeFetcher) FetchPoint(assetID, pointID string, start, end time.Time) ([]DataPoint, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, window{start, end})
	if f.fail > 0 {
		f.fail--
		return nil, false, errors.New("boom")
	}
	if f.gen != nil {
		return f.gen(start, end), f.truncate, nil
	}
	// Samples sit on an absolute grid, as EnOS data does, so overlapping windows return the same timestamps.
	var out []DataPoint
	step := testStep.Milliseconds()
	first := (start.UnixMilli() + step - 1) / step * step
	for ts := first; ts <= end.UnixMilli(); ts += step {
		out = append(out, DataPoint{Timestamp: ts, Value: float64(ts / 1000)})
	}
	return out, f.truncate, nil
}

func (f *fakeFetcher) Ping() error { return f.pingErr }

func (f *fakeFetcher) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func (f *fakeFetcher) window(i int) window {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[i]
}

func fastTiming() timing {
	return timing{
		chunk:     time.Hour,
		poll:      10 * time.Millisecond,
		retention: 10 * time.Minute,
		retry:     20 * time.Millisecond,
		wait:      2 * time.Millisecond,
		now:       time.Now,
	}
}

// startFeed runs a feed in the background and stops it when the test ends.
func startFeed(t *testing.T, f *Feed) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		f.run()
		close(done)
	}()
	t.Cleanup(func() {
		f.Stop()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Errorf("feed loop did not stop")
		}
	})
}

// eventually polls cond until it holds or the deadline passes.
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for: %s", what)
}

func newHistoryFeed(f *fakeFetcher, start, end time.Time, bufferMin int, tm timing) *Feed {
	return newFeed("k", "proj", "A", "P", ModeHistory, start.UnixMilli(), end.UnixMilli(), bufferMin, f, tm)
}

func TestHistoryLoadsFirstChunkAndStopsAtBuffer(t *testing.T) {
	f := &fakeFetcher{}
	feed := newHistoryFeed(f, t0, t0.Add(3*time.Hour), 30, fastTiming())
	startFeed(t, feed)

	eventually(t, "first chunk loaded", func() bool { return f.callCount() == 1 })
	w := f.window(0)
	if !w.start.Equal(t0) || !w.end.Equal(t0.Add(time.Hour)) {
		t.Fatalf("first chunk = [%v, %v], want [t0, t0+1h]", w.start, w.end)
	}

	// The loaded data (1 h) is already ahead of demand (t0) plus the 30 min buffer.
	time.Sleep(30 * time.Millisecond)
	if n := f.callCount(); n != 1 {
		t.Fatalf("loader fetched %d chunks while idle, want 1", n)
	}
	if !feed.Covered(t0.Add(30 * time.Minute).UnixMilli()) {
		t.Fatal("data through t0+30m should be covered")
	}
	if feed.Covered(t0.Add(time.Hour + time.Millisecond).UnixMilli()) {
		t.Fatal("data after the first chunk must not be covered yet")
	}
}

func TestHistoryPrefetchFollowsDemand(t *testing.T) {
	f := &fakeFetcher{}
	feed := newHistoryFeed(f, t0, t0.Add(3*time.Hour), 30, fastTiming())
	startFeed(t, feed)
	eventually(t, "first chunk", func() bool { return f.callCount() == 1 })

	// Demand at t0+31m needs data through t0+61m, which the first chunk does not cover.
	feed.Lookup(t0.Add(31 * time.Minute).UnixMilli())
	eventually(t, "second chunk", func() bool { return f.callCount() == 2 })
	w := f.window(1)
	if !w.start.Equal(t0.Add(time.Hour)) || !w.end.Equal(t0.Add(2*time.Hour)) {
		t.Fatalf("second chunk = [%v, %v]", w.start, w.end)
	}
	eventually(t, "covered through t0+90m", func() bool {
		return feed.Covered(t0.Add(90 * time.Minute).UnixMilli())
	})
}

func TestHistoryLookupHoldsLastValue(t *testing.T) {
	f := &fakeFetcher{}
	feed := newHistoryFeed(f, t0, t0.Add(2*time.Hour), 30, fastTiming())
	startFeed(t, feed)
	eventually(t, "loaded", func() bool { return feed.Covered(t0.Add(time.Minute).UnixMilli()) })

	// Samples are at t0, t0+10s, t0+20s... At t0+25s the value is the sample at t0+20s.
	v, ok := feed.Lookup(t0.Add(25 * time.Second).UnixMilli())
	if !ok {
		t.Fatal("Lookup should find a value")
	}
	if want := float64(t0.Add(20*time.Second).UnixMilli() / 1000); v != want {
		t.Fatalf("value = %v, want %v", v, want)
	}
	// Exactly on a sample.
	v, _ = feed.Lookup(t0.Add(30 * time.Second).UnixMilli())
	if want := float64(t0.Add(30*time.Second).UnixMilli() / 1000); v != want {
		t.Fatalf("on-sample value = %v, want %v", v, want)
	}
}

func TestLookupBeforeAnyDataIsNotOK(t *testing.T) {
	feed := newHistoryFeed(&fakeFetcher{}, t0, t0.Add(time.Hour), 30, fastTiming())
	if _, ok := feed.Lookup(t0.UnixMilli()); ok {
		t.Fatal("no data loaded yet, Lookup must report not ok")
	}
	if feed.Covered(t0.UnixMilli()) {
		t.Fatal("nothing loaded, Covered must be false")
	}
}

func TestHistoryCompletesAtRangeEnd(t *testing.T) {
	f := &fakeFetcher{}
	end := t0.Add(90 * time.Minute)
	feed := newHistoryFeed(f, t0, end, 30, fastTiming())
	startFeed(t, feed)
	feed.Lookup(t0.Add(80 * time.Minute).UnixMilli())

	eventually(t, "complete", feed.Complete)
	last := f.window(f.callCount() - 1)
	if !last.end.Equal(end) {
		t.Fatalf("last chunk ends at %v, want range end %v", last.end, end)
	}
	if !feed.Covered(end.UnixMilli()) {
		t.Fatal("range end must be covered once complete")
	}
}

func TestHistoryRetriesAfterError(t *testing.T) {
	f := &fakeFetcher{fail: 1}
	tm := fastTiming()
	tm.retry = 150 * time.Millisecond
	feed := newHistoryFeed(f, t0, t0.Add(time.Hour), 30, tm)
	startFeed(t, feed)

	eventually(t, "error recorded", func() bool { return feed.Status().LastError == "boom" })
	eventually(t, "retry succeeded", func() bool {
		st := feed.Status()
		return st.LastError == "" && st.Samples > 0
	})
	if f.callCount() < 2 {
		t.Fatalf("expected a retry, calls = %d", f.callCount())
	}
}

func TestHistoryTrimsSamplesBehindDemand(t *testing.T) {
	f := &fakeFetcher{}
	feed := newHistoryFeed(f, t0, t0.Add(4*time.Hour), 10, fastTiming())
	startFeed(t, feed)
	feed.Lookup(t0.Add(3 * time.Hour).UnixMilli())

	eventually(t, "complete", feed.Complete)
	st := feed.Status()
	// Without trimming there would be 4h / 10s + 1 = 1441 samples.
	if st.Samples >= 800 {
		t.Fatalf("samples = %d, expected old samples to be trimmed", st.Samples)
	}
	// The cut is demand - 2 * buffer (3h - 20 min), so the earliest kept sample is at or before it.
	if st.EarliestMs > t0.Add(2*time.Hour+40*time.Minute).UnixMilli() {
		t.Fatalf("earliest kept sample %d is after the trim cut", st.EarliestMs)
	}
	if st.LatestMs != t0.Add(4*time.Hour).UnixMilli() {
		t.Fatalf("latest sample = %d, want range end", st.LatestMs)
	}
}

func TestHistoryTruncationIsReported(t *testing.T) {
	f := &fakeFetcher{truncate: true}
	feed := newHistoryFeed(f, t0, t0.Add(time.Hour), 30, fastTiming())
	startFeed(t, feed)
	eventually(t, "truncated flag", func() bool { return feed.Status().Truncated })
}

func TestFeedStopEndsLoop(t *testing.T) {
	f := &fakeFetcher{}
	feed := newHistoryFeed(f, t0, t0.Add(time.Hour), 30, fastTiming())
	done := make(chan struct{})
	go func() {
		feed.run()
		close(done)
	}()
	eventually(t, "loaded", feed.Complete)
	feed.Stop()
	feed.Stop() // idempotent
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("run did not return after Stop")
	}
}

func TestRealtimePollsAndCoversNow(t *testing.T) {
	f := &fakeFetcher{}
	feed := newFeed("k", "p", "A", "P", ModeRealtime, 0, 0, 0, f, fastTiming())
	startFeed(t, feed)

	lag := time.Now().Add(-RealtimeLag).UnixMilli()
	eventually(t, "covers now minus lag", func() bool { return feed.Covered(lag) })
	if feed.Covered(time.Now().Add(time.Hour).UnixMilli()) {
		t.Fatal("realtime feed must not claim data in the future")
	}
	if v, ok := feed.Lookup(lag); !ok || v == 0 {
		t.Fatalf("Lookup(now-lag) = %v, %v", v, ok)
	}
}

func TestRealtimeWindowsOverlap(t *testing.T) {
	f := &fakeFetcher{}
	feed := newFeed("k", "p", "A", "P", ModeRealtime, 0, 0, 0, f, fastTiming())
	startFeed(t, feed)
	eventually(t, "two polls", func() bool { return f.callCount() >= 2 })

	first, second := f.window(0), f.window(1)
	if span := first.end.Sub(first.start); span < 9*time.Minute || span > 10*time.Minute+time.Second {
		t.Fatalf("first realtime window span = %v, want about 10 min", span)
	}
	if !second.start.Before(first.end) {
		t.Fatalf("second window [%v, %v] must overlap the first ending %v", second.start, second.end, first.end)
	}
}

func TestRealtimeRetentionBoundsSamples(t *testing.T) {
	f := &fakeFetcher{}
	feed := newFeed("k", "p", "A", "P", ModeRealtime, 0, 0, 0, f, fastTiming())
	startFeed(t, feed)
	eventually(t, "several polls", func() bool { return f.callCount() >= 4 })
	// 10 min of samples at 10 s is 61. Overlapping windows must not duplicate them.
	if n := feed.Status().Samples; n > 70 {
		t.Fatalf("samples = %d, want at most about 61 (10 min retention, no duplicates)", n)
	}
}

func TestRealtimeErrorThenRecovery(t *testing.T) {
	f := &fakeFetcher{fail: 1}
	tm := fastTiming()
	tm.poll = 80 * time.Millisecond
	feed := newFeed("k", "p", "A", "P", ModeRealtime, 0, 0, 0, f, tm)
	startFeed(t, feed)

	eventually(t, "error recorded", func() bool { return feed.Status().LastError == "boom" })
	if feed.Covered(time.Now().UnixMilli()) {
		t.Fatal("a failed first poll must not claim coverage")
	}
	eventually(t, "recovered", func() bool {
		return feed.Status().LastError == "" && feed.Covered(time.Now().Add(-RealtimeLag).UnixMilli())
	})
}

func TestStatusFieldsForHistory(t *testing.T) {
	f := &fakeFetcher{}
	feed := newHistoryFeed(f, t0, t0.Add(time.Hour), 15, fastTiming())
	st := feed.Status()
	if st.Mode != ModeHistory || st.BufferMinutes != 15 || st.StartMs != t0.UnixMilli() || st.EndMs != t0.Add(time.Hour).UnixMilli() {
		t.Fatalf("status = %+v", st)
	}
	if st.Samples != 0 || st.Complete {
		t.Fatalf("new feed should be empty: %+v", st)
	}
}
