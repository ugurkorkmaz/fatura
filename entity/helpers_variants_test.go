package entity

import (
	"encoding/json"
	"math"
	"testing"
)

func TestPortalFieldHelperVariants(t *testing.T) {
	if text, ok := portalString("x"); !ok || text != "x" {
		t.Errorf("portalString string = %q, %v", text, ok)
	}
	if text, ok := portalString(json.Number("42")); !ok || text != "42" {
		t.Errorf("portalString int json.Number = %q, %v", text, ok)
	}
	if text, ok := portalString(json.Number("1.25")); !ok || text != "1.25" {
		t.Errorf("portalString float json.Number = %q, %v", text, ok)
	}
	if text, ok := portalString(json.Number("bad")); !ok || text != "bad" {
		t.Errorf("portalString bad json.Number = %q, %v", text, ok)
	}
	if text, ok := portalString(float32(1.5)); !ok || text != "1.5" {
		t.Errorf("portalString float32 = %q, %v", text, ok)
	}
	for _, value := range []any{int(1), int64(2), int32(3), uint(4), uint64(5)} {
		if _, ok := portalString(value); !ok {
			t.Errorf("portalString(%T) should be accepted", value)
		}
	}
	for _, value := range []any{true, false, struct{}{}, nil} {
		if _, ok := portalString(value); ok {
			t.Errorf("portalString(%T) should be rejected", value)
		}
	}

	if got := numValue(json.Number("3.5"), 9); got != 3.5 {
		t.Errorf("numValue json.Number = %v", got)
	}
	if got := numValue(json.Number("bad"), 9); got != 9 {
		t.Errorf("numValue bad json.Number = %v", got)
	}
	if got := numValue(math.Inf(1), 9); got != 9 {
		t.Errorf("numValue inf = %v", got)
	}
	if got := numValue(float32(2.5), 9); got != 2.5 {
		t.Errorf("numValue float32 = %v", got)
	}
	for _, tc := range []struct {
		value any
		want  float64
	}{
		{int(1), 1}, {int64(2), 2}, {int32(3), 3}, {uint(4), 4}, {uint64(5), 5},
		{"1.234,56", 1234.56}, {"", 9}, {"abc", 9}, {"NaN", 9}, {true, 9},
	} {
		if got := numValue(tc.value, 9); got != tc.want {
			t.Errorf("numValue(%#v) = %v, want %v", tc.value, got, tc.want)
		}
	}
	if got := strValue(json.Number("7"), "x"); got != "7" {
		t.Errorf("strValue = %q", got)
	}
	if got := strValue(true, "fallback"); got != "fallback" {
		t.Errorf("strValue bool = %q", got)
	}
	raw := map[string]any{"n": json.Number("8"), "b": true}
	if got := strField(raw, "n", "x"); got != "8" {
		t.Errorf("strField number = %q", got)
	}
	if got := strField(raw, "b", "fallback"); got != "fallback" {
		t.Errorf("strField bool = %q", got)
	}
	if got := strField(raw, "missing", "fallback"); got != "fallback" {
		t.Errorf("strField missing = %q", got)
	}
	if got := numField(raw, "n", 9); got != 8 {
		t.Errorf("numField = %v", got)
	}
	if got := numField(raw, "missing", 9); got != 9 {
		t.Errorf("numField missing = %v", got)
	}

	m := map[string]any{"a": 1}
	if got := asRawMap(m); got["a"] != 1 {
		t.Errorf("asRawMap = %#v", got)
	}
	var nilMap map[string]any
	if got := asRawMap(nilMap); len(got) != 0 {
		t.Errorf("asRawMap nil = %#v", got)
	}
	if got := asRawMap("x"); len(got) != 0 {
		t.Errorf("asRawMap string = %#v", got)
	}
	if got := asRawSlice([]any{1}); len(got) != 1 {
		t.Errorf("asRawSlice = %#v", got)
	}
	if got := asRawSlice("x"); got != nil {
		t.Errorf("asRawSlice string = %#v", got)
	}
	if got := NormalizeSummaryDate(nil); got == "" {
		t.Error("NormalizeSummaryDate(nil) should default to today")
	}
	if got := NormalizeSummaryDate(true); got == "" {
		t.Error("NormalizeSummaryDate(bool) should default to today")
	}
	if got := NormalizeSummaryDate(json.Number("2026")); got != "2026" {
		t.Errorf("NormalizeSummaryDate(number) = %q", got)
	}
	if _, err := decodeRawObject([]byte("null")); err != nil {
		t.Errorf("decodeRawObject(null): %v", err)
	}
	if rawObject, err := decodeRawObject([]byte(`{"x":1}`)); err != nil || rawObject["x"] == nil {
		t.Errorf("decodeRawObject = %#v, %v", rawObject, err)
	}
	if _, err := decodeRawObject([]byte(`[1]`)); err == nil {
		t.Error("decodeRawObject array should fail")
	}
}
