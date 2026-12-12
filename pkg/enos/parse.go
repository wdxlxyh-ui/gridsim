package enos

import (
	"sort"
	"strconv"
	"strings"
	"time"
)

// DataPoint is one timestamped numeric sample.
type DataPoint struct {
	Timestamp int64   `json:"timestamp"` // milliseconds since epoch
	Value     float64 `json:"value"`
}

// ParsePointSamples extracts the samples of pointID from TSDB items.
//
// Three shapes are accepted for the value stored under the point ID key:
//   - scalar: "P": 3.0, timestamp taken from the item (timestamp or localtime)
//   - array:  "P": [{"timestamp": ms, "value": 3.0}, ...]
//   - object: "P": {"timestamp": ms, "value": 3.0}, falling back to the item timestamp
//
// Numeric strings are accepted. Null and non-numeric values are skipped. The result is
// sorted by timestamp and holds one sample per timestamp (the last one wins).
func ParsePointSamples(items []TSDBItem, pointID string) []DataPoint {
	var out []DataPoint
	for _, item := range items {
		raw, ok := item.Points[pointID]
		if !ok {
			continue
		}
		itemTS := item.resolveTimestamp()

		switch v := raw.(type) {
		case []interface{}:
			for _, entry := range v {
				m, ok := entry.(map[string]interface{})
				if !ok {
					continue
				}
				ts := numberAsMillis(m["timestamp"])
				if ts == 0 {
					ts = itemTS
				}
				if val, ok := toFloat(m["value"]); ok && ts > 0 {
					out = append(out, DataPoint{Timestamp: ts, Value: val})
				}
			}
		case map[string]interface{}:
			ts := numberAsMillis(v["timestamp"])
			if ts == 0 {
				ts = itemTS
			}
			if val, ok := toFloat(v["value"]); ok && ts > 0 {
				out = append(out, DataPoint{Timestamp: ts, Value: val})
			}
		default:
			if val, ok := toFloat(raw); ok && itemTS > 0 {
				out = append(out, DataPoint{Timestamp: itemTS, Value: val})
			}
		}
	}
	return normalizeSamples(out)
}

// resolveTimestamp returns the item timestamp in ms. It falls back to parsing localtime
// (CST) when the numeric timestamp is absent. It returns 0 when neither is usable.
func (item TSDBItem) resolveTimestamp() int64 {
	if item.Timestamp > 0 {
		return item.Timestamp
	}
	if item.LocalTime != "" {
		if t, err := time.ParseInLocation(TimeLayout, item.LocalTime, CST); err == nil {
			return t.UnixMilli()
		}
	}
	return 0
}

func numberAsMillis(v interface{}) int64 {
	if f, ok := toFloat(v); ok {
		return int64(f)
	}
	return 0
}

func toFloat(v interface{}) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int64:
		return float64(x), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	return 0, false
}

// normalizeSamples sorts by timestamp and keeps the last sample for each timestamp.
func normalizeSamples(in []DataPoint) []DataPoint {
	if len(in) == 0 {
		return nil
	}
	sort.SliceStable(in, func(i, j int) bool { return in[i].Timestamp < in[j].Timestamp })
	out := in[:0]
	for _, p := range in {
		if n := len(out); n > 0 && out[n-1].Timestamp == p.Timestamp {
			out[n-1] = p
			continue
		}
		out = append(out, p)
	}
	return out
}

// mergeSamples merges two sorted sample lists. On equal timestamps, incoming wins.
// Both inputs must be sorted and unique by timestamp.
func mergeSamples(existing, incoming []DataPoint) []DataPoint {
	if len(incoming) == 0 {
		return existing
	}
	if len(existing) == 0 {
		return append([]DataPoint(nil), incoming...)
	}
	out := make([]DataPoint, 0, len(existing)+len(incoming))
	i, j := 0, 0
	for i < len(existing) && j < len(incoming) {
		switch {
		case existing[i].Timestamp < incoming[j].Timestamp:
			out = append(out, existing[i])
			i++
		case existing[i].Timestamp > incoming[j].Timestamp:
			out = append(out, incoming[j])
			j++
		default:
			out = append(out, incoming[j])
			i++
			j++
		}
	}
	out = append(out, existing[i:]...)
	out = append(out, incoming[j:]...)
	return out
}
