package enos

import (
	"encoding/json"
	"log/slog"
	"os"
	"sort"
	"sync"
	"time"
)

// CacheKey identifies a unique asset-point combination.
type CacheKey struct {
	AssetID string
	PointID string
}

// DataPoint represents a single timestamp-value pair.
type DataPoint struct {
	Timestamp int64   // Milliseconds since epoch
	Value     float64 // Numeric value
}

// Subscription defines what data to fetch from EnOS.
type Subscription struct {
	AssetID  string   `json:"asset_id"`
	PointIDs []string `json:"point_ids"`
}

// ProviderConfig holds configuration for the replay provider.
type ProviderConfig struct {
	Enabled         bool           `json:"enabled"`
	FetchIntervalSec int           `json:"fetch_interval_sec"`
	LookbackSec     int           `json:"lookback_sec"`
	DelaySec        int           `json:"delay_sec"`
	TargetLagSec    int           `json:"target_lag_sec"`
	ReplayStartTime string        `json:"replay_start_time,omitempty"`
	Subscriptions   []Subscription `json:"subscriptions"`
}

// Provider manages data fetching and caching for EnOS replay.
type Provider struct {
	client        *Client
	config        ProviderConfig
	subscriptions []Subscription

	// All unique asset IDs and point IDs for batch queries
	allAssetIDs []string
	allPointIDs []string
	validKeys   map[CacheKey]bool

	// Cache: sorted by timestamp, oldest first
	cache      map[CacheKey][]DataPoint
	timestamps map[CacheKey][]int64
	mu         sync.RWMutex

	// Replay timing
	replayStartMs int64 // Fixed replay anchor (0 = live mode)
	wallStartMs   int64 // Wall clock when provider started

	// Background fetch loop
	running bool
	stopCh  chan struct{}
	wg      sync.WaitGroup

	// Last fetch status
	lastFetchTime time.Time
	lastFetchOK   bool

	// Expire duration (10 minutes)
	expireMs int64
}

// NewProvider creates a new replay provider.
func NewProvider(client *Client, config ProviderConfig) *Provider {
	p := &Provider{
		client:        client,
		config:        config,
		subscriptions: config.Subscriptions,
		validKeys:     make(map[CacheKey]bool),
		cache:         make(map[CacheKey][]DataPoint),
		timestamps:    make(map[CacheKey][]int64),
		stopCh:        make(chan struct{}),
		expireMs:      10 * 60 * 1000, // 10 minutes
	}

	// Collect all unique asset IDs and point IDs
	assetSet := make(map[string]bool)
	pointSet := make(map[string]bool)

	for _, sub := range config.Subscriptions {
		assetSet[sub.AssetID] = true
		for _, pid := range sub.PointIDs {
			pointSet[pid] = true
			p.validKeys[CacheKey{AssetID: sub.AssetID, PointID: pid}] = true
		}
	}

	for aid := range assetSet {
		p.allAssetIDs = append(p.allAssetIDs, aid)
	}
	for pid := range pointSet {
		p.allPointIDs = append(p.allPointIDs, pid)
	}

	// Parse replay start time if provided
	if config.ReplayStartTime != "" {
		if ts, err := parseReplayStartTime(config.ReplayStartTime); err == nil {
			p.replayStartMs = ts
			p.wallStartMs = time.Now().UnixMilli()
			slog.Info("EnOS provider: fixed replay mode", "start", config.ReplayStartTime)
		} else {
			slog.Error("Invalid replay_start_time, using live mode", "error", err)
		}
	}

	return p
}

// parseReplayStartTime parses "2006-01-02 15:04:05" format to milliseconds.
func parseReplayStartTime(s string) (int64, error) {
	t, err := time.ParseInLocation("2006-01-02 15:04:05", s, time.FixedZone("CST", 8*3600))
	if err != nil {
		return 0, err
	}
	return t.UnixMilli(), nil
}

// Start begins the background data fetching loop.
func (p *Provider) Start() {
	if !p.config.Enabled {
		slog.Info("EnOS provider: disabled, not starting")
		return
	}

	p.running = true
	p.wg.Add(1)
	go p.fetchLoop()

	slog.Info("EnOS provider started",
		"assets", len(p.allAssetIDs),
		"points", len(p.allPointIDs),
		"interval_sec", p.config.FetchIntervalSec,
		"lookback_sec", p.config.LookbackSec,
		"delay_sec", p.config.DelaySec,
		"target_lag_sec", p.config.TargetLagSec)
}

// Stop stops the background fetching loop.
func (p *Provider) Stop() {
	if !p.running {
		return
	}
	p.running = false
	close(p.stopCh)
	p.wg.Wait()
	slog.Info("EnOS provider stopped")
}

// fetchLoop runs the periodic data fetching.
func (p *Provider) fetchLoop() {
	defer p.wg.Done()

	// Initial fetch
	p.doFetch()

	ticker := time.NewTicker(time.Duration(p.config.FetchIntervalSec) * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-p.stopCh:
			return
		case <-ticker.C:
			if !p.running {
				return
			}
			p.doFetch()
		}
	}
}

// doFetch performs a single data fetch from EnOS.
func (p *Provider) doFetch() {
	now := time.Now()

	// Calculate query window
	var endTime time.Time
	if p.replayStartMs > 0 {
		// Fixed replay mode: query historical timeline
		replayNow := p.replayClock()
		endTime = time.UnixMilli(replayNow).Add(-time.Duration(p.config.DelaySec) * time.Second)
	} else {
		// Live mode: query recent data
		endTime = now.Add(-time.Duration(p.config.DelaySec) * time.Second)
	}

	startTime := endTime.Add(-time.Duration(p.config.LookbackSec) * time.Second)
	startStr := startTime.Format("2006-01-02 15:04:05")
	endStr := endTime.Format("2006-01-02 15:04:05")

	slog.Debug("EnOS provider fetching",
		"start", startStr,
		"end", endStr,
		"assets", len(p.allAssetIDs),
		"points", len(p.allPointIDs))

	// Build comma-separated lists
	assetIDs := stringsJoin(p.allAssetIDs, ",")
	pointIDs := stringsJoin(p.allPointIDs, ",")

	resp, err := p.client.GetAIData(assetIDs, pointIDs, startStr, endStr, 10000)
	if err != nil {
		slog.Error("EnOS provider fetch failed", "error", err)
		p.lastFetchOK = false
		return
	}

	// Check response status
	statusCode := resp.Code
	if statusCode == 0 && resp.Status != 0 {
		statusCode = resp.Status
	}
	if statusCode != 0 {
		slog.Warn("EnOS provider fetch error", "code", statusCode, "msg", resp.Msg)
		p.lastFetchOK = false
		return
	}

	items := resp.Data.Items
	if len(items) == 0 {
		slog.Debug("EnOS provider: no data returned")
		p.lastFetchOK = true
		return
	}

	// Parse and merge data
	newData := p.parseItems(items)
	if len(newData) == 0 {
		slog.Debug("EnOS provider: no valid data points parsed")
		p.lastFetchOK = true
		return
	}

	p.mergeData(newData, endTime.UnixMilli())
	p.lastFetchTime = now
	p.lastFetchOK = true

	// Log cache stats
	stats := p.GetCacheStats()
	slog.Info("EnOS provider fetch complete",
		"items", len(items),
		"new_points", countDataPoints(newData),
		"cache_keys", len(stats))
}

// parseItems extracts data points from TSDB response.
func (p *Provider) parseItems(items []TSDBItem) map[CacheKey][]DataPoint {
	result := make(map[CacheKey][]DataPoint)

	for _, item := range items {
		assetID := item.AssetID

		for pointID, rawValue := range item.Points {
			key := CacheKey{AssetID: assetID, PointID: pointID}
			if !p.validKeys[key] {
				continue
			}

			// Try to extract timestamp and value
			var timestamp int64
			var value float64
			var ok bool

			// Handle different response formats
			switch v := rawValue.(type) {
			case []interface{}:
				// Format: [{timestamp, value}, ...]
				for _, entry := range v {
					if m, ok := entry.(map[string]interface{}); ok {
						if ts, ok := m["timestamp"].(float64); ok {
							timestamp = int64(ts)
						}
						if val, ok := m["value"].(float64); ok {
							value = val
							ok = true
						}
						if ok && timestamp > 0 {
							result[key] = append(result[key], DataPoint{Timestamp: timestamp, Value: value})
						}
					}
				}

			case float64:
				// Scalar value with timestamp at item level
				timestamp = item.Timestamp
				if timestamp == 0 && item.LocalTime != "" {
					// Parse local time string
					if t, err := time.ParseInLocation("2006-01-02 15:04:05", item.LocalTime, time.FixedZone("CST", 8*3600)); err == nil {
						timestamp = t.UnixMilli()
					}
				}
				value = v
				ok = true
				if timestamp > 0 {
					result[key] = append(result[key], DataPoint{Timestamp: timestamp, Value: value})
				}

			case map[string]interface{}:
				// Object with value and quality
				if val, ok := v["value"].(float64); ok {
					value = val
				}
				if ts, ok := v["timestamp"].(float64); ok {
					timestamp = int64(ts)
				}
				if timestamp == 0 {
					timestamp = item.Timestamp
				}
				if timestamp > 0 && ok {
					result[key] = append(result[key], DataPoint{Timestamp: timestamp, Value: value})
				}
			}
		}
	}

	// Sort each key's data by timestamp
	for key := range result {
		sort.Slice(result[key], func(i, j int) bool {
			return result[key][i].Timestamp < result[key][j].Timestamp
		})
	}

	return result
}

// mergeData merges new data into cache and expires old entries.
func (p *Provider) mergeData(newData map[CacheKey][]DataPoint, referenceTimeMs int64) {
	if referenceTimeMs == 0 {
		referenceTimeMs = time.Now().UnixMilli()
	}
	cutoffMs := referenceTimeMs - p.expireMs

	p.mu.Lock()
	defer p.mu.Unlock()

	for key, newPoints := range newData {
		if len(newPoints) == 0 {
			continue
		}

		existing := p.cache[key]
		mergedMap := make(map[int64]float64)

		// Add existing points
		for _, dp := range existing {
			mergedMap[dp.Timestamp] = dp.Value
		}

		// Add/overwrite with new points
		for _, dp := range newPoints {
			mergedMap[dp.Timestamp] = dp.Value
		}

		// Sort and filter
		var sorted []DataPoint
		var timestamps []int64
		for ts, val := range mergedMap {
			sorted = append(sorted, DataPoint{Timestamp: ts, Value: val})
		}
		sort.Slice(sorted, func(i, j int) bool {
			return sorted[i].Timestamp < sorted[j].Timestamp
		})

		// Expire old data, but keep at least one point
		if len(sorted) > 0 {
			var fresh []DataPoint
			for _, dp := range sorted {
				if dp.Timestamp >= cutoffMs {
					fresh = append(fresh, dp)
				}
			}
			if len(fresh) == 0 {
				fresh = sorted[len(sorted)-1:] // Keep last
			}
			sorted = fresh
		}

		p.cache[key] = sorted
		for _, dp := range sorted {
			timestamps = append(timestamps, dp.Timestamp)
		}
		p.timestamps[key] = timestamps
	}
}

// replayClock returns current replay time in milliseconds.
func (p *Provider) replayClock() int64 {
	if p.replayStartMs == 0 {
		// Live mode: wall clock minus target lag
		return time.Now().UnixMilli() - int64(p.config.TargetLagSec)*1000
	}
	// Fixed replay mode: elapsed since wall start
	elapsed := time.Now().UnixMilli() - p.wallStartMs
	return p.replayStartMs + elapsed
}

// earliestDataMs returns the earliest timestamp across all caches.
func (p *Provider) earliestDataMs() int64 {
	p.mu.RLock()
	defer p.mu.RUnlock()

	var earliest int64
	for _, tsList := range p.timestamps {
		if len(tsList) > 0 {
			if earliest == 0 || tsList[0] < earliest {
				earliest = tsList[0]
			}
		}
	}
	return earliest
}

// latestDataMs returns the latest timestamp across all caches.
func (p *Provider) latestDataMs() int64 {
	p.mu.RLock()
	defer p.mu.RUnlock()

	var latest int64
	for _, tsList := range p.timestamps {
		if len(tsList) > 0 {
			if tsList[len(tsList)-1] > latest {
				latest = tsList[len(tsList)-1]
			}
		}
	}
	return latest
}

// ReplayNowMs returns current replay time, clamped to available data range.
func (p *Provider) ReplayNowMs() int64 {
	targetMs := p.replayClock()

	earliest := p.earliestDataMs()
	latest := p.latestDataMs()

	if earliest == 0 || latest == 0 {
		return 0 // No data yet
	}

	if targetMs > latest {
		return latest // Clamp to newest
	}
	if targetMs < earliest {
		return earliest // Clamp to oldest
	}

	return targetMs
}

// GetValue retrieves the current replay value for a specific asset-point.
// Returns the value at or before currentTimeMs (hold-last-value).
func (p *Provider) GetValue(assetID, pointID string, currentTimeMs int64) (float64, bool) {
	key := CacheKey{AssetID: assetID, PointID: pointID}

	p.mu.RLock()
	defer p.mu.RUnlock()

	timestamps, ok := p.timestamps[key]
	if !ok || len(timestamps) == 0 {
		return 0, false
	}

	cache, ok := p.cache[key]
	if !ok || len(cache) == 0 {
		return 0, false
	}

	// Binary search: find last timestamp <= currentTimeMs
	idx := sort.Search(len(timestamps), func(i int) bool {
		return timestamps[i] > currentTimeMs
	}) - 1

	if idx < 0 {
		// Before first data point, return earliest value
		return cache[0].Value, true
	}

	return cache[idx].Value, true
}

// GetCacheStats returns statistics about cached data.
func (p *Provider) GetCacheStats() map[CacheKey]map[string]interface{} {
	p.mu.RLock()
	defer p.mu.RUnlock()

	stats := make(map[CacheKey]map[string]interface{})
	for key, cache := range p.cache {
		if len(cache) > 0 {
			stats[key] = map[string]interface{}{
				"count":      len(cache),
				"earliest":   time.UnixMilli(cache[0].Timestamp).Format("15:04:05"),
				"latest":     time.UnixMilli(cache[len(cache)-1].Timestamp).Format("15:04:05"),
				"last_value": cache[len(cache)-1].Value,
			}
		}
	}
	return stats
}

// IsRunning returns whether the provider is running.
func (p *Provider) IsRunning() bool {
	return p.running
}

// LastFetchTime returns the time of last successful fetch.
func (p *Provider) LastFetchTime() time.Time {
	return p.lastFetchTime
}

// LastFetchOK returns whether the last fetch was successful.
func (p *Provider) LastFetchOK() bool {
	return p.lastFetchOK
}

// Helper functions

func stringsJoin(strs []string, sep string) string {
	if len(strs) == 0 {
		return ""
	}
	result := strs[0]
	for i := 1; i < len(strs); i++ {
		result += sep + strs[i]
	}
	return result
}

func countDataPoints(data map[CacheKey][]DataPoint) int {
	var count int
	for _, points := range data {
		count += len(points)
	}
	return count
}

// LoadProviderConfig loads provider configuration from JSON file.
func LoadProviderConfig(path string) (*ProviderConfig, error) {
	data, err := osReadFile(path)
	if err != nil {
		return nil, err
	}

	var config ProviderConfig
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, err
	}

	// Set defaults
	if config.FetchIntervalSec == 0 {
		config.FetchIntervalSec = 60
	}
	if config.LookbackSec == 0 {
		config.LookbackSec = 120
	}
	if config.TargetLagSec == 0 {
		config.TargetLagSec = 120
	}

	return &config, nil
}

// osReadFile is aliased to avoid import cycle in tests
var osReadFile = os.ReadFile
