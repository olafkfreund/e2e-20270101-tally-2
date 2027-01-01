package report

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"time"
)

// Output formats accepted by Write.
const (
	FormatText = "text"
	FormatJSON = "json"
)

// timeLayout is the form of request times in both outputs, always in UTC.
const timeLayout = "2006-01-02T15:04:05Z"

// ErrFormat is returned by Write for a format it does not know.
var ErrFormat = errors.New("unknown format")

// ValidFormat reports whether format is one Write accepts.
func ValidFormat(format string) bool {
	return format == FormatText || format == FormatJSON
}

// Write writes r to w in the given format, FormatText or FormatJSON.
func Write(w io.Writer, r Report, format string) error {
	switch format {
	case FormatText:
		return WriteText(w, r)
	case FormatJSON:
		return WriteJSON(w, r)
	}
	return ErrFormat
}

// jsonReport is the JSON form of a Report. The field order is the order of
// the keys in the output.
type jsonReport struct {
	Requests  int64         `json:"requests"`
	Invalid   int64         `json:"invalid"`
	Bytes     int64         `json:"bytes"`
	Status    jsonStatus    `json:"status"`
	ErrorRate float64       `json:"error_rate"`
	TopPaths  []jsonPath    `json:"top_paths"`
	Largest   []jsonRequest `json:"largest"`
	Slowest   []jsonRequest `json:"slowest"`
}

type jsonStatus struct {
	C1xx int64 `json:"1xx"`
	C2xx int64 `json:"2xx"`
	C3xx int64 `json:"3xx"`
	C4xx int64 `json:"4xx"`
	C5xx int64 `json:"5xx"`
}

type jsonPath struct {
	Path     string `json:"path"`
	Requests int64  `json:"requests"`
	Bytes    int64  `json:"bytes"`
}

type jsonRequest struct {
	Time   string `json:"time"`
	Method string `json:"method"`
	Path   string `json:"path"`
	Status int    `json:"status"`
	Bytes  int64  `json:"bytes"`
	// Seconds is null when the request has no request time.
	Seconds *float64 `json:"seconds"`
}

// WriteJSON writes r as one JSON object followed by a newline. Lists are
// never null: an empty list is []. Text that is not valid UTF-8 is written
// with U+FFFD in place of the bad bytes, as JSON requires.
func WriteJSON(w io.Writer, r Report) error {
	out := jsonReport{
		Requests: r.Requests,
		Invalid:  r.Invalid,
		Bytes:    r.Bytes,
		Status: jsonStatus{
			C1xx: r.Status[0],
			C2xx: r.Status[1],
			C3xx: r.Status[2],
			C4xx: r.Status[3],
			C5xx: r.Status[4],
		},
		ErrorRate: r.ErrorRate(),
		TopPaths:  make([]jsonPath, 0, len(r.TopPaths)),
		Largest:   jsonRequests(r.Largest),
		Slowest:   jsonRequests(r.Slowest),
	}
	for _, p := range r.TopPaths {
		out.TopPaths = append(out.TopPaths, jsonPath(p))
	}

	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(out)
}

func jsonRequests(reqs []Request) []jsonRequest {
	out := make([]jsonRequest, 0, len(reqs))
	for _, q := range reqs {
		jr := jsonRequest{
			Time:   formatTime(q.Time),
			Method: q.Method,
			Path:   q.Path,
			Status: q.Status,
			Bytes:  q.Bytes,
		}
		if q.HasSeconds {
			s := q.Seconds
			jr.Seconds = &s
		}
		out = append(out, jr)
	}
	return out
}

// WriteText writes r in the text layout: one line per value and per list
// entry, each ending in a newline. Control bytes in methods and paths are
// escaped so a log cannot send control codes to the terminal.
func WriteText(w io.Writer, r Report) error {
	b := bufio.NewWriter(w)
	var buf []byte

	line := func(parts ...string) {
		buf = buf[:0]
		for _, p := range parts {
			buf = append(buf, p...)
		}
		buf = append(buf, '\n')
		b.Write(buf)
	}
	num := func(n int64) string { return strconv.FormatInt(n, 10) }

	line("requests: ", num(r.Requests))
	line("invalid: ", num(r.Invalid))
	line("bytes: ", num(r.Bytes))
	line("status: 1xx=", num(r.Status[0]), " 2xx=", num(r.Status[1]),
		" 3xx=", num(r.Status[2]), " 4xx=", num(r.Status[3]), " 5xx=", num(r.Status[4]))
	line("error_rate: ", strconv.FormatFloat(r.ErrorRate(), 'f', 2, 64), "%")

	line("top paths:")
	for _, p := range r.TopPaths {
		line("  ", num(p.Requests), " ", num(p.Bytes), " ", escape(p.Path))
	}
	line("largest:")
	for _, q := range r.Largest {
		line("  ", num(q.Bytes), " ", strconv.Itoa(q.Status), " ",
			escape(q.Method), " ", escape(q.Path), " ", formatTime(q.Time))
	}
	line("slowest:")
	for _, q := range r.Slowest {
		line("  ", strconv.FormatFloat(q.Seconds, 'f', 3, 64), " ", strconv.Itoa(q.Status), " ",
			escape(q.Method), " ", escape(q.Path), " ", formatTime(q.Time))
	}
	// bufio.Writer keeps the first write error and returns it here.
	return b.Flush()
}

// formatTime returns t in UTC in the form 2027-03-01T09:00:00Z.
func formatTime(t time.Time) string {
	return t.UTC().Format(timeLayout)
}

// escape returns s with every byte below 0x20 and the byte 0x7f written as
// \x and two lowercase hex digits. Other bytes are kept as they are.
func escape(s string) string {
	i := 0
	for i < len(s) && !isControl(s[i]) {
		i++
	}
	if i == len(s) {
		return s
	}
	const hex = "0123456789abcdef"
	out := make([]byte, 0, len(s)+8)
	out = append(out, s[:i]...)
	for ; i < len(s); i++ {
		c := s[i]
		if isControl(c) {
			out = append(out, '\\', 'x', hex[c>>4], hex[c&0xf])
			continue
		}
		out = append(out, c)
	}
	return string(out)
}

func isControl(c byte) bool { return c < 0x20 || c == 0x7f }
