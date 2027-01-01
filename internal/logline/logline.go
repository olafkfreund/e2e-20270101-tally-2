// Package logline parses one access log line in the Combined Log Format,
// optionally followed by the request time in seconds.
//
//	host ident user [01/Mar/2027:10:00:00 +0100] "GET /a?x=1 HTTP/1.1" 200 512 "referer" "user agent" 0.250
//
// The parser is strict: a line that does not have exactly this form is
// reported as invalid. Log lines are untrusted input, so the parser never
// panics and does no more than linear work on a line.
package logline

import (
	"strconv"
	"strings"
	"time"
)

// Entry is one parsed request.
type Entry struct {
	// Time is the request time as written in the log (with its offset).
	Time time.Time
	// Method and Path come from the request field. They are set only when
	// HasPath is true. Path is cut before the first '?'.
	Method  string
	Path    string
	HasPath bool
	// Status is the HTTP status, 100 to 599.
	Status int
	// Bytes is the response size; '-' in the log means 0.
	Bytes int64
	// Seconds is the request time; it is set only when HasSeconds is true.
	Seconds    float64
	HasSeconds bool
}

// timeLayout is the layout of the bracketed time field, without brackets.
const timeLayout = "02/Jan/2006:15:04:05 -0700"

var months = [...]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}

// Parse parses a single line without its line ending. It returns ok=false
// when the line is not a valid access log line.
func Parse(line string) (e Entry, ok bool) {
	p := parser{s: line}

	// host, ident, user: non-empty, no spaces, each followed by one space.
	for i := 0; i < 3; i++ {
		if !p.word() || !p.char(' ') {
			return Entry{}, false
		}
	}

	t, ok := p.timeField()
	if !ok || !p.char(' ') {
		return Entry{}, false
	}
	e.Time = t

	request, ok := p.quoted()
	if !ok || !p.char(' ') {
		return Entry{}, false
	}
	e.Method, e.Path, e.HasPath = splitRequest(request)

	status, ok := p.status()
	if !ok || !p.char(' ') {
		return Entry{}, false
	}
	e.Status = status

	size, ok := p.size()
	if !ok || !p.char(' ') {
		return Entry{}, false
	}
	e.Bytes = size

	// referer and user agent
	if _, ok := p.quoted(); !ok || !p.char(' ') {
		return Entry{}, false
	}
	if _, ok := p.quoted(); !ok {
		return Entry{}, false
	}

	if p.done() {
		return e, true
	}
	if !p.char(' ') {
		return Entry{}, false
	}
	secs, ok := p.seconds()
	if !ok || !p.done() {
		return Entry{}, false
	}
	e.Seconds, e.HasSeconds = secs, true
	return e, true
}

// splitRequest returns the method and path of a request field of exactly
// three non-empty parts separated by single spaces, the third starting with
// "HTTP/". Any other request field has no path.
func splitRequest(req string) (method, path string, ok bool) {
	parts := strings.Split(req, " ")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || !strings.HasPrefix(parts[2], "HTTP/") {
		return "", "", false
	}
	path = parts[1]
	if i := strings.IndexByte(path, '?'); i >= 0 {
		path = path[:i]
	}
	return parts[0], path, true
}

// parser is a cursor over one line.
type parser struct {
	s   string
	pos int
}

func (p *parser) done() bool { return p.pos == len(p.s) }

// char consumes c if it is the next byte.
func (p *parser) char(c byte) bool {
	if p.pos < len(p.s) && p.s[p.pos] == c {
		p.pos++
		return true
	}
	return false
}

// word consumes a non-empty run of bytes up to the next space.
func (p *parser) word() bool {
	start := p.pos
	for p.pos < len(p.s) && p.s[p.pos] != ' ' {
		p.pos++
	}
	return p.pos > start
}

// digits consumes a run of ASCII digits and returns it.
func (p *parser) digits() string {
	start := p.pos
	for p.pos < len(p.s) && isDigit(p.s[p.pos]) {
		p.pos++
	}
	return p.s[start:p.pos]
}

// quoted consumes a double-quoted field and returns its text as written,
// without the surrounding quotes. A backslash makes the next byte part of
// the field.
func (p *parser) quoted() (string, bool) {
	if !p.char('"') {
		return "", false
	}
	start := p.pos
	for p.pos < len(p.s) {
		switch p.s[p.pos] {
		case '\\':
			if p.pos+1 >= len(p.s) {
				return "", false
			}
			p.pos += 2
		case '"':
			text := p.s[start:p.pos]
			p.pos++
			return text, true
		default:
			p.pos++
		}
	}
	return "", false
}

// timeField consumes "[dd/Mon/yyyy:hh:mm:ss +hhmm]" and returns the time.
// The shape is checked byte by byte because time.Parse is more lenient
// (single-digit hours, case-insensitive month names).
func (p *parser) timeField() (time.Time, bool) {
	const n = len(timeLayout) + 2
	if len(p.s)-p.pos < n {
		return time.Time{}, false
	}
	f := p.s[p.pos : p.pos+n]
	if f[0] != '[' || f[n-1] != ']' {
		return time.Time{}, false
	}
	v := f[1 : n-1]
	// positions:  01/Mon/2006:15:04:05 -0700
	//             0123456789012345678901234
	for i := 0; i < len(v); i++ {
		c := v[i]
		var good bool
		switch i {
		case 2, 6:
			good = c == '/'
		case 11, 14, 17:
			good = c == ':'
		case 20:
			good = c == ' '
		case 21:
			good = c == '+' || c == '-'
		case 3, 4, 5:
			good = true // month, checked below
		default:
			good = isDigit(c)
		}
		if !good {
			return time.Time{}, false
		}
	}
	if !validMonth(v[3:6]) {
		return time.Time{}, false
	}
	// Offset hours and minutes must be in range.
	if v[22:24] > "23" || v[24:26] > "59" {
		return time.Time{}, false
	}
	t, err := time.Parse(timeLayout, v)
	if err != nil {
		return time.Time{}, false
	}
	p.pos += n
	return t, true
}

func validMonth(m string) bool {
	for _, name := range months {
		if m == name {
			return true
		}
	}
	return false
}

// status consumes a three-digit status from 100 to 599.
func (p *parser) status() (int, bool) {
	d := p.digits()
	if len(d) != 3 || d[0] < '1' || d[0] > '5' {
		return 0, false
	}
	n, _ := strconv.Atoi(d)
	return n, true
}

// size consumes digits or '-' (meaning 0).
func (p *parser) size() (int64, bool) {
	if p.char('-') {
		return 0, true
	}
	d := p.digits()
	if d == "" {
		return 0, false
	}
	n, err := strconv.ParseInt(d, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

// seconds consumes digits, optionally followed by a dot and more digits.
func (p *parser) seconds() (float64, bool) {
	start := p.pos
	if p.digits() == "" {
		return 0, false
	}
	if p.char('.') && p.digits() == "" {
		return 0, false
	}
	f, err := strconv.ParseFloat(p.s[start:p.pos], 64)
	if err != nil {
		return 0, false
	}
	return f, true
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
