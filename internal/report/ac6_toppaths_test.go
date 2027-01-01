// AC#6: top_paths ordering and shape.
// `top_paths` is a list of {"path", "requests", "bytes"}, one per path, the
// most requests first, equal counts in ascending byte order of the path.
// Requests without a path are not in it.
package report

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"tally/internal/logline"
)

func TestTopPathsOrderingAndShape(t *testing.T) {
	ts := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	agg := New(10, Filter{})

	add := func(path string, status int, size int64) {
		agg.Add(logline.Entry{Time: ts, Method: "GET", Path: path, HasPath: path != "", Status: status, Bytes: size})
	}
	add("/a", 200, 10)
	add("/a", 200, 20)
	add("/B", 200, 1)
	add("/B", 200, 2)
	add("/c", 200, 100)
	add("/c", 200, 100)
	add("/c", 200, 100)
	add("/z", 200, 7)
	add("", 200, 999) // no path: must not appear

	var buf bytes.Buffer
	if err := WriteJSON(&buf, agg.Report()); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	var obj struct {
		TopPaths []map[string]any `json:"top_paths"`
	}
	if err := json.Unmarshal(buf.Bytes(), &obj); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	want := []struct {
		path     string
		requests float64
		bytes    float64
	}{
		{"/c", 3, 300},
		{"/B", 2, 3},
		{"/a", 2, 30},
		{"/z", 1, 7},
	}
	if len(obj.TopPaths) != 4 {
		t.Fatalf("top_paths length = %d, want 4: %v", len(obj.TopPaths), obj.TopPaths)
	}
	for i, w := range want {
		e := obj.TopPaths[i]
		if len(e) != 3 {
			t.Errorf("entry %d has %d keys, want exactly 3 (path, requests, bytes): %v", i, len(e), e)
		}
		if e["path"] != w.path {
			t.Errorf("entry %d path = %v, want %q", i, e["path"], w.path)
		}
		if e["requests"] != w.requests {
			t.Errorf("entry %d requests = %v, want %v", i, e["requests"], w.requests)
		}
		if e["bytes"] != w.bytes {
			t.Errorf("entry %d bytes = %v, want %v", i, e["bytes"], w.bytes)
		}
	}
}

func TestTopPathsEmptyIsEmptyList(t *testing.T) {
	agg := New(10, Filter{})
	var buf bytes.Buffer
	if err := WriteJSON(&buf, agg.Report()); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(buf.Bytes(), &obj); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got := string(obj["top_paths"]); got != "[]" {
		t.Errorf("top_paths = %s, want []", got)
	}
}
