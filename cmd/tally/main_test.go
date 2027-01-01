package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// logLine builds a Combined Log Format line. seconds may be empty.
func logLine(when, request string, status int, size, seconds string) string {
	s := fmt.Sprintf(`10.0.0.1 - bob [%s] "%s" %d %s "-" "agent/1.0"`, when, request, status, size)
	if seconds != "" {
		s += " " + seconds
	}
	return s
}

// specLog is the input of the example in the spec (AC10).
var specLog = logLine("01/Mar/2027:10:00:00 +0100", "GET /a HTTP/1.1", 200, "500", "") + "\n" +
	logLine("01/Mar/2027:10:00:01 +0100", "GET /a?x=1 HTTP/1.1", 200, "100", "") + "\n" +
	logLine("01/Mar/2027:10:00:02 +0100", "POST /b HTTP/1.1", 500, "100", "1.5") + "\n"

const specText = "requests: 3\n" +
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

type outcome struct {
	code   int
	stdout string
	stderr string
}

func runTally(t *testing.T, stdin string, args ...string) outcome {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run(args, strings.NewReader(stdin), &out, &errOut)
	return outcome{code, out.String(), errOut.String()}
}

// mustOK runs tally and fails unless it exits 0 with no message.
func mustOK(t *testing.T, stdin string, args ...string) string {
	t.Helper()
	o := runTally(t, stdin, args...)
	if o.code != exitOK || o.stderr != "" {
		t.Fatalf("tally %q: exit %d, stderr %q", args, o.code, o.stderr)
	}
	return o.stdout
}

// jsonReport is the JSON output decoded.
type jsonReport struct {
	Requests  int64            `json:"requests"`
	Invalid   int64            `json:"invalid"`
	Bytes     int64            `json:"bytes"`
	Status    map[string]int64 `json:"status"`
	ErrorRate float64          `json:"error_rate"`
	TopPaths  []struct {
		Path     string `json:"path"`
		Requests int64  `json:"requests"`
		Bytes    int64  `json:"bytes"`
	} `json:"top_paths"`
	Largest []jsonReq `json:"largest"`
	Slowest []jsonReq `json:"slowest"`
}

type jsonReq struct {
	Time    string   `json:"time"`
	Method  string   `json:"method"`
	Path    string   `json:"path"`
	Status  int      `json:"status"`
	Bytes   int64    `json:"bytes"`
	Seconds *float64 `json:"seconds"`
}

func runJSON(t *testing.T, stdin string, args ...string) jsonReport {
	t.Helper()
	out := mustOK(t, stdin, append([]string{"--format", "json"}, args...)...)
	var r jsonReport
	dec := json.NewDecoder(strings.NewReader(out))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		t.Fatalf("decoding %q: %v", out, err)
	}
	return r
}

func paths(reqs []jsonReq) []string {
	out := []string{}
	for _, r := range reqs {
		out = append(out, r.Path)
	}
	return out
}

func gz(t *testing.T, parts ...string) []byte {
	t.Helper()
	var out bytes.Buffer
	for _, p := range parts {
		w := gzip.NewWriter(&out)
		if _, err := w.Write([]byte(p)); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return out.Bytes()
}

func writeFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSpecExampleText(t *testing.T) {
	// With the default --top 10 every request is in largest; the spec
	// example shows only the first.
	out := mustOK(t, specLog)
	want := strings.Replace(specText,
		"largest:\n  500 200 GET /a 2027-03-01T09:00:00Z\n",
		"largest:\n  500 200 GET /a 2027-03-01T09:00:00Z\n  100 200 GET /a 2027-03-01T09:00:01Z\n  100 500 POST /b 2027-03-01T09:00:02Z\n", 1)
	if out != want {
		t.Errorf("output:\n%s\nwant:\n%s", out, want)
	}
	if got := mustOK(t, specLog, "--format", "text"); got != want {
		t.Errorf("--format text differs from default:\n%s", got)
	}
}

func TestEmptyInput(t *testing.T) {
	out := mustOK(t, "")
	want := "requests: 0\ninvalid: 0\nbytes: 0\nstatus: 1xx=0 2xx=0 3xx=0 4xx=0 5xx=0\n" +
		"error_rate: 0.00%\ntop paths:\nlargest:\nslowest:\n"
	if out != want {
		t.Errorf("output:\n%s\nwant:\n%s", out, want)
	}
	j := mustOK(t, "", "--format=json")
	wantJSON := `{"requests":0,"invalid":0,"bytes":0,` +
		`"status":{"1xx":0,"2xx":0,"3xx":0,"4xx":0,"5xx":0},` +
		`"error_rate":0,"top_paths":[],"largest":[],"slowest":[]}` + "\n"
	if j != wantJSON {
		t.Errorf("json:\n%s\nwant:\n%s", j, wantJSON)
	}
}

func TestSpecExampleJSON(t *testing.T) {
	out := mustOK(t, specLog, "--format", "json", "--top", "2")
	want := `{"requests":3,"invalid":0,"bytes":700,` +
		`"status":{"1xx":0,"2xx":2,"3xx":0,"4xx":0,"5xx":1},` +
		`"error_rate":33.33,` +
		`"top_paths":[{"path":"/a","requests":2,"bytes":600},{"path":"/b","requests":1,"bytes":100}],` +
		`"largest":[{"time":"2027-03-01T09:00:00Z","method":"GET","path":"/a","status":200,"bytes":500,"seconds":null},` +
		`{"time":"2027-03-01T09:00:01Z","method":"GET","path":"/a","status":200,"bytes":100,"seconds":null}],` +
		`"slowest":[{"time":"2027-03-01T09:00:02Z","method":"POST","path":"/b","status":500,"bytes":100,"seconds":1.5}]}` +
		"\n"
	if out != want {
		t.Errorf("json:\n%s\nwant:\n%s", out, want)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatal(err)
	}
	if len(m) != 8 {
		t.Errorf("want 8 keys, got %d", len(m))
	}
}

func TestFilesInOrderAndStdin(t *testing.T) {
	dir := t.TempDir()
	l1 := logLine("01/Mar/2027:10:00:00 +0000", "GET /one HTTP/1.1", 200, "1", "1")
	l2 := logLine("01/Mar/2027:10:00:00 +0000", "GET /two HTTP/1.1", 200, "1", "1")
	l3 := logLine("01/Mar/2027:10:00:00 +0000", "GET /three HTTP/1.1", 200, "1", "1")
	f1 := writeFile(t, dir, "a.log", []byte(l1+"\n"))
	f2 := writeFile(t, dir, "b.log", []byte(l2)) // no final line ending

	// Equal sizes and times keep input order (AC7), which shows file order.
	r := runJSON(t, l3+"\r\n", f2, "-", f1)
	if got, want := paths(r.Largest), []string{"/two", "/three", "/one"}; !reflect.DeepEqual(got, want) {
		t.Errorf("largest %v, want %v", got, want)
	}
	if got, want := paths(r.Slowest), []string{"/two", "/three", "/one"}; !reflect.DeepEqual(got, want) {
		t.Errorf("slowest %v, want %v", got, want)
	}

	// No file name reads standard input.
	r = runJSON(t, "\n\r\n"+l1+"\r\n\n"+l2)
	if r.Requests != 2 || r.Invalid != 0 {
		t.Errorf("stdin: requests %d invalid %d", r.Requests, r.Invalid)
	}
}

func TestGzip(t *testing.T) {
	dir := t.TempDir()
	l := logLine("01/Mar/2027:10:00:00 +0000", "GET /z HTTP/1.1", 200, "10", "")
	data := gz(t, l+"\n"+l+"\n", l+"\n")
	// The name says nothing; the content is what counts.
	f := writeFile(t, dir, "plain.txt", data)
	plain := writeFile(t, dir, "x.gz", []byte(l+"\n"))

	r := runJSON(t, string(data), f, "-", plain)
	if r.Requests != 7 || r.Bytes != 70 {
		t.Errorf("requests %d bytes %d, want 7 and 70", r.Requests, r.Bytes)
	}
}

func TestInvalidLines(t *testing.T) {
	good := logLine("01/Mar/2027:10:00:00 +0000", "GET /a HTTP/1.1", 200, "5", "")
	in := good + "\n" +
		"garbage\n" +
		good + " extra\n" +
		logLine("31/Feb/2027:10:00:00 +0000", "GET /a HTTP/1.1", 200, "5", "") + "\n" +
		logLine("01/Mar/2027:10:00:00 +0000", "GET /a HTTP/1.1", 600, "5", "") + "\n" +
		logLine("01/Mar/2027:10:00:00 +0000", "-", 404, "-", "") + "\n" +
		good + "\n"
	r := runJSON(t, in)
	if r.Requests != 3 || r.Invalid != 4 {
		t.Errorf("requests %d invalid %d, want 3 and 4", r.Requests, r.Invalid)
	}
	// The request without a path is counted but is in no list.
	if r.Status["4xx"] != 1 || len(r.TopPaths) != 1 || r.TopPaths[0].Requests != 2 || len(r.Largest) != 2 {
		t.Errorf("unexpected report %+v", r)
	}
}

func TestLongLines(t *testing.T) {
	prefix := `10.0.0.1 - bob [01/Mar/2027:10:00:00 +0000] "GET /`
	suffix := ` HTTP/1.1" 200 1 "-" "-"`
	fill := 1048576 - len(prefix) - len(suffix)
	max := prefix + strings.Repeat("p", fill) + suffix
	over := prefix + strings.Repeat("p", fill+1) + suffix
	if len(max) != 1048576 {
		t.Fatalf("bad test line length %d", len(max))
	}
	good := logLine("01/Mar/2027:10:00:00 +0000", "GET /ok HTTP/1.1", 200, "1", "")
	r := runJSON(t, over+"\n"+max+"\r\n"+good+"\n"+over)
	if r.Requests != 2 || r.Invalid != 2 {
		t.Errorf("requests %d invalid %d, want 2 and 2", r.Requests, r.Invalid)
	}
}

func TestOrdering(t *testing.T) {
	var b strings.Builder
	add := func(path string, size string, secs string) {
		b.WriteString(logLine("01/Mar/2027:10:00:00 +0000", "GET "+path+" HTTP/1.1", 200, size, secs) + "\n")
	}
	add("/b", "10", "0.5")
	add("/a", "30", "")
	add("/c", "20", "2")
	add("/c", "10", "0.5")
	add("/B", "5", "1.25")
	r := runJSON(t, b.String())

	var top []string
	for _, p := range r.TopPaths {
		top = append(top, fmt.Sprintf("%s:%d:%d", p.Path, p.Requests, p.Bytes))
	}
	if want := []string{"/c:2:30", "/B:1:5", "/a:1:30", "/b:1:10"}; !reflect.DeepEqual(top, want) {
		t.Errorf("top_paths %v, want %v", top, want)
	}
	if got, want := paths(r.Largest), []string{"/a", "/c", "/b", "/c", "/B"}; !reflect.DeepEqual(got, want) {
		t.Errorf("largest %v, want %v", got, want)
	}
	if got, want := paths(r.Slowest), []string{"/c", "/B", "/b", "/c"}; !reflect.DeepEqual(got, want) {
		t.Errorf("slowest %v, want %v", got, want)
	}
	if r.Largest[0].Seconds != nil || r.Slowest[0].Seconds == nil || *r.Slowest[0].Seconds != 2 {
		t.Errorf("seconds wrong: %+v %+v", r.Largest[0], r.Slowest[0])
	}
}

func TestTop(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 15; i++ {
		b.WriteString(logLine("01/Mar/2027:10:00:00 +0000", fmt.Sprintf("GET /p%02d HTTP/1.1", i), 200, fmt.Sprint(i), "1") + "\n")
	}
	for _, c := range []struct {
		args []string
		want int
	}{
		{nil, 10},
		{[]string{"--top", "3"}, 3},
		{[]string{"--top=1"}, 1},
		{[]string{"--top", "1000"}, 15},
	} {
		r := runJSON(t, b.String(), c.args...)
		if len(r.TopPaths) != c.want || len(r.Largest) != c.want || len(r.Slowest) != c.want {
			t.Errorf("%v: got %d/%d/%d entries, want %d", c.args, len(r.TopPaths), len(r.Largest), len(r.Slowest), c.want)
		}
	}
}

func TestFilters(t *testing.T) {
	in := logLine("01/Mar/2027:09:59:59 +0100", "GET /early HTTP/1.1", 200, "1", "") + "\n" + // 08:59:59Z
		logLine("01/Mar/2027:10:00:00 +0100", "GET /start HTTP/1.1", 404, "2", "") + "\n" + // 09:00:00Z
		logLine("01/Mar/2027:09:30:00 +0000", "GET /mid HTTP/1.1", 503, "4", "") + "\n" + // 09:30:00Z
		logLine("01/Mar/2027:10:00:00 +0000", "GET /end HTTP/1.1", 200, "8", "") + "\n" + // 10:00:00Z
		"invalid\n"
	cases := []struct {
		name string
		args []string
		want []string
	}{
		{"none", nil, []string{"/early", "/start", "/mid", "/end"}},
		{"since", []string{"--since", "2027-03-01T10:00:00+01:00"}, []string{"/start", "/mid", "/end"}},
		{"until", []string{"--until=2027-03-01T10:00:00Z"}, []string{"/early", "/start", "/mid"}},
		{"both", []string{"--since", "2027-03-01T09:00:00Z", "--until", "2027-03-01T09:30:00Z"}, []string{"/start"}},
		{"status code", []string{"--status", "404"}, []string{"/start"}},
		{"status classes", []string{"--status", "4xx,5xx"}, []string{"/start", "/mid"}},
		{"status mixed", []string{"--status=200,5xx"}, []string{"/early", "/mid", "/end"}},
		{"combined", []string{"--status", "2xx", "--since", "2027-03-01T09:00:00Z"}, []string{"/end"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := runJSON(t, in, c.args...)
			if got := paths(r.Largest); !sameSet(got, c.want) {
				t.Errorf("largest %v, want %v", got, c.want)
			}
			if r.Requests != int64(len(c.want)) || len(r.TopPaths) != len(c.want) {
				t.Errorf("requests %d top %d, want %d", r.Requests, len(r.TopPaths), len(c.want))
			}
			if r.Invalid != 1 {
				t.Errorf("invalid %d, want 1", r.Invalid)
			}
		})
	}
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[string]int{}
	for _, s := range a {
		seen[s]++
	}
	for _, s := range b {
		seen[s]--
	}
	for _, n := range seen {
		if n != 0 {
			return false
		}
	}
	return true
}

func TestTextEscapesControlBytes(t *testing.T) {
	in := logLine("01/Mar/2027:10:00:00 +0000", "G\x01T /a\x1b[31m\x7f HTTP/1.1", 200, "1", "1") + "\n"
	out := mustOK(t, in)
	for _, want := range []string{
		"  1 1 /a\\x1b[31m\\x7f\n",
		"  1 200 G\\x01T /a\\x1b[31m\\x7f 2027-03-01T10:00:00Z\n",
		"  1.000 200 G\\x01T /a\\x1b[31m\\x7f 2027-03-01T10:00:00Z\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	for i := 0; i < len(out); i++ {
		if c := out[i]; (c < 0x20 && c != '\n') || c == 0x7f {
			t.Fatalf("output holds control byte %#x", c)
		}
	}
}

func TestMaxErrorRate(t *testing.T) {
	// One 5xx in three requests: 33.333...%, printed as 33.33.
	cases := []struct {
		in   string
		p    string
		want int
	}{
		{specLog, "33.33", exitErrorRate},
		{specLog, "33.34", exitOK},
		{specLog, "0", exitErrorRate},
		{specLog, "100", exitOK},
		{specLog, ".5", exitErrorRate},
		{"", "0", exitOK},
		{"invalid\n", "0", exitOK},
		{logLine("01/Mar/2027:10:00:00 +0000", "GET /x HTTP/1.1", 500, "1", "") + "\n", "100", exitOK},
		{logLine("01/Mar/2027:10:00:00 +0000", "GET /x HTTP/1.1", 500, "1", "") + "\n", "99.99", exitErrorRate},
	}
	for _, c := range cases {
		o := runTally(t, c.in, "--max-error-rate", c.p)
		if o.code != c.want {
			t.Errorf("rate %s: exit %d, want %d", c.p, o.code, c.want)
		}
		if o.stdout == "" || !strings.HasPrefix(o.stdout, "requests: ") || o.stderr != "" {
			t.Errorf("rate %s: stdout %q stderr %q", c.p, o.stdout, o.stderr)
		}
	}
	// The flag does not change the report.
	if o := runTally(t, specLog, "--max-error-rate=10"); o.stdout != mustOK(t, specLog) {
		t.Errorf("report differs with --max-error-rate:\n%s", o.stdout)
	}
}

func TestUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"--nope"},
		{"-x"},
		{"--format", "xml"},
		{"--format"},
		{"--top", "0"},
		{"--top", "1001"},
		{"--top", "+5"},
		{"--top", "five"},
		{"--top="},
		{"--since", "2027-03-01"},
		{"--until", "yesterday"},
		{"--status", "600"},
		{"--status", "6xx"},
		{"--status", "200, 404"},
		{"--status", ""},
		{"--status", "200,"},
		{"--max-error-rate", "101"},
		{"--max-error-rate", "-1"},
		{"--max-error-rate", "1e1"},
		{"--max-error-rate", "."},
		{"--max-error-rate", "NaN"},
		{"--help"},
	} {
		o := runTally(t, specLog, args...)
		if o.code != exitUsage {
			t.Errorf("%q: exit %d, want %d", args, o.code, exitUsage)
		}
		if o.stdout != "" {
			t.Errorf("%q: stdout %q", args, o.stdout)
		}
		if !strings.HasPrefix(o.stderr, "tally: ") {
			t.Errorf("%q: stderr %q", args, o.stderr)
		}
	}
	if o := runTally(t, "", "--nope"); !strings.Contains(o.stderr, "--nope") {
		t.Errorf("message should name --nope: %q", o.stderr)
	}
}

func TestInputErrors(t *testing.T) {
	dir := t.TempDir()
	l := logLine("01/Mar/2027:10:00:00 +0000", "GET /z HTTP/1.1", 200, "10", "")
	good := writeFile(t, dir, "good.log", []byte(l+"\n"))
	data := gz(t, l+"\n"+l+"\n")
	cut := writeFile(t, dir, "cut.gz", data[:len(data)-4])
	junk := writeFile(t, dir, "junk.gz", append(append([]byte(nil), data...), "junk"...))

	cases := []struct {
		name  string
		stdin string
		args  []string
	}{
		{"missing", "", []string{good, filepath.Join(dir, "missing.log")}},
		{"directory", "", []string{dir}},
		{"cut gzip file", "", []string{good, cut}},
		{"trailing junk", "", []string{junk, good}},
		{"cut gzip stdin", string(data[:10]), []string{good, "-"}},
		{"magic only stdin", "\x1f\x8b", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			o := runTally(t, c.stdin, c.args...)
			if o.code != exitInput {
				t.Errorf("exit %d, want %d", o.code, exitInput)
			}
			if o.stdout != "" {
				t.Errorf("stdout %q", o.stdout)
			}
			if !strings.HasPrefix(o.stderr, "tally: ") {
				t.Errorf("stderr %q", o.stderr)
			}
		})
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, fmt.Errorf("disk full") }

func TestWriteError(t *testing.T) {
	var errOut bytes.Buffer
	if code := run(nil, strings.NewReader(specLog), failWriter{}, &errOut); code == exitOK {
		t.Errorf("exit 0 on failed write")
	}
	if errOut.Len() == 0 {
		t.Error("no message on failed write")
	}
}
