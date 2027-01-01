// AC#10: Text output format and control byte escaping.
// Without --format, or with --format text, the output is exactly the lines
// "requests: N", "invalid: N", "bytes: N", "status: 1xx=.. 2xx=.. ...",
// "error_rate: 33.33%", "top paths:", "largest:", "slowest:" with two-space
// indented list lines, each ending in a newline. Every byte below 0x20 and
// 0x7f in a method or path is written as \x and two lowercase hex digits.
package report

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func ac10Report() Report {
	ts := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	return Report{
		Requests: 3,
		Invalid:  0,
		Bytes:    700,
		Status:   [5]int64{0, 2, 0, 0, 1},
		TopPaths: []PathCount{
			{Path: "/a", Requests: 2, Bytes: 600},
			{Path: "/b", Requests: 1, Bytes: 100},
		},
		Largest: []Request{
			{Time: ts, Method: "GET", Path: "/a", Status: 200, Bytes: 500},
		},
		Slowest: []Request{
			{Time: ts.Add(2 * time.Second), Method: "POST", Path: "/b", Status: 500, Bytes: 100, Seconds: 1.5, HasSeconds: true},
		},
	}
}

func TestAC10WriteTextExactFormat(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteText(&buf, ac10Report()); err != nil {
		t.Fatalf("WriteText error: %v", err)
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
		t.Errorf("got:\n%q\nwant:\n%q", got, want)
	}
}

func TestAC10WriteTextEscapesControlBytes(t *testing.T) {
	ts := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	cases := []struct {
		name   string
		method string
		path   string
		want   string
	}{
		{"escape byte in path", "GET", "/a\x1b[31m", `GET /a\x1b[31m`},
		{"newline in path", "GET", "/a\nb", `GET /a\x0ab`},
		{"tab in method", "G\tT", "/a", `G\x09T /a`},
		{"del in path", "GET", "/a\x7f", `GET /a\x7f`},
		{"nul in path", "GET", "/\x00", `GET /\x00`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := ac10Report()
			r.Largest = []Request{{Time: ts, Method: c.method, Path: c.path, Status: 200, Bytes: 500}}
			var buf bytes.Buffer
			if err := WriteText(&buf, r); err != nil {
				t.Fatalf("WriteText error: %v", err)
			}
			out := buf.String()
			if !strings.Contains(out, c.want) {
				t.Errorf("output %q does not contain %q", out, c.want)
			}
			for _, b := range []byte(out) {
				if b != '\n' && (b < 0x20 || b == 0x7f) {
					t.Errorf("raw control byte 0x%02x in output %q", b, out)
				}
			}
		})
	}
}

func TestAC10WriteTextEmptyListsHeadingOnly(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteText(&buf, Report{}); err != nil {
		t.Fatalf("WriteText error: %v", err)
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
		t.Errorf("got %q, want %q", got, want)
	}
}
