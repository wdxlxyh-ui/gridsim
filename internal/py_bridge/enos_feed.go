// Package py_bridge provides EnOS data feeds for Python microgrid instances.
package py_bridge

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"gridsim/pkg/enos"
)

// FeedConfig configures an EnOS feed for a Python device.
type FeedConfig struct {
	InstanceID string `json:"instance_id"`
	DeviceKey  string `json:"device_key"`
	// EnOS project and point reference
	ProjectID string `json:"project_id"`
	PointRef  string `json:"point_ref"`
	// Output processing
	OutputMode string  `json:"output_mode"` // direct, min_with_target, max_with_target
	TargetIOA  uint32  `json:"target_ioa"`
	InitValue  float64 `json:"init_value"`
}

// FeedValue represents the latest value from an EnOS feed.
type FeedValue struct {
	Value     float64   `json:"value"`
	Timestamp time.Time `json:"timestamp"`
	Valid     bool      `json:"valid"`
	Error     string    `json:"error,omitempty"`
}

// FeedManager manages EnOS feeds for Python microgrid instances.
// It reuses the global EnOS source and caches the latest values for each subscription.
type FeedManager struct {
	mu          sync.RWMutex
	source      enos.Source
	subscribers map[string]*feedSubscription // key: instanceID/deviceKey
}

type feedSubscription struct {
	config FeedConfig
	value  FeedValue
}

// NewFeedManager creates a new feed manager.
func NewFeedManager(source enos.Source) *FeedManager {
	return &FeedManager{
		source:      source,
		subscribers: make(map[string]*feedSubscription),
	}
}

// Subscribe registers a new EnOS feed.
func (m *FeedManager) Subscribe(cfg FeedConfig) error {
	if m.source == nil {
		return fmt.Errorf("EnOS 功能不可用")
	}
	if cfg.ProjectID == "" || cfg.PointRef == "" {
		return fmt.Errorf("必须指定 EnOS 项目和测点")
	}
	if cfg.OutputMode == "" {
		cfg.OutputMode = "direct"
	}
	if cfg.OutputMode != "direct" && cfg.OutputMode != "min_with_target" && cfg.OutputMode != "max_with_target" {
		return fmt.Errorf("输出模式无效: %s", cfg.OutputMode)
	}

	key := cfg.InstanceID + "/" + cfg.DeviceKey

	m.mu.Lock()
	defer m.mu.Unlock()

	m.subscribers[key] = &feedSubscription{
		config: cfg,
		value: FeedValue{
			Value: cfg.InitValue,
			Valid: false,
		},
	}

	slog.Info("EnOS 数据订阅已注册",
		"instance", cfg.InstanceID,
		"device", cfg.DeviceKey,
		"project", cfg.ProjectID,
		"point", cfg.PointRef,
		"output_mode", cfg.OutputMode)

	return nil
}

// Unsubscribe removes an EnOS feed.
func (m *FeedManager) Unsubscribe(instanceID, deviceKey string) {
	key := instanceID + "/" + deviceKey
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.subscribers, key)
}

// UnsubscribeInstance removes all feeds for an instance.
func (m *FeedManager) UnsubscribeInstance(instanceID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for key := range m.subscribers {
		if len(key) > len(instanceID) && key[:len(instanceID)] == instanceID {
			delete(m.subscribers, key)
		}
	}
}

// GetValue returns the latest value for a feed.
func (m *FeedManager) GetValue(instanceID, deviceKey string) (FeedValue, bool) {
	key := instanceID + "/" + deviceKey
	m.mu.RLock()
	defer m.mu.RUnlock()
	sub, ok := m.subscribers[key]
	if !ok {
		return FeedValue{}, false
	}
	return sub.value, true
}

// GetValues returns all values for an instance.
func (m *FeedManager) GetValues(instanceID string) map[string]FeedValue {
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make(map[string]FeedValue)
	for key, sub := range m.subscribers {
		if len(key) > len(instanceID) && key[:len(instanceID)] == instanceID && key[len(instanceID)] == '/' {
			deviceKey := key[len(instanceID)+1:]
			result[deviceKey] = sub.value
		}
	}
	return result
}

// Update fetches new values from EnOS and updates the cache.
// This is called periodically by the feed service.
func (m *FeedManager) Update(targetValueGetter func(ioa uint32) (float64, bool)) {
	if m.source == nil {
		return
	}

	m.mu.RLock()
	subs := make([]*feedSubscription, 0, len(m.subscribers))
	for _, sub := range m.subscribers {
		subs = append(subs, sub)
	}
	m.mu.RUnlock()

	now := time.Now()
	delay := enos.RealtimeLag // same delay as realtime strategy

	for _, sub := range subs {
		m.updateSubscription(sub, now, delay, targetValueGetter)
	}
}

func (m *FeedManager) updateSubscription(sub *feedSubscription, now time.Time, delay time.Duration, targetValueGetter func(ioa uint32) (float64, bool)) {
	cfg := sub.config

	// Request realtime data
	req := enos.Request{
		ProjectID: cfg.ProjectID,
		PointID:   cfg.PointRef,
		Mode:      enos.ModeRealtime,
	}

	feed, err := m.source.Acquire(req)
	if err != nil {
		m.mu.Lock()
		sub.value = FeedValue{
			Value: sub.value.Value,
			Valid: false,
			Error: err.Error(),
		}
		m.mu.Unlock()
		slog.Warn("EnOS 数据拉取失败",
			"instance", cfg.InstanceID,
			"device", cfg.DeviceKey,
			"error", err)
		return
	}

	tMs := now.Add(-delay).UnixMilli()
	if !feed.Covered(tMs) {
		// No fresh data available yet
		return
	}

	value, ok := feed.Lookup(tMs)
	if !ok {
		return
	}

	// Apply output mode processing
	switch cfg.OutputMode {
	case "min_with_target":
		if cfg.TargetIOA != 0 && targetValueGetter != nil {
			if target, ok := targetValueGetter(cfg.TargetIOA); ok {
				if value > target {
					value = target
				}
			}
		}
	case "max_with_target":
		if cfg.TargetIOA != 0 && targetValueGetter != nil {
			if target, ok := targetValueGetter(cfg.TargetIOA); ok {
				if value < target {
					value = target
				}
			}
		}
	}

	m.mu.Lock()
	sub.value = FeedValue{
		Value:     value,
		Timestamp: now,
		Valid:     true,
	}
	m.mu.Unlock()
}

// MarshalJSON implements json.Marshaler for debugging.
func (m *FeedManager) MarshalJSON() ([]byte, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	type feedInfo struct {
		DeviceKey  string    `json:"device_key"`
		ProjectID  string    `json:"project_id"`
		PointRef   string    `json:"point_ref"`
		OutputMode string    `json:"output_mode"`
		Value      FeedValue `json:"value"`
	}

	infos := make(map[string][]feedInfo)
	for key, sub := range m.subscribers {
		// Parse key: instanceID/deviceKey
		var instanceID, deviceKey string
		for i := 0; i < len(key); i++ {
			if key[i] == '/' {
				instanceID = key[:i]
				deviceKey = key[i+1:]
				break
			}
		}
		if instanceID == "" {
			continue
		}

		if infos[instanceID] == nil {
			infos[instanceID] = []feedInfo{}
		}
		infos[instanceID] = append(infos[instanceID], feedInfo{
			DeviceKey:  deviceKey,
			ProjectID:  sub.config.ProjectID,
			PointRef:   sub.config.PointRef,
			OutputMode: sub.config.OutputMode,
			Value:      sub.value,
		})
	}

	return json.Marshal(infos)
}
