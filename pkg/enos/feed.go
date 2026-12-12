package enos

import (
	"log/slog"
	"sort"
	"sync"
	"time"
)

// Mode selects how a feed gets its data.
type Mode string

const (
	// ModeRealtime follows the live EnOS value with a lag of RealtimeLag.
	ModeRealtime Mode = "realtime"
	// ModeHistory replays a past time range at a multiple of real time.
	ModeHistory Mode = "history"
)

// Timing constants.
const (
	// RealtimeLag is how far behind the wall clock a realtime feed reads.
	RealtimeLag = 2 * time.Minute
	// DefaultBufferMinutes is how far ahead of the replay clock a history feed loads.
	DefaultBufferMinutes = 30

	realtimePollInterval = 30 * time.Second
	realtimeRetention    = 10 * time.Minute
	realtimeOverlap      = 60 * time.Second
	historyChunk         = time.Hour
	historyRetryDelay    = 5 * time.Second
	historyPollInterval  = 500 * time.Millisecond
)

// Fetcher reads the samples of one asset point in a time range.
type Fetcher interface {
	FetchPoint(assetID, pointID string, start, end time.Time) (points []DataPoint, truncated bool, err error)
}

// timing holds the intervals of a feed. Tests shorten them.
type timing struct {
	chunk     time.Duration
	poll      time.Duration
	retention time.Duration
	retry     time.Duration
	wait      time.Duration
	now       func() time.Time
}

func defaultTiming() timing {
	return timing{
		chunk:     historyChunk,
		poll:      realtimePollInterval,
		retention: realtimeRetention,
		retry:     historyRetryDelay,
		wait:      historyPollInterval,
		now:       time.Now,
	}
}

// FeedStatus is a snapshot of one feed for the API.
type FeedStatus struct {
	Key           string  `json:"key"`
	ProjectID     string  `json:"project_id"`
	AssetID       string  `json:"asset_id"`
	PointID       string  `json:"point_id"`
	Mode          Mode    `json:"mode"`
	StartMs       int64   `json:"start_ms,omitempty"`
	EndMs         int64   `json:"end_ms,omitempty"`
	BufferMinutes int     `json:"buffer_minutes,omitempty"`
	LoadedUntilMs int64   `json:"loaded_until_ms"`
	Complete      bool    `json:"complete"`
	Samples       int     `json:"samples"`
	EarliestMs    int64   `json:"earliest_ms,omitempty"`
	LatestMs      int64   `json:"latest_ms,omitempty"`
	LastValue     float64 `json:"last_value,omitempty"`
	Truncated     bool    `json:"truncated"`
	LastError     string  `json:"last_error,omitempty"`
	IdleSeconds   int64   `json:"idle_seconds"`
}

// Feed holds the samples of one asset point and keeps them filled in the background.
//
// Realtime feeds poll EnOS every 30 s for the last 10 minutes and are shared by all
// strategies that read the same point. History feeds load the requested range in
// one-hour chunks, staying BufferMinutes ahead of the replay clock. Each history feed
// belongs to one strategy run, because its clock and trimming depend on that run.
type Feed struct {
	key       string
	projectID string
	assetID   string
	pointID   string
	mode      Mode
	startMs   int64
	endMs     int64
	bufferMin int
	fetcher   Fetcher
	tm        timing

	mu        sync.Mutex
	points    []DataPoint // sorted by timestamp, unique
	loadedMs  int64       // data is known complete up to this time
	complete  bool        // history: the whole range is loaded
	demandMs  int64       // history: highest replay time asked for by Lookup
	lastErr   string
	truncated bool
	touchedAt time.Time

	stopCh   chan struct{}
	stopOnce sync.Once
}

func newFeed(key, projectID, assetID, pointID string, mode Mode, startMs, endMs int64, bufferMin int, fetcher Fetcher, tm timing) *Feed {
	f := &Feed{
		key:       key,
		projectID: projectID,
		assetID:   assetID,
		pointID:   pointID,
		mode:      mode,
		startMs:   startMs,
		endMs:     endMs,
		bufferMin: bufferMin,
		fetcher:   fetcher,
		tm:        tm,
		touchedAt: tm.now(),
		stopCh:    make(chan struct{}),
	}
	if mode == ModeHistory {
		// Nothing is loaded yet. The loaded mark sits just before the range start.
		f.loadedMs = startMs - 1
		f.demandMs = startMs
	}
	return f
}

// Stop makes the background loop exit at its next wait. It does not block.
func (f *Feed) Stop() {
	f.stopOnce.Do(func() { close(f.stopCh) })
}

// run is the background loop. It returns after Stop.
func (f *Feed) run() {
	if f.mode == ModeHistory {
		f.runHistory()
		return
	}
	f.runRealtime()
}

func (f *Feed) sleep(d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-f.stopCh:
		return false
	case <-t.C:
		return true
	}
}

func (f *Feed) runRealtime() {
	for {
		f.pollRealtime()
		if !f.sleep(f.tm.poll) {
			return
		}
	}
}

// pollRealtime fetches the window from the last loaded mark (minus an overlap) to now.
func (f *Feed) pollRealtime() {
	now := f.tm.now()

	f.mu.Lock()
	loaded := f.loadedMs
	f.mu.Unlock()

	start := now.Add(-f.tm.retention)
	if loaded > 0 {
		if s := time.UnixMilli(loaded).Add(-realtimeOverlap); s.After(start) {
			start = s
		}
	}

	pts, truncated, err := f.fetcher.FetchPoint(f.assetID, f.pointID, start, now)
	f.mu.Lock()
	defer f.mu.Unlock()
	if err != nil {
		f.setErrLocked(err)
		return
	}
	f.points = mergeSamples(f.points, pts)
	f.trimLocked(now.Add(-f.tm.retention).UnixMilli())
	f.loadedMs = now.UnixMilli()
	f.truncated = truncated
	f.lastErr = ""
}

func (f *Feed) runHistory() {
	for {
		f.mu.Lock()
		loaded, demand, complete := f.loadedMs, f.demandMs, f.complete
		f.mu.Unlock()

		if complete {
			if !f.sleep(f.tm.wait * 2) {
				return
			}
			continue
		}
		lead := int64(f.bufferMin) * 60000
		if loaded >= demand+lead {
			if !f.sleep(f.tm.wait) {
				return
			}
			continue
		}

		from := loaded
		if from < f.startMs {
			from = f.startMs
		}
		end := from + f.tm.chunk.Milliseconds()
		if end > f.endMs {
			end = f.endMs
		}
		pts, truncated, err := f.fetcher.FetchPoint(f.assetID, f.pointID, time.UnixMilli(from), time.UnixMilli(end))
		if err != nil {
			f.mu.Lock()
			f.setErrLocked(err)
			f.mu.Unlock()
			if !f.sleep(f.tm.retry) {
				return
			}
			continue
		}

		f.mu.Lock()
		f.points = mergeSamples(f.points, pts)
		f.loadedMs = end
		f.complete = end >= f.endMs
		f.truncated = truncated
		f.lastErr = ""
		f.trimLocked(demand - 2*lead)
		f.mu.Unlock()
	}
}

func (f *Feed) setErrLocked(err error) {
	f.lastErr = err.Error()
	slog.Warn("EnOS feed fetch failed", "key", f.key, "error", err)
}

// trimLocked drops samples older than cutoffMs. It keeps the last sample at or before the cutoff,
// so Lookup can still hold that value. The caller holds f.mu.
func (f *Feed) trimLocked(cutoffMs int64) {
	idx := sort.Search(len(f.points), func(i int) bool { return f.points[i].Timestamp > cutoffMs }) - 1
	if idx > 0 {
		f.points = append([]DataPoint(nil), f.points[idx:]...)
	}
}

// Lookup returns the value at or before tMs (hold-last-value). When tMs is before the first
// sample, it returns the first sample. ok is false when no sample is loaded.
// For history feeds, Lookup also moves the prefetch demand to tMs.
func (f *Feed) Lookup(tMs int64) (value float64, ok bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.touchedAt = f.tm.now()
	if tMs > f.demandMs {
		f.demandMs = tMs
	}
	pts := f.points
	if len(pts) == 0 {
		return 0, false
	}
	idx := sort.Search(len(pts), func(i int) bool { return pts[i].Timestamp > tMs }) - 1
	if idx < 0 {
		return pts[0].Value, true
	}
	return pts[idx].Value, true
}

// Covered reports whether the feed has loaded data through tMs, or the whole range is loaded.
func (f *Feed) Covered(tMs int64) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.loadedMs >= tMs || f.complete
}

// Complete reports whether a history feed has loaded its whole range.
func (f *Feed) Complete() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.complete
}

// Touch marks the feed as in use. Idle feeds are stopped by the manager.
func (f *Feed) Touch() {
	f.mu.Lock()
	f.touchedAt = f.tm.now()
	f.mu.Unlock()
}

func (f *Feed) idleFor() time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tm.now().Sub(f.touchedAt)
}

// Status returns a snapshot of the feed.
func (f *Feed) Status() FeedStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	st := FeedStatus{
		Key:           f.key,
		ProjectID:     f.projectID,
		AssetID:       f.assetID,
		PointID:       f.pointID,
		Mode:          f.mode,
		LoadedUntilMs: f.loadedMs,
		Complete:      f.complete,
		Samples:       len(f.points),
		Truncated:     f.truncated,
		LastError:     f.lastErr,
		IdleSeconds:   int64(f.tm.now().Sub(f.touchedAt).Seconds()),
	}
	if f.mode == ModeHistory {
		st.StartMs = f.startMs
		st.EndMs = f.endMs
		st.BufferMinutes = f.bufferMin
	}
	if n := len(f.points); n > 0 {
		st.EarliestMs = f.points[0].Timestamp
		st.LatestMs = f.points[n-1].Timestamp
		st.LastValue = f.points[n-1].Value
	}
	return st
}
