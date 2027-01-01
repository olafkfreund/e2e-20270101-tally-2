package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

// specReport is the report of the example in the spec (AC10).
func specReport(t *testing.T) Report {
	t.Helper()
	a := New(DefaultTop, Filter{})
	a.Add(entry(t, "01/Mar/2027:10:00:00 +0100", req("GET", "/a"), 200, "500", ""))
	a.Add(entry(t, "01/Mar/2027:10:00:01 +0100", req("GET", "/a?x=1"), 200, "100", ""))
	a.Add(entry(t, "01/Mar/2027:10:00:02 +0100", req("POST", "/b"), 500, "100", "1.5"))
	r := a.Report()
	// The spec example shows one entry in largest.
	r.Largest = r.Largest[:1]
	return r
}

func TestWriteTextSpecExample(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteText(&buf, specReport(t)); err != nil {
		t.Fatal(err)
	}
	want := "requests: 3\n" +
		"invalid: 0\n" +
		"bytes: 700\n" +
		"status: 1xx=0 2xx=2 3xx=0 4xx=0 5xx=1\n" +
		"error_rate: 33.33%\n" +
		"top paths:\n" +
		"  2 600 /a\n" +
		"  1 100 /b\n" +
		"largest:\n" +
		"  500 200 GET /a 2027-03-01T09:00:00Z\n" +
		"slowest:\n" +
		"  1.500 500 POST /b 2027-03-01T09:00:02Z\n"
	if got := buf.String(); got != want {
		t.Errorf("text output:\n%s\nwant:\n%s", got, want)
	}
}

func TestWriteTextEmpty(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteText(&buf, New(DefaultTop, Filter{}).Report()); err != nil {
		t.Fatal(err)
	}
	want := "requests: 0\n" +
		"invalid: 0\n" +
		"bytes: 0\n" +
		"status: 1xx=0 2xx=0 3xx=0 4xx=0 5xx=0\n" +
		"error_rate: 0.00%\n" +
		"top paths:\n" +
		"largest:\n" +
		"slowest:\n"
	if got := buf.String(); got != want {
		t.Errorf("text output:\n%s\nwant:\n%s", got, want)
	}
}

func TestWriteTextNumbers(t *testing.T) {
	when := time.Date(2027, 3, 1, 10, 0, 0, 0, time.FixedZone("", 3600))
	r := Report{
		Requests: 1,
		Status:   [5]int64{0, 1, 0, 0, 0},
		Slowest: []Request{
			{Time: when, Method: "GET", Path: "/x", Status: 200, Seconds: 2, HasSeconds: true},
			{Time: when, Method: "GET", Path: "/y", Status: 200, Seconds: 0.0625, HasSeconds: true},
		},
	}
	var buf bytes.Buffer
	if err := WriteText(&buf, r); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	for _, want := range []string{
		"error_rate: 0.00%\n",
		"  2.000 200 GET /x 2027-03-01T09:00:00Z\n",
		"  0.062 200 GET /y 2027-03-01T09:00:00Z\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q:\n%s", want, got)
		}
	}
}

func TestWriteTextEscapesControlBytes(t *testing.T) {
	when := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	path := "/a\x1b[31m\tb\x7f\x00é"
	r := Report{
		Requests: 1,
		TopPaths: []PathCount{{Path: path, Requests: 1, Bytes: 5}},
		Largest:  []Request{{Time: when, Method: "G\nT", Path: path, Status: 200, Bytes: 5}},
		Slowest:  []Request{{Time: when, Method: "G\rT", Path: path, Status: 200, Bytes: 5, Seconds: 1, HasSeconds: true}},
	}
	var buf bytes.Buffer
	if err := WriteText(&buf, r); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	esc := `/a\x1b[31m\x09b\x7f\x00é`
	for _, want := range []string{
		"  1 5 " + esc + "\n",
		"  5 200 G\\x0aT " + esc + " 2027-03-01T09:00:00Z\n",
		"  1.000 200 G\\x0dT " + esc + " 2027-03-01T09:00:00Z\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q:\n%s", want, got)
		}
	}
	for i := 0; i < len(got); i++ {
		if c := got[i]; (c < 0x20 && c != '\n') || c == 0x7f {
			t.Fatalf("output holds control byte %#x:\n%q", c, got)
		}
	}
}

func TestEscape(t *testing.T) {
	tests := map[string]string{
		"":          "",
		"/plain":    "/plain",
		"\x00":      `\x00`,
		"\x1f\x20":  `\x1f `,
		"a\x7fb":    `a\x7fb`,
		`back\"sl`:  `back\"sl`,
		"\xff\x80~": "\xff\x80~",
	}
	for in, want := range tests {
		if got := escape(in); got != want {
			t.Errorf("escape(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWriteJSONSpecExample(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteJSON(&buf, specReport(t)); err != nil {
		t.Fatal(err)
	}
	want := `{"requests":3,"invalid":0,"bytes":700,` +
		`"status":{"1xx":0,"2xx":2,"3xx":0,"4xx":0,"5xx":1},` +
		`"error_rate":33.33,` +
		`"top_paths":[{"path":"/a","requests":2,"bytes":600},{"path":"/b","requests":1,"bytes":100}],` +
		`"largest":[{"time":"2027-03-01T09:00:00Z","method":"GET","path":"/a","status":200,"bytes":500,"seconds":null}],` +
		`"slowest":[{"time":"2027-03-01T09:00:02Z","method":"POST","path":"/b","status":500,"bytes":100,"seconds":1.5}]}` +
		"\n"
	if got := buf.String(); got != want {
		t.Errorf("json output:\n%s\nwant:\n%s", got, want)
	}
}

func TestWriteJSONEmpty(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteJSON(&buf, Report{Invalid: 2}); err != nil {
		t.Fatal(err)
	}
	want := `{"requests":0,"invalid":2,"bytes":0,` +
		`"status":{"1xx":0,"2xx":0,"3xx":0,"4xx":0,"5xx":0},` +
		`"error_rate":0,"top_paths":[],"largest":[],"slowest":[]}` + "\n"
	if got := buf.String(); got != want {
		t.Errorf("json output:\n%s\nwant:\n%s", got, want)
	}
}

func TestWriteJSONKeysAndValues(t *testing.T) {
	when := time.Date(2027, 3, 1, 10, 0, 0, 0, time.FixedZone("", 3600))
	path := "/a<b>&\"c\\\x01\xff"
	r := Report{
		Requests: 3,
		Status:   [5]int64{0, 1, 0, 1, 1},
		TopPaths: []PathCount{{Path: path, Requests: 3, Bytes: 9}},
		Largest:  []Request{{Time: when, Method: "GET", Path: path, Status: 404, Bytes: 9, Seconds: 0.25, HasSeconds: true}},
	}
	var buf bytes.Buffer
	if err := WriteJSON(&buf, r); err != nil {
		t.Fatal(err)
	}
	if !json.Valid(buf.Bytes()) {
		t.Fatalf("invalid JSON: %s", buf.Bytes())
	}
	if strings.Count(buf.String(), "\n") != 1 {
		t.Errorf("want one line, got %q", buf.String())
	}

	var m map[string]json.RawMessage
	if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	wantKeys := []string{"bytes", "error_rate", "invalid", "largest", "requests", "slowest", "status", "top_paths"}
	if !sameSet(keys, wantKeys) {
		t.Errorf("keys = %v, want %v", keys, wantKeys)
	}

	var got struct {
		ErrorRate float64 `json:"error_rate"`
		TopPaths  []struct {
			Path string `json:"path"`
		} `json:"top_paths"`
		Largest []map[string]any `json:"largest"`
		Slowest []any            `json:"slowest"`
	}
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.ErrorRate != 33.33 {
		t.Errorf("error_rate = %v", got.ErrorRate)
	}
	if want := "/a<b>&\"c\\\x01\uFFFD"; got.TopPaths[0].Path != want {
		t.Errorf("path = %q, want %q", got.TopPaths[0].Path, want)
	}
	wantReq := map[string]any{
		"time": "2027-03-01T09:00:00Z", "method": "GET", "path": "/a<b>&\"c\\\x01\uFFFD",
		"status": 404.0, "bytes": 9.0, "seconds": 0.25,
	}
	if !reflect.DeepEqual(got.Largest[0], wantReq) {
		t.Errorf("largest[0] = %v, want %v", got.Largest[0], wantReq)
	}
	if got.Slowest == nil || len(got.Slowest) != 0 {
		t.Errorf("slowest = %#v, want []", got.Slowest)
	}
	if !strings.Contains(buf.String(), `"path":"/a<b>&`) {
		t.Errorf("HTML characters should not be escaped: %s", buf.String())
	}
}

func TestWrite(t *testing.T) {
	r := specReport(t)
	for _, format := range []string{FormatText, FormatJSON} {
		if !ValidFormat(format) {
			t.Errorf("ValidFormat(%q) = false", format)
		}
		var got, want bytes.Buffer
		if err := Write(&got, r, format); err != nil {
			t.Fatal(err)
		}
		if format == FormatText {
			WriteText(&want, r)
		} else {
			WriteJSON(&want, r)
		}
		if got.String() != want.String() {
			t.Errorf("Write(%q) differs from the direct writer", format)
		}
	}
	for _, format := range []string{"", "TEXT", "xml"} {
		if ValidFormat(format) {
			t.Errorf("ValidFormat(%q) = true", format)
		}
		var buf bytes.Buffer
		if err := Write(&buf, r, format); !errors.Is(err, ErrFormat) {
			t.Errorf("Write(%q) error = %v", format, err)
		}
		if buf.Len() != 0 {
			t.Errorf("Write(%q) wrote %q", format, buf.String())
		}
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestWriteErrors(t *testing.T) {
	r := specReport(t)
	if err := WriteText(failWriter{}, r); err == nil {
		t.Error("WriteText: want an error")
	}
	if err := WriteJSON(failWriter{}, r); err == nil {
		t.Error("WriteJSON: want an error")
	}
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := make(map[string]int)
	for _, s := range a {
		seen[s]++
	}
	for _, s := range b {
		if seen[s] == 0 {
			return false
		}
		seen[s]--
	}
	return true
}
