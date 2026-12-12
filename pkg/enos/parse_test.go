package enos

import (
	"encoding/json"
	"testing"
)

func mustItems(t *testing.T, raw string) []TSDBItem {
	t.Helper()
	var resp struct {
		Items []TSDBItem `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		t.Fatalf("unmarshal items: %v", err)
	}
	return resp.Items
}

// The shape EnOS returns for a scalar point: value next to assetId, timestamp and localtime.
// This is the real shape captured from the platform on 2026-12-13.
func TestParseScalarShapeFromRealResponse(t *testing.T) {
	items := mustItems(t, `{"items":[
		{"RTU.HPPC_Wind_TheoryPW":3.0,"assetId":"8nspkDLk","timestamp":1797100672187,"localtime":"2026-12-13 02:37:52"},
		{"RTU.HPPC_Wind_TheoryPW":3.5,"assetId":"8nspkDLk","timestamp":1797100732210,"localtime":"2026-12-13 02:38:52"}
	]}`)
	got := ParsePointSamples(items, "RTU.HPPC_Wind_TheoryPW")
	want := []DataPoint{{1797100672187, 3.0}, {1797100732210, 3.5}}
	assertSamples(t, got, want)
}

// Regression: the array form used to be dropped silently by a shadowed `ok` variable.
func TestParseArrayShapeIsNotDropped(t *testing.T) {
	items := mustItems(t, `{"items":[
		{"P1":[{"timestamp":1000,"value":1.5},{"timestamp":2000,"value":2.5}],"assetId":"A"}
	]}`)
	got := ParsePointSamples(items, "P1")
	assertSamples(t, got, []DataPoint{{1000, 1.5}, {2000, 2.5}})
}

func TestParseArrayEntryWithoutTimestampUsesItemTimestamp(t *testing.T) {
	items := mustItems(t, `{"items":[
		{"P1":[{"value":7}],"assetId":"A","timestamp":5000}
	]}`)
	assertSamples(t, ParsePointSamples(items, "P1"), []DataPoint{{5000, 7}})
}

func TestParseObjectShape(t *testing.T) {
	items := mustItems(t, `{"items":[
		{"P1":{"timestamp":3000,"value":9.25},"assetId":"A","timestamp":1}
	]}`)
	assertSamples(t, ParsePointSamples(items, "P1"), []DataPoint{{3000, 9.25}})
}

func TestParseObjectWithoutTimestampFallsBackToItem(t *testing.T) {
	items := mustItems(t, `{"items":[
		{"P1":{"value":4},"assetId":"A","timestamp":8000}
	]}`)
	assertSamples(t, ParsePointSamples(items, "P1"), []DataPoint{{8000, 4}})
}

func TestParseLocalTimeFallbackIsCST(t *testing.T) {
	items := mustItems(t, `{"items":[
		{"P1":1.25,"assetId":"A","localtime":"2026-12-13 02:37:52"}
	]}`)
	got := ParsePointSamples(items, "P1")
	// 2026-12-13 02:37:52 CST == 2026-12-12 18:37:52 UTC
	want := int64(1797100672000)
	if len(got) != 1 || got[0].Timestamp != want || got[0].Value != 1.25 {
		t.Fatalf("localtime fallback: got %+v, want ts %d value 1.25", got, want)
	}
}

func TestParseSkipsNullNonNumericAndMissingPoint(t *testing.T) {
	items := mustItems(t, `{"items":[
		{"P1":null,"assetId":"A","timestamp":1000},
		{"P1":"abc","assetId":"A","timestamp":2000},
		{"P2":5,"assetId":"A","timestamp":3000},
		{"P1":6,"assetId":"A","timestamp":4000}
	]}`)
	assertSamples(t, ParsePointSamples(items, "P1"), []DataPoint{{4000, 6}})
}

func TestParseNumericStringValue(t *testing.T) {
	items := mustItems(t, `{"items":[{"P1":"12.5","assetId":"A","timestamp":1000}]}`)
	assertSamples(t, ParsePointSamples(items, "P1"), []DataPoint{{1000, 12.5}})
}

func TestParseSortsAndKeepsLastForDuplicateTimestamp(t *testing.T) {
	items := mustItems(t, `{"items":[
		{"P1":3,"assetId":"A","timestamp":3000},
		{"P1":1,"assetId":"A","timestamp":1000},
		{"P1":2,"assetId":"A","timestamp":2000},
		{"P1":22,"assetId":"A","timestamp":2000}
	]}`)
	assertSamples(t, ParsePointSamples(items, "P1"), []DataPoint{{1000, 1}, {2000, 22}, {3000, 3}})
}

func TestParseItemWithoutAnyTimestampIsSkipped(t *testing.T) {
	items := mustItems(t, `{"items":[{"P1":1,"assetId":"A"}]}`)
	if got := ParsePointSamples(items, "P1"); len(got) != 0 {
		t.Fatalf("expected no samples, got %+v", got)
	}
}

func TestTSDBItemSplitsMetadataFromPointKeys(t *testing.T) {
	items := mustItems(t, `{"items":[{"RTU.X":3,"assetId":"8nspkDLk","timestamp":1797100672187,"localtime":"2026-12-13 02:37:52"}]}`)
	it := items[0]
	if it.AssetID != "8nspkDLk" || it.Timestamp != 1797100672187 || it.LocalTime != "2026-12-13 02:37:52" {
		t.Fatalf("metadata not parsed: %+v", it)
	}
	if len(it.Points) != 1 || it.Points["RTU.X"] != 3.0 {
		t.Fatalf("points not split: %+v", it.Points)
	}
}

func TestMergeSamplesIncomingWinsOnEqualTimestamp(t *testing.T) {
	existing := []DataPoint{{1000, 1}, {2000, 2}, {4000, 4}}
	incoming := []DataPoint{{2000, 20}, {3000, 3}, {5000, 5}}
	got := mergeSamples(existing, incoming)
	assertSamples(t, got, []DataPoint{{1000, 1}, {2000, 20}, {3000, 3}, {4000, 4}, {5000, 5}})
}

func TestMergeSamplesEmptySides(t *testing.T) {
	a := []DataPoint{{1000, 1}}
	assertSamples(t, mergeSamples(nil, a), a)
	assertSamples(t, mergeSamples(a, nil), a)
}

func assertSamples(t *testing.T, got, want []DataPoint) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("len: got %d (%+v), want %d (%+v)", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("sample %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}
