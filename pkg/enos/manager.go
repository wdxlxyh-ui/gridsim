package enos

import (
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"
)

// Request describes the data a strategy needs from EnOS.
type Request struct {
	ProjectID string
	PointID   string // Point.ID inside the project
	Mode      Mode
	StartMs   int64 // history only
	EndMs     int64 // history only
	BufferMin int   // history only; 0 means DefaultBufferMinutes
	// Owner identifies the strategy run that owns a history feed. Realtime feeds ignore it
	// and are shared by all strategies that read the same point.
	Owner string
}

// FeedReader is the part of a feed that strategies use.
type FeedReader interface {
	// Lookup returns the value at or before tMs. For history feeds it also moves the prefetch demand.
	Lookup(tMs int64) (value float64, ok bool)
	// Covered reports whether data is loaded through tMs.
	Covered(tMs int64) bool
}

// Source is what the strategy engine uses to read EnOS data.
type Source interface {
	Acquire(req Request) (FeedReader, error)
	FindPoint(assetID, pointID string) (projectID, pointRef string, ok bool)
}

// Source returns the strategy-facing view of the manager.
func (m *Manager) Source() Source { return managerSource{m: m} }

type managerSource struct{ m *Manager }

func (s managerSource) Acquire(req Request) (FeedReader, error) {
	f, err := s.m.Acquire(req)
	if err != nil {
		return nil, err
	}
	return f, nil
}

func (s managerSource) FindPoint(assetID, pointID string) (string, string, bool) {
	return s.m.FindPoint(assetID, pointID)
}

// PointSample is one sample shown in the point test result.
type PointSample struct {
	Timestamp int64   `json:"timestamp"`
	LocalTime string  `json:"localtime"`
	Value     float64 `json:"value"`
}

// PointTestResult is the outcome of pulling a point's recent data.
type PointTestResult struct {
	WindowStart string        `json:"window_start"`
	WindowEnd   string        `json:"window_end"`
	Count       int           `json:"count"`
	Truncated   bool          `json:"truncated"`
	Latest      *PointSample  `json:"latest,omitempty"`
	Samples     []PointSample `json:"samples"` // newest last, at most 20
}

// Manager owns the projects' fetchers and the active feeds.
// Feeds start when a strategy first asks for them and stop after a period without use.
type Manager struct {
	store      *ProjectStore
	newFetcher func(conn Connection) Fetcher
	tm         timing
	idleTTL    time.Duration

	mu       sync.Mutex
	feeds    map[string]*Feed
	fetchers map[string]fetcherEntry // by project ID
	wg       sync.WaitGroup
	stopCh   chan struct{}
	stopOnce sync.Once
}

type fetcherEntry struct {
	conn    Connection
	fetcher Fetcher
}

// DefaultIdleTTL is how long an unused feed is kept.
const DefaultIdleTTL = 5 * time.Minute

// NewManager creates a manager that talks to the real EnOS API, and starts its janitor.
func NewManager(store *ProjectStore) *Manager {
	return NewManagerWithFactory(store, func(c Connection) Fetcher {
		return NewClient(c.ApigwAddress, c.AccessKey, c.SecretKey, c.OrgID)
	})
}

// NewManagerWithFactory creates a manager whose fetchers come from newFetcher. Use it to
// substitute the EnOS client, for example in tests.
func NewManagerWithFactory(store *ProjectStore, newFetcher func(Connection) Fetcher) *Manager {
	return newManager(store, defaultTiming(), DefaultIdleTTL, newFetcher)
}

func newManager(store *ProjectStore, tm timing, idle time.Duration, newFetcher func(Connection) Fetcher) *Manager {
	m := &Manager{
		store:      store,
		newFetcher: newFetcher,
		tm:         tm,
		idleTTL:    idle,
		feeds:      make(map[string]*Feed),
		fetchers:   make(map[string]fetcherEntry),
		stopCh:     make(chan struct{}),
	}
	m.wg.Add(1)
	go m.janitor()
	return m
}

// Store returns the project store.
func (m *Manager) Store() *ProjectStore { return m.store }

// ErrProjectNotFound is returned when a request names an unknown project.
var ErrProjectNotFound = errors.New("EnOS 项目不存在")

// ErrPointNotFound is returned when a request names a point that is not in its project.
var ErrPointNotFound = errors.New("EnOS 测点不存在，请在项目中添加该测点")

// Acquire returns the feed for req, starting it if needed.
func (m *Manager) Acquire(req Request) (*Feed, error) {
	project, ok := m.store.Get(req.ProjectID)
	if !ok {
		return nil, ErrProjectNotFound
	}
	var point *Point
	for i := range project.Points {
		if project.Points[i].ID == req.PointID {
			point = &project.Points[i]
			break
		}
	}
	if point == nil {
		return nil, ErrPointNotFound
	}

	bufferMin := req.BufferMin
	if bufferMin <= 0 {
		bufferMin = DefaultBufferMinutes
	}
	switch req.Mode {
	case ModeRealtime:
		req.Owner = ""
		bufferMin = 0
		req.StartMs, req.EndMs = 0, 0
	case ModeHistory:
		if req.StartMs <= 0 || req.EndMs <= req.StartMs {
			return nil, fmt.Errorf("历史回放时间范围无效：开始时间必须早于结束时间")
		}
		if req.Owner == "" {
			return nil, fmt.Errorf("历史回放需要指定所属策略")
		}
	default:
		return nil, fmt.Errorf("未知的回放模式 %q", req.Mode)
	}

	key := fmt.Sprintf("%s|%s|%s|%d|%d|%d|%s", req.ProjectID, point.ID, req.Mode, req.StartMs, req.EndMs, bufferMin, req.Owner)

	m.mu.Lock()
	defer m.mu.Unlock()
	if f, ok := m.feeds[key]; ok {
		f.Touch()
		return f, nil
	}
	fetcher := m.fetcherLocked(project)
	f := newFeed(key, project.ID, point.AssetID, point.PointID, req.Mode, req.StartMs, req.EndMs, bufferMin, fetcher, m.tm)
	m.feeds[key] = f
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		f.run()
	}()
	slog.Info("EnOS feed started", "mode", req.Mode, "project", project.Name, "asset", point.AssetID, "point", point.PointID)
	return f, nil
}

// fetcherLocked returns the cached fetcher of a project. It is rebuilt when the connection changed.
// The caller holds m.mu.
func (m *Manager) fetcherLocked(p Project) Fetcher {
	if e, ok := m.fetchers[p.ID]; ok && e.conn == p.Connection {
		return e.fetcher
	}
	f := m.newFetcher(p.Connection)
	m.fetchers[p.ID] = fetcherEntry{conn: p.Connection, fetcher: f}
	return f
}

// FindPoint maps an asset ID and point ID to a project and point ref. It is used by strategies
// that predate project selection.
func (m *Manager) FindPoint(assetID, pointID string) (string, string, bool) {
	return m.store.FindPoint(assetID, pointID)
}

// InvalidateProject stops the feeds of a project and drops its cached fetcher. Call it after the
// project's connection or points change. The next Acquire starts fresh feeds.
func (m *Manager) InvalidateProject(projectID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.fetchers, projectID)
	for key, f := range m.feeds {
		if f.projectID == projectID {
			f.Stop()
			delete(m.feeds, key)
		}
	}
}

// Statuses returns a snapshot of all feeds, sorted by key.
func (m *Manager) Statuses() []FeedStatus {
	m.mu.Lock()
	feeds := make([]*Feed, 0, len(m.feeds))
	for _, f := range m.feeds {
		feeds = append(feeds, f)
	}
	m.mu.Unlock()

	out := make([]FeedStatus, 0, len(feeds))
	for _, f := range feeds {
		out = append(out, f.Status())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// FeedCount returns the number of active feeds.
func (m *Manager) FeedCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.feeds)
}

// TestConnection checks that the project's saved credentials are accepted by EnOS.
func (m *Manager) TestConnection(projectID string) error {
	fetcher, err := m.fetcherFor(projectID)
	if err != nil {
		return err
	}
	pinger, ok := fetcher.(interface{ Ping() error })
	if !ok {
		return errors.New("fetcher does not support ping")
	}
	return pinger.Ping()
}

// TestPoint pulls the samples of one asset point from the last `window` and returns them.
// The project must be saved first, because the test uses its saved connection.
func (m *Manager) TestPoint(projectID, assetID, pointID string, window time.Duration) (*PointTestResult, error) {
	fetcher, err := m.fetcherFor(projectID)
	if err != nil {
		return nil, err
	}
	end := m.tm.now()
	start := end.Add(-window)
	pts, truncated, err := fetcher.FetchPoint(assetID, pointID, start, end)
	if err != nil {
		return nil, err
	}

	res := &PointTestResult{
		WindowStart: start.In(CST).Format(TimeLayout),
		WindowEnd:   end.In(CST).Format(TimeLayout),
		Count:       len(pts),
		Truncated:   truncated,
		Samples:     []PointSample{},
	}
	const maxSamples = 20
	from := 0
	if len(pts) > maxSamples {
		from = len(pts) - maxSamples
	}
	for _, p := range pts[from:] {
		res.Samples = append(res.Samples, toSample(p))
	}
	if len(pts) > 0 {
		latest := toSample(pts[len(pts)-1])
		res.Latest = &latest
	}
	return res, nil
}

func toSample(p DataPoint) PointSample {
	return PointSample{
		Timestamp: p.Timestamp,
		LocalTime: time.UnixMilli(p.Timestamp).In(CST).Format(TimeLayout),
		Value:     p.Value,
	}
}

func (m *Manager) fetcherFor(projectID string) (Fetcher, error) {
	project, ok := m.store.Get(projectID)
	if !ok {
		return nil, ErrProjectNotFound
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.fetcherLocked(project), nil
}

// janitor stops feeds that no strategy has read for idleTTL.
func (m *Manager) janitor() {
	defer m.wg.Done()
	t := time.NewTicker(m.idleTTL / 4)
	defer t.Stop()
	for {
		select {
		case <-m.stopCh:
			return
		case <-t.C:
			m.reapIdle()
		}
	}
}

func (m *Manager) reapIdle() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for key, f := range m.feeds {
		if f.idleFor() > m.idleTTL {
			f.Stop()
			delete(m.feeds, key)
			slog.Info("EnOS feed stopped (idle)", "key", key)
		}
	}
}

// Close stops all feeds and the janitor, and waits for their goroutines to exit.
func (m *Manager) Close() {
	m.stopOnce.Do(func() {
		close(m.stopCh)
		m.mu.Lock()
		for key, f := range m.feeds {
			f.Stop()
			delete(m.feeds, key)
		}
		m.mu.Unlock()
	})
	m.wg.Wait()
}
