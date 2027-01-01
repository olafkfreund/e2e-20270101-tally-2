package report

import (
	"fmt"
	"math"
	"math/big"
	"reflect"
	"strings"
	"testing"
	"time"

	"tally/internal/logline"
)

// entry builds a valid entry by parsing a log line, so tests use the same
// values the command sees. secs is appended as the request time unless it
// is empty.
func entry(t *testing.T, ts, request string, status int, size, secs string) logline.Entry {
	t.Helper()
	line := fmt.Sprintf(`h - - [%s] "%s" %d %s "-" "ua"`, ts, request, status, size)
	if secs != "" {
		line += " " + secs
	}
	e, ok := logline.Parse(line)
	if !ok {
		t.Fatalf("test line does not parse: %q", line)
	}
	return e
}

const ts0 = "01/Mar/2027:10:00:00 +0100" // 2027-03-01T09:00:00Z

func req(method, path string) string { return method + " " + path + " HTTP/1.1" }

func mustTime(t *testing.T, s string) *time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return &v
}

func TestSpecExample(t *testing.T) {
	a := New(DefaultTop, Filter{})
	a.Add(entry(t, "01/Mar/2027:10:00:00 +0100", req("GET", "/a"), 200, "500", ""))
	a.Add(entry(t, "01/Mar/2027:10:00:01 +0100", req("GET", "/a?x=1"), 200, "100", ""))
	a.Add(entry(t, "01/Mar/2027:10:00:02 +0100", req("POST", "/b"), 500, "100", "1.5"))
	r := a.Report()

	if r.Requests != 3 || r.Invalid != 0 || r.Bytes != 700 {
		t.Errorf("counts = %d %d %d", r.Requests, r.Invalid, r.Bytes)
	}
	if r.Status != [5]int64{0, 2, 0, 0, 1} {
		t.Errorf("status = %v", r.Status)
	}
	if got := r.ErrorRate(); got != 33.33 {
		t.Errorf("error rate = %v", got)
	}
	wantPaths := []PathCount{{"/a", 2, 600}, {"/b", 1, 100}}
	if !reflect.DeepEqual(r.TopPaths, wantPaths) {
		t.Errorf("top paths = %+v", r.TopPaths)
	}
	if len(r.Largest) != 3 || r.Largest[0].Bytes != 500 || r.Largest[0].Method != "GET" ||
		!r.Largest[0].Time.Equal(*mustTime(t, "2027-03-01T09:00:00Z")) {
		t.Errorf("largest = %+v", r.Largest)
	}
	if len(r.Slowest) != 1 || r.Slowest[0].Path != "/b" || r.Slowest[0].Seconds != 1.5 || !r.Slowest[0].HasSeconds {
		t.Errorf("slowest = %+v", r.Slowest)
	}
}

func TestEmpty(t *testing.T) {
	a := New(DefaultTop, Filter{})
	a.AddInvalid()
	r := a.Report()
	if r.Requests != 0 || r.Invalid != 1 || r.ErrorRate() != 0 {
		t.Errorf("report = %+v", r)
	}
	if r.TopPaths == nil || r.Largest == nil || r.Slowest == nil {
		t.Error("empty lists must be non-nil")
	}
	if len(r.TopPaths)+len(r.Largest)+len(r.Slowest) != 0 {
		t.Error("lists must be empty")
	}
}

func TestTopPathsOrder(t *testing.T) {
	a := New(DefaultTop, Filter{})
	for _, p := range []string{"/c", "/b", "/a", "/B", "/b", "/c", "/z", "/z", "/z"} {
		a.Add(entry(t, ts0, req("GET", p), 200, "1", ""))
	}
	a.Add(entry(t, ts0, "-", 200, "5", "")) // no path
	var got []string
	for _, pc := range a.Report().TopPaths {
		got = append(got, fmt.Sprintf("%s:%d", pc.Path, pc.Requests))
	}
	// Most requests first; equal counts in ascending byte order ("/B" < "/a").
	want := []string{"/z:3", "/b:2", "/c:2", "/B:1", "/a:1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestNoPathRequestsCountedButNotListed(t *testing.T) {
	a := New(DefaultTop, Filter{})
	a.Add(entry(t, ts0, "-", 503, "900", "9.0"))
	a.Add(entry(t, ts0, "GET /only-two", 200, "1", "1.0"))
	r := a.Report()
	if r.Requests != 2 || r.Bytes != 901 || r.Status[4] != 1 {
		t.Errorf("report = %+v", r)
	}
	if len(r.TopPaths)+len(r.Largest)+len(r.Slowest) != 0 {
		t.Errorf("lists must be empty: %+v", r)
	}
}

func TestLargestAndSlowestOrder(t *testing.T) {
	a := New(DefaultTop, Filter{})
	type in struct {
		path, size, secs string
	}
	for _, x := range []in{
		{"/1", "10", "0.5"},
		{"/2", "30", ""},
		{"/3", "10", "2"},
		{"/4", "30", "0.5"},
		{"/5", "-", "2.0"},
		{"/6", "20", "0.500"},
	} {
		a.Add(entry(t, ts0, req("GET", x.path), 200, x.size, x.secs))
	}
	r := a.Report()
	paths := func(rs []Request) string {
		var s []string
		for _, r := range rs {
			s = append(s, r.Path)
		}
		return strings.Join(s, " ")
	}
	// Equal values keep the order of the input.
	if got, want := paths(r.Largest), "/2 /4 /6 /1 /3 /5"; got != want {
		t.Errorf("largest = %s, want %s", got, want)
	}
	if got, want := paths(r.Slowest), "/3 /5 /1 /4 /6"; got != want {
		t.Errorf("slowest = %s, want %s", got, want)
	}
	for _, x := range r.Largest {
		if x.Path == "/2" && x.HasSeconds {
			t.Error("/2 has no request time")
		}
	}
}

func TestTopTruncation(t *testing.T) {
	for _, top := range []int{1, 2, 3, 5} {
		a := New(top, Filter{})
		// Sizes and times rise then fall, with ties, so truncation must
		// keep the best and the earliest among equals.
		sizes := []int{5, 1, 9, 9, 3, 7, 9, 2}
		for i, s := range sizes {
			a.Add(entry(t, ts0, req("GET", fmt.Sprintf("/p%d", i)), 200, fmt.Sprint(s), fmt.Sprint(s)))
		}
		r := a.Report()
		if len(r.TopPaths) != min(top, len(sizes)) || len(r.Largest) != min(top, len(sizes)) || len(r.Slowest) != min(top, len(sizes)) {
			t.Fatalf("top=%d: lengths %d %d %d", top, len(r.TopPaths), len(r.Largest), len(r.Slowest))
		}
		want := []string{"/p2", "/p3", "/p6", "/p5", "/p0"}[:top]
		for i, w := range want {
			if r.Largest[i].Path != w || r.Slowest[i].Path != w {
				t.Errorf("top=%d: position %d = %s/%s, want %s", top, i, r.Largest[i].Path, r.Slowest[i].Path, w)
			}
		}
		if top == 2 && (r.TopPaths[0].Path != "/p0" || r.TopPaths[1].Path != "/p1") {
			t.Errorf("top paths = %+v", r.TopPaths)
		}
	}
}

// TestBoundedMatchesFullSort checks the bounded lists against a plain
// stable sort of every request.
func TestBoundedMatchesFullSort(t *testing.T) {
	const n, top = 500, 7
	a := New(top, Filter{})
	type rec struct {
		i    int
		size int
		secs int
	}
	var all []rec
	for i := 0; i < n; i++ {
		x := rec{i, (i * 37) % 11, (i * 53) % 13}
		all = append(all, x)
		a.Add(entry(t, ts0, req("GET", fmt.Sprintf("/%d", i)), 200, fmt.Sprint(x.size), fmt.Sprint(x.secs)))
	}
	r := a.Report()
	check := func(name string, got []Request, key func(rec) int) {
		s := append([]rec(nil), all...)
		// stable insertion sort, descending by key
		for i := 1; i < len(s); i++ {
			for j := i; j > 0 && key(s[j]) > key(s[j-1]); j-- {
				s[j], s[j-1] = s[j-1], s[j]
			}
		}
		for k := 0; k < top; k++ {
			if want := fmt.Sprintf("/%d", s[k].i); got[k].Path != want {
				t.Errorf("%s[%d] = %s, want %s", name, k, got[k].Path, want)
			}
		}
	}
	check("largest", r.Largest, func(x rec) int { return x.size })
	check("slowest", r.Slowest, func(x rec) int { return x.secs })
}

func TestNewClampsTop(t *testing.T) {
	if got := New(0, Filter{}).top; got != MinTop {
		t.Errorf("top 0 -> %d", got)
	}
	if got := New(5000, Filter{}).top; got != MaxTop {
		t.Errorf("top 5000 -> %d", got)
	}
}

func TestTimeFilter(t *testing.T) {
	// Times in the log: 09:00:00Z, 09:00:01Z, 09:00:02Z written with +0100.
	lines := []string{"01/Mar/2027:10:00:00 +0100", "01/Mar/2027:10:00:01 +0100", "01/Mar/2027:10:00:02 +0100"}
	tests := []struct {
		name         string
		since, until string
		want         int64
	}{
		{"none", "", "", 3},
		{"since inclusive", "2027-03-01T09:00:01Z", "", 2},
		{"until exclusive", "", "2027-03-01T09:00:01Z", 1},
		{"both", "2027-03-01T09:00:01Z", "2027-03-01T09:00:02Z", 1},
		{"offset compared as instant", "2027-03-01T10:00:01+01:00", "", 2},
		{"negative offset", "", "2027-03-01T04:00:02-05:00", 2},
		{"empty window", "2027-03-01T09:00:02Z", "2027-03-01T09:00:02Z", 0},
		{"after all", "2027-03-01T09:00:03Z", "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var f Filter
			if tt.since != "" {
				f.Since = mustTime(t, tt.since)
			}
			if tt.until != "" {
				f.Until = mustTime(t, tt.until)
			}
			a := New(DefaultTop, f)
			for _, l := range lines {
				a.Add(entry(t, l, req("GET", "/x"), 200, "10", "1"))
			}
			a.AddInvalid()
			r := a.Report()
			if r.Requests != tt.want {
				t.Errorf("requests = %d, want %d", r.Requests, tt.want)
			}
			// A filtered-out request appears nowhere.
			if r.Bytes != 10*tt.want || int64(len(r.Largest)) != tt.want || int64(len(r.Slowest)) != tt.want {
				t.Errorf("report = %+v", r)
			}
			if tt.want == 0 && len(r.TopPaths) != 0 {
				t.Errorf("top paths = %+v", r.TopPaths)
			}
			if r.Invalid != 1 {
				t.Errorf("invalid = %d", r.Invalid)
			}
		})
	}
}

func TestParseStatusSet(t *testing.T) {
	good := []struct {
		in       string
		has, not []int
	}{
		{"200", []int{200}, []int{201, 100, 599}},
		{"5xx", []int{500, 503, 599}, []int{499, 200}},
		{"404,5xx", []int{404, 500, 599}, []int{403, 405, 200}},
		{"100,599", []int{100, 599}, []int{101, 598}},
		{"1xx,2xx,3xx,4xx,5xx", []int{100, 250, 399, 404, 599}, nil},
		{"200,200", []int{200}, []int{201}},
	}
	for _, tt := range good {
		s, err := ParseStatusSet(tt.in)
		if err != nil {
			t.Errorf("%q: %v", tt.in, err)
			continue
		}
		for _, c := range tt.has {
			if !s.Has(c) {
				t.Errorf("%q: missing %d", tt.in, c)
			}
		}
		for _, c := range tt.not {
			if s.Has(c) {
				t.Errorf("%q: has %d", tt.in, c)
			}
		}
	}
	bad := []string{
		"", ",", "200,", ",200", "200,,404", "200, 404", " 200", "099", "600", "0xx", "6xx",
		"20", "2000", "2x", "2xX", "2XX", "x00", "20x", "+20", "-200", "abc", "2\x00\x00",
	}
	for _, in := range bad {
		if _, err := ParseStatusSet(in); err == nil {
			t.Errorf("%q: want error", in)
		}
	}
}

func TestParseStatusSetErrorHasNoControlBytes(t *testing.T) {
	_, err := ParseStatusSet("2\x1b[")
	if err == nil || strings.ContainsRune(err.Error(), 0x1b) {
		t.Errorf("err = %q", err)
	}
}

func TestStatusFilter(t *testing.T) {
	set, err := ParseStatusSet("404,5xx")
	if err != nil {
		t.Fatal(err)
	}
	a := New(DefaultTop, Filter{Status: set})
	for _, s := range []int{200, 404, 403, 500, 503, 301} {
		a.Add(entry(t, ts0, req("GET", fmt.Sprintf("/%d", s)), s, "1", ""))
	}
	r := a.Report()
	if r.Requests != 3 || r.Status != [5]int64{0, 0, 0, 1, 2} || len(r.TopPaths) != 3 {
		t.Errorf("report = %+v", r)
	}
}

func TestFiltersCombine(t *testing.T) {
	set, _ := ParseStatusSet("2xx")
	a := New(DefaultTop, Filter{Since: mustTime(t, "2027-03-01T09:00:01Z"), Status: set})
	a.Add(entry(t, "01/Mar/2027:10:00:00 +0100", req("GET", "/a"), 200, "1", "")) // too early
	a.Add(entry(t, "01/Mar/2027:10:00:01 +0100", req("GET", "/b"), 500, "1", "")) // wrong status
	a.Add(entry(t, "01/Mar/2027:10:00:01 +0100", req("GET", "/c"), 204, "1", "")) // kept
	r := a.Report()
	if r.Requests != 1 || len(r.TopPaths) != 1 || r.TopPaths[0].Path != "/c" {
		t.Errorf("report = %+v", r)
	}
}

func TestErrorRate(t *testing.T) {
	tests := []struct {
		fail, total int64
		want        float64
	}{
		{0, 0, 0},
		{0, 5, 0},
		{1, 3, 33.33},
		{2, 3, 66.67},
		{1, 8, 12.5},
		{1, 800, 0.13}, // 0.125 rounds half up
		{3, 3, 100},
		{1, 7, 14.29},
	}
	for _, tt := range tests {
		r := Report{Requests: tt.total}
		r.Status[4] = tt.fail
		if got := r.ErrorRate(); got != tt.want {
			t.Errorf("%d/%d = %v, want %v", tt.fail, tt.total, got, tt.want)
		}
	}
}

func TestErrorRateExceeds(t *testing.T) {
	rat := func(s string) *big.Rat {
		v, ok := new(big.Rat).SetString(s)
		if !ok {
			t.Fatalf("bad rat %q", s)
		}
		return v
	}
	tests := []struct {
		fail, total int64
		p           string
		want        bool
	}{
		{1, 3, "33.33", true},
		{1, 3, "33.34", false},
		{1, 3, "33.333333333333", true},
		{1, 4, "25", false}, // equal is not greater
		{1, 4, "24.99", true},
		{0, 4, "0", false},
		{1, 4, "0", true},
		{4, 4, "100", false},
		{0, 0, "0", false}, // no requests never exceeds
	}
	for _, tt := range tests {
		r := Report{Requests: tt.total}
		r.Status[4] = tt.fail
		if got := r.ErrorRateExceeds(rat(tt.p)); got != tt.want {
			t.Errorf("%d/%d > %s = %v, want %v", tt.fail, tt.total, tt.p, got, tt.want)
		}
	}
}

func TestBytesSaturate(t *testing.T) {
	a := New(DefaultTop, Filter{})
	maxSize := fmt.Sprint(int64(math.MaxInt64))
	a.Add(entry(t, ts0, req("GET", "/a"), 200, maxSize, ""))
	a.Add(entry(t, ts0, req("GET", "/a"), 200, maxSize, ""))
	r := a.Report()
	if r.Bytes != math.MaxInt64 || r.TopPaths[0].Bytes != math.MaxInt64 {
		t.Errorf("bytes = %d, %d", r.Bytes, r.TopPaths[0].Bytes)
	}
}

func TestReportDoesNotChangeAggregator(t *testing.T) {
	a := New(2, Filter{})
	a.Add(entry(t, ts0, req("GET", "/a"), 200, "1", "1"))
	a.Add(entry(t, ts0, req("GET", "/b"), 200, "3", "3"))
	first := a.Report()
	second := a.Report()
	if !reflect.DeepEqual(first, second) {
		t.Errorf("reports differ: %+v vs %+v", first, second)
	}
	a.Add(entry(t, ts0, req("PUT", "/c"), 200, "2", "2"))
	r := a.Report()
	if r.Largest[0].Path != "/b" || r.Largest[1].Path != "/c" || r.Largest[1].Method != "PUT" {
		t.Errorf("largest = %+v", r.Largest)
	}
	if r.Slowest[1].Method != "PUT" {
		t.Errorf("slowest = %+v", r.Slowest)
	}
}
