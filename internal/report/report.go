// Package report aggregates parsed access log entries into a report: how
// many requests there were, how they ended, which paths are asked for most
// and which responses were largest and slowest.
//
// Filters decide which requests are counted; a request that is filtered
// out appears nowhere in the report. Invalid lines are counted whatever the
// filters are. Memory use grows with the number of distinct paths only: the
// largest and slowest lists are kept bounded while entries are added.
package report

import (
	"container/heap"
	"errors"
	"math"
	"math/big"
	"sort"
	"strings"
	"time"

	"tally/internal/logline"
)

// MinTop and MaxTop bound the number of entries each list keeps.
const (
	MinTop     = 1
	MaxTop     = 1000
	DefaultTop = 10
)

// StatusSet is a set of HTTP statuses from 100 to 599.
type StatusSet struct {
	codes [600]bool
}

// ParseStatusSet parses one or more codes ("100" to "599") and classes
// ("1xx" to "5xx") separated by commas without spaces, such as "404,5xx".
func ParseStatusSet(s string) (*StatusSet, error) {
	if s == "" {
		return nil, errors.New("empty status list")
	}
	set := &StatusSet{}
	for _, item := range strings.Split(s, ",") {
		if !set.addItem(item) {
			return nil, errors.New("invalid status " + quote(item) + ": want a code 100 to 599 or a class 1xx to 5xx")
		}
	}
	return set, nil
}

// addItem adds one code or class and reports whether it was well-formed.
func (set *StatusSet) addItem(item string) bool {
	if len(item) != 3 || item[0] < '1' || item[0] > '5' {
		return false
	}
	first := int(item[0]-'0') * 100
	if item[1:] == "xx" {
		for c := first; c < first+100; c++ {
			set.codes[c] = true
		}
		return true
	}
	if !isDigit(item[1]) || !isDigit(item[2]) {
		return false
	}
	set.codes[first+int(item[1]-'0')*10+int(item[2]-'0')] = true
	return true
}

// Has reports whether status is in the set.
func (set *StatusSet) Has(status int) bool {
	return status >= 0 && status < len(set.codes) && set.codes[status]
}

// Filter selects the requests that are counted. Nil fields do not filter.
type Filter struct {
	// Since keeps requests at or after this instant.
	Since *time.Time
	// Until keeps requests before this instant.
	Until *time.Time
	// Status keeps requests whose status is in the set.
	Status *StatusSet
}

// Match reports whether e passes the filter. Times are compared as
// instants, whatever their offsets.
func (f Filter) Match(e logline.Entry) bool {
	if f.Since != nil && e.Time.Before(*f.Since) {
		return false
	}
	if f.Until != nil && !e.Time.Before(*f.Until) {
		return false
	}
	if f.Status != nil && !f.Status.Has(e.Status) {
		return false
	}
	return true
}

// PathCount is one entry of the top paths list.
type PathCount struct {
	Path     string
	Requests int64
	Bytes    int64
}

// Request is one entry of the largest or slowest list.
type Request struct {
	Time   time.Time
	Method string
	Path   string
	Status int
	Bytes  int64
	// Seconds is set only when HasSeconds is true.
	Seconds    float64
	HasSeconds bool
}

// Report is the result of an aggregation.
type Report struct {
	Requests int64
	Invalid  int64
	// Bytes is the sum of the sizes; it stops at math.MaxInt64.
	Bytes int64
	// Status holds the counts of the classes 1xx to 5xx, at index 0 to 4.
	Status   [5]int64
	TopPaths []PathCount
	Largest  []Request
	Slowest  []Request
}

// ErrorRate returns the percentage of requests with a 5xx status, rounded
// half up to two decimals, or 0 when there are no requests.
func (r Report) ErrorRate() float64 {
	if r.Requests == 0 {
		return 0
	}
	// hundredths = round(5xx * 10000 / requests), in exact arithmetic.
	num := new(big.Int).Mul(big.NewInt(r.Status[4]), big.NewInt(10000))
	den := big.NewInt(r.Requests)
	num.Mul(num, big.NewInt(2)).Add(num, den)
	num.Quo(num, den.Mul(den, big.NewInt(2)))
	return float64(num.Int64()) / 100
}

// ErrorRateExceeds reports whether the exact percentage of requests with a
// 5xx status, before rounding, is greater than p. With no requests it is
// false.
func (r Report) ErrorRateExceeds(p *big.Rat) bool {
	if r.Requests == 0 {
		return false
	}
	rate := new(big.Rat).SetFrac(
		new(big.Int).Mul(big.NewInt(r.Status[4]), big.NewInt(100)),
		big.NewInt(r.Requests),
	)
	return rate.Cmp(p) > 0
}

// Aggregator collects entries. The zero value is not usable; call New.
type Aggregator struct {
	top    int
	filter Filter

	requests int64
	invalid  int64
	bytes    int64
	status   [5]int64
	paths    map[string]*PathCount
	seq      int64
	largest  requestHeap
	slowest  requestHeap
}

// New returns an Aggregator whose lists keep at most top entries each. A
// top outside MinTop to MaxTop is clamped to that range.
func New(top int, f Filter) *Aggregator {
	top = min(max(top, MinTop), MaxTop)
	return &Aggregator{
		top:     top,
		filter:  f,
		paths:   make(map[string]*PathCount),
		largest: requestHeap{less: func(a, b Request) bool { return a.Bytes < b.Bytes }},
		slowest: requestHeap{less: func(a, b Request) bool { return a.Seconds < b.Seconds }},
	}
}

// AddInvalid counts one invalid line.
func (a *Aggregator) AddInvalid() { a.invalid++ }

// Add counts one valid entry if it passes the filter.
func (a *Aggregator) Add(e logline.Entry) {
	if !a.filter.Match(e) {
		return
	}
	a.requests++
	a.bytes = addSat(a.bytes, e.Bytes)
	if c := e.Status/100 - 1; c >= 0 && c < len(a.status) {
		a.status[c]++
	}
	if !e.HasPath {
		return
	}

	pc, ok := a.paths[e.Path]
	if !ok {
		// Clone so a kept path does not hold on to the whole log line.
		p := strings.Clone(e.Path)
		pc = &PathCount{Path: p}
		a.paths[p] = pc
	}
	pc.Requests++
	pc.Bytes = addSat(pc.Bytes, e.Bytes)

	a.seq++
	req := Request{
		Time:       e.Time,
		Method:     e.Method,
		Path:       pc.Path,
		Status:     e.Status,
		Bytes:      e.Bytes,
		Seconds:    e.Seconds,
		HasSeconds: e.HasSeconds,
	}
	keptLargest := a.largest.offer(req, a.seq, a.top)
	keptSlowest := e.HasSeconds && a.slowest.offer(req, a.seq, a.top)
	if keptLargest || keptSlowest {
		// The method is kept in a list: clone it for the same reason as
		// the path. Both lists share this one copy.
		m := strings.Clone(e.Method)
		if keptLargest {
			a.largest.setMethod(a.seq, m)
		}
		if keptSlowest {
			a.slowest.setMethod(a.seq, m)
		}
	}
}

// Report returns the report of the entries added so far. It does not
// change the Aggregator.
func (a *Aggregator) Report() Report {
	r := Report{
		Requests: a.requests,
		Invalid:  a.invalid,
		Bytes:    a.bytes,
		Status:   a.status,
		TopPaths: make([]PathCount, 0, min(len(a.paths), a.top)),
		Largest:  a.largest.sorted(),
		Slowest:  a.slowest.sorted(),
	}

	all := make([]PathCount, 0, len(a.paths))
	for _, pc := range a.paths {
		all = append(all, *pc)
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].Requests != all[j].Requests {
			return all[i].Requests > all[j].Requests
		}
		return all[i].Path < all[j].Path
	})
	if len(all) > a.top {
		all = all[:a.top]
	}
	r.TopPaths = append(r.TopPaths, all...)
	return r
}

// ranked is a request with its input position, used to keep input order
// among equal values.
type ranked struct {
	req Request
	seq int64
}

// requestHeap keeps the best n requests seen so far. It is a min-heap: the
// root is the worst kept request, so a better newcomer replaces it. A
// request is better when less(worse, better), or when the values are equal
// and it came first in the input.
type requestHeap struct {
	items []ranked
	less  func(a, b Request) bool
}

// worse reports whether x ranks below y.
func (h *requestHeap) worse(x, y ranked) bool {
	if h.less(x.req, y.req) {
		return true
	}
	if h.less(y.req, x.req) {
		return false
	}
	return x.seq > y.seq
}

func (h *requestHeap) Len() int           { return len(h.items) }
func (h *requestHeap) Less(i, j int) bool { return h.worse(h.items[i], h.items[j]) }
func (h *requestHeap) Swap(i, j int)      { h.items[i], h.items[j] = h.items[j], h.items[i] }
func (h *requestHeap) Push(x any)         { h.items = append(h.items, x.(ranked)) }
func (h *requestHeap) Pop() any {
	last := h.items[len(h.items)-1]
	h.items = h.items[:len(h.items)-1]
	return last
}

// offer adds req if it is among the best n and reports whether it was kept.
func (h *requestHeap) offer(req Request, seq int64, n int) bool {
	x := ranked{req: req, seq: seq}
	if len(h.items) < n {
		heap.Push(h, x)
		return true
	}
	if !h.worse(h.items[0], x) {
		return false
	}
	h.items[0] = x
	heap.Fix(h, 0)
	return true
}

// setMethod replaces the method of the kept request with input position
// seq, if there is one.
func (h *requestHeap) setMethod(seq int64, m string) {
	for i := range h.items {
		if h.items[i].seq == seq {
			h.items[i].req.Method = m
			return
		}
	}
}

// sorted returns the kept requests, best first.
func (h *requestHeap) sorted() []Request {
	items := append([]ranked(nil), h.items...)
	sort.Slice(items, func(i, j int) bool { return h.worse(items[j], items[i]) })
	out := make([]Request, len(items))
	for i, x := range items {
		out[i] = x.req
	}
	return out
}

// addSat returns a+b for non-negative values, stopping at math.MaxInt64.
func addSat(a, b int64) int64 {
	if b > math.MaxInt64-a {
		return math.MaxInt64
	}
	return a + b
}

// quote returns s in double quotes, with control bytes escaped, for use in
// error messages.
func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c == 0x7f || c == '"' || c == '\\' {
			const hex = "0123456789abcdef"
			b.WriteString(`\x`)
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&0xf])
			continue
		}
		b.WriteByte(c)
	}
	b.WriteByte('"')
	return b.String()
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
