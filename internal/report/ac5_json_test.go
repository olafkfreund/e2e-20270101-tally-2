// AC#5: JSON output keys, status object, error_rate rounding.
//
// With `--format json` the output is one JSON object with exactly these keys:
// requests, invalid, bytes, status, error_rate, top_paths, largest, slowest.
// `status` is an object with all of 1xx..5xx, each a count. `error_rate` is the
// percentage of 5xx requests rounded to two decimals, and 0 when there are no
// requests. An empty list is `[]`.
package report

import (
	"bytes"
	"encoding/json"
	"sort"
	"testing"
)

func decodeJSONReport(t *testing.T, r Report) (map[string]json.RawMessage, string) {
	t.Helper()
	var buf bytes.Buffer
	if err := WriteJSON(&buf, r); err != nil {
		t.Fatalf("WriteJSON returned error: %v", err)
	}
	raw := buf.String()
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		t.Fatalf("output is not one JSON object: %v\n%s", err, raw)
	}
	return obj, raw
}

func TestWriteJSONEmptyReportShape(t *testing.T) {
	obj, _ := decodeJSONReport(t, Report{})

	gotKeys := make([]string, 0, len(obj))
	for k := range obj {
		gotKeys = append(gotKeys, k)
	}
	sort.Strings(gotKeys)
	wantKeys := []string{"bytes", "error_rate", "invalid", "largest", "requests", "slowest", "status", "top_paths"}
	if len(gotKeys) != len(wantKeys) {
		t.Fatalf("keys = %v, want %v", gotKeys, wantKeys)
	}
	for i := range wantKeys {
		if gotKeys[i] != wantKeys[i] {
			t.Fatalf("keys = %v, want %v", gotKeys, wantKeys)
		}
	}

	var status map[string]int
	if err := json.Unmarshal(obj["status"], &status); err != nil {
		t.Fatalf("status is not an object of counts: %v", err)
	}
	for _, k := range []string{"1xx", "2xx", "3xx", "4xx", "5xx"} {
		v, ok := status[k]
		if !ok {
			t.Errorf("status missing key %q", k)
		}
		if v != 0 {
			t.Errorf("status[%q] = %d, want 0", k, v)
		}
	}
	if len(status) != 5 {
		t.Errorf("status has %d keys, want 5", len(status))
	}

	if got := string(obj["error_rate"]); got != "0" {
		t.Errorf("error_rate = %s, want 0", got)
	}
	for _, k := range []string{"top_paths", "largest", "slowest"} {
		if got := string(bytes.TrimSpace(obj[k])); got != "[]" {
			t.Errorf("%s = %s, want []", k, got)
		}
	}
}

func TestWriteJSONErrorRateRounding(t *testing.T) {
	cases := []struct {
		name     string
		requests int
		fiveXX   int
		want     float64
	}{
		{"one of three", 3, 1, 33.33},
		{"two of three", 3, 2, 66.67},
		{"none", 4, 0, 0},
		{"all", 2, 2, 100},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := Report{Requests: int64(c.requests)}
			r.Status[4] = int64(c.fiveXX)
			r.Status[1] = int64(c.requests - c.fiveXX)
			obj, raw := decodeJSONReport(t, r)
			var got float64
			if err := json.Unmarshal(obj["error_rate"], &got); err != nil {
				t.Fatalf("error_rate not a number: %v\n%s", err, raw)
			}
			if got != c.want {
				t.Errorf("error_rate = %v, want %v", got, c.want)
			}
			var n int
			if err := json.Unmarshal(obj["requests"], &n); err != nil || n != c.requests {
				t.Errorf("requests = %s, want %d", obj["requests"], c.requests)
			}
		})
	}
}
