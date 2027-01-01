// AC#7: `largest` and `slowest` are lists of single requests as
// {"time","method","path","status","bytes","seconds"}. `time` is in UTC in the
// form 2027-03-01T09:00:00Z. `seconds` is the request time as a number, or null
// when the line has none. `largest` is ordered by size, largest first; `slowest`
// by request time, longest first, and holds only requests that have one.
// Requests without a path are in neither. Equal values keep the order of the input.
package report

import (
	"bytes"
	"encoding/json"
	"testing"
)

func ac7Build(t *testing.T, a *Aggregator) map[string]any {
	t.Helper()
	var buf bytes.Buffer
	if err := WriteJSON(&buf, a.Report()); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return m
}

func ac7Paths(t *testing.T, m map[string]any, key string) []string {
	t.Helper()
	list, ok := m[key].([]any)
	if !ok {
		t.Fatalf("%s is not a list: %#v", key, m[key])
	}
	var out []string
	for _, e := range list {
		out = append(out, e.(map[string]any)["path"].(string))
	}
	return out
}

func TestAC7LargestSlowestShapeAndUTC(t *testing.T) {
	a := New(DefaultTop, Filter{})
	a.Add(entry(t, ts0, req("GET", "/a"), 200, "512", "0.25"))
	m := ac7Build(t, a)
	for _, key := range []string{"largest", "slowest"} {
		list := m[key].([]any)
		if len(list) != 1 {
			t.Fatalf("%s: got %d entries, want 1", key, len(list))
		}
		e := list[0].(map[string]any)
		if len(e) != 6 {
			t.Errorf("%s: got %d keys, want 6: %v", key, len(e), e)
		}
		if e["time"] != "2027-03-01T09:00:00Z" {
			t.Errorf("%s time = %v, want 2027-03-01T09:00:00Z", key, e["time"])
		}
		if e["method"] != "GET" || e["path"] != "/a" {
			t.Errorf("%s method/path = %v %v", key, e["method"], e["path"])
		}
		if e["status"] != float64(200) || e["bytes"] != float64(512) || e["seconds"] != 0.25 {
			t.Errorf("%s status/bytes/seconds = %v %v %v", key, e["status"], e["bytes"], e["seconds"])
		}
	}
}

func TestAC7OrderingNullSecondsAndNoPath(t *testing.T) {
	a := New(DefaultTop, Filter{})
	a.Add(entry(t, ts0, req("GET", "/small"), 200, "10", "1.0"))
	a.Add(entry(t, ts0, req("GET", "/big"), 200, "900", ""))
	a.Add(entry(t, ts0, req("GET", "/mid1"), 200, "100", "3.5"))
	a.Add(entry(t, ts0, req("GET", "/mid2"), 200, "100", "3.5"))
	a.Add(entry(t, ts0, "-", 200, "5000", "99"))
	m := ac7Build(t, a)

	gotL := ac7Paths(t, m, "largest")
	wantL := []string{"/big", "/mid1", "/mid2", "/small"}
	if len(gotL) != len(wantL) {
		t.Fatalf("largest = %v, want %v", gotL, wantL)
	}
	for i := range wantL {
		if gotL[i] != wantL[i] {
			t.Errorf("largest = %v, want %v", gotL, wantL)
			break
		}
	}
	gotS := ac7Paths(t, m, "slowest")
	wantS := []string{"/mid1", "/mid2", "/small"}
	if len(gotS) != len(wantS) {
		t.Fatalf("slowest = %v, want %v", gotS, wantS)
	}
	for i := range wantS {
		if gotS[i] != wantS[i] {
			t.Errorf("slowest = %v, want %v", gotS, wantS)
			break
		}
	}
	for _, e := range m["largest"].([]any) {
		em := e.(map[string]any)
		if em["path"] == "/big" {
			if v, present := em["seconds"]; !present || v != nil {
				t.Errorf("seconds = %v (present=%v), want null", v, present)
			}
		}
	}
}
