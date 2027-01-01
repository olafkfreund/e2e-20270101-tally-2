package logline

import (
	"strings"
	"testing"
	"time"
)

const example = `host ident user [01/Mar/2027:10:00:00 +0100] "GET /a?x=1 HTTP/1.1" 200 512 "referer" "user agent" 0.250`

func TestParseSpecExample(t *testing.T) {
	e, ok := Parse(example)
	if !ok {
		t.Fatal("spec example line is invalid")
	}
	want := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	if !e.Time.Equal(want) {
		t.Errorf("Time = %v, want %v", e.Time, want)
	}
	if got := e.Time.UTC().Format(time.RFC3339); got != "2027-03-01T09:00:00Z" {
		t.Errorf("UTC time = %s", got)
	}
	if e.Method != "GET" || e.Path != "/a" || !e.HasPath {
		t.Errorf("Method/Path/HasPath = %q %q %v", e.Method, e.Path, e.HasPath)
	}
	if e.Status != 200 || e.Bytes != 512 {
		t.Errorf("Status/Bytes = %d %d", e.Status, e.Bytes)
	}
	if !e.HasSeconds || e.Seconds != 0.25 {
		t.Errorf("Seconds = %v %v", e.Seconds, e.HasSeconds)
	}
}

func TestParseValidVariants(t *testing.T) {
	const pre = `h i u [01/Mar/2027:10:00:00 +0100] `
	tests := []struct {
		name    string
		line    string
		check   func(Entry) bool
		comment string
	}{
		{"no seconds", pre + `"GET /a HTTP/1.1" 200 512 "-" "-"`,
			func(e Entry) bool { return !e.HasSeconds && e.Seconds == 0 }, "no request time"},
		{"integer seconds", pre + `"GET /a HTTP/1.1" 200 512 "-" "-" 3`,
			func(e Entry) bool { return e.HasSeconds && e.Seconds == 3 }, "seconds 3"},
		{"dash size", pre + `"GET /a HTTP/1.1" 304 - "-" "-"`,
			func(e Entry) bool { return e.Bytes == 0 && e.Status == 304 }, "size 0"},
		{"dash request", pre + `"-" 400 0 "-" "-"`,
			func(e Entry) bool { return !e.HasPath && e.Path == "" && e.Method == "" }, "no path"},
		{"two-part request", pre + `"GET /a" 400 0 "-" "-"`,
			func(e Entry) bool { return !e.HasPath }, "no path"},
		{"four-part request", pre + `"GET /a b HTTP/1.1" 400 0 "-" "-"`,
			func(e Entry) bool { return !e.HasPath }, "no path"},
		{"double space request", pre + `"GET  /a HTTP/1.1" 400 0 "-" "-"`,
			func(e Entry) bool { return !e.HasPath }, "no path"},
		{"no HTTP/ prefix", pre + `"GET /a FTP/1.1" 400 0 "-" "-"`,
			func(e Entry) bool { return !e.HasPath }, "no path"},
		{"empty request", pre + `"" 400 0 "-" "-"`,
			func(e Entry) bool { return !e.HasPath }, "no path"},
		{"escaped quote", pre + `"GET /a\"b HTTP/1.1" 200 1 "re\"f" "ua \\ x"`,
			func(e Entry) bool { return e.HasPath && e.Path == `/a\"b` }, "raw text kept"},
		{"spaces in quoted", pre + `"GET /a HTTP/1.1" 200 1 "a b c" "Mozilla/5.0 (X11; Linux)"`,
			func(e Entry) bool { return e.Path == "/a" }, "spaces ok"},
		{"status 100", pre + `"GET /a HTTP/1.1" 100 1 "-" "-"`,
			func(e Entry) bool { return e.Status == 100 }, "status 100"},
		{"status 599", pre + `"GET /a HTTP/1.1" 599 1 "-" "-"`,
			func(e Entry) bool { return e.Status == 599 }, "status 599"},
		{"path with only query", pre + `"GET /p?a?b HTTP/1.1" 200 1 "-" "-"`,
			func(e Entry) bool { return e.Path == "/p" }, "cut at first ?"},
		{"negative offset", `h i u [28/Feb/2028:23:30:00 -0230] "GET /a HTTP/1.1" 200 1 "-" "-"`,
			func(e Entry) bool { return e.Time.Equal(time.Date(2028, 2, 29, 2, 0, 0, 0, time.UTC)) }, "offset applied"},
		{"leap day", `h i u [29/Feb/2028:00:00:00 +0000] "GET /a HTTP/1.1" 200 1 "-" "-"`,
			func(e Entry) bool { return e.Time.Day() == 29 }, "leap day"},
		{"control bytes kept", pre + "\"GET /a\x1b[31m HTTP/1.1\" 200 1 \"-\" \"-\"",
			func(e Entry) bool { return e.Path == "/a\x1b[31m" }, "raw path"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, ok := Parse(tt.line)
			if !ok {
				t.Fatalf("line is invalid: %q", tt.line)
			}
			if !tt.check(e) {
				t.Errorf("%s: got %+v", tt.comment, e)
			}
		})
	}
}

func TestParseInvalid(t *testing.T) {
	const ts = `[01/Mar/2027:10:00:00 +0100]`
	const tail = ` "GET /a HTTP/1.1" 200 512 "-" "-"`
	lines := map[string]string{
		"empty":                "",
		"garbage":              "hello world",
		"empty host":           ` i u ` + ts + tail,
		"missing user":         `h i ` + ts + tail,
		"double space fields":  `h  i u ` + ts + tail,
		"two spaces before ts": `h i u  ` + ts + tail,
		"leading space":        ` h i u ` + ts + tail,
		"trailing space":       `h i u ` + ts + tail + ` `,
		"trailing after secs":  `h i u ` + ts + tail + ` 0.5 `,
		"extra field":          `h i u ` + ts + tail + ` 0.5 x`,
		"extra quoted":         `h i u ` + ts + tail + ` "x"`,
		"no space before secs": `h i u ` + ts + tail + `0.5`,
		"secs trailing dot":    `h i u ` + ts + tail + ` 1.`,
		"secs leading dot":     `h i u ` + ts + tail + ` .5`,
		"secs negative":        `h i u ` + ts + tail + ` -1`,
		"secs exponent":        `h i u ` + ts + tail + ` 1e3`,
		"secs two dots":        `h i u ` + ts + tail + ` 1.2.3`,
		"secs huge":            `h i u ` + ts + tail + ` 1` + strings.Repeat("0", 400),
		"status 099":           `h i u ` + ts + ` "GET /a HTTP/1.1" 099 1 "-" "-"`,
		"status 600":           `h i u ` + ts + ` "GET /a HTTP/1.1" 600 1 "-" "-"`,
		"status 2 digits":      `h i u ` + ts + ` "GET /a HTTP/1.1" 20 1 "-" "-"`,
		"status 4 digits":      `h i u ` + ts + ` "GET /a HTTP/1.1" 2000 1 "-" "-"`,
		"status letters":       `h i u ` + ts + ` "GET /a HTTP/1.1" 2xx 1 "-" "-"`,
		"size negative":        `h i u ` + ts + ` "GET /a HTTP/1.1" 200 -1 "-" "-"`,
		"size empty":           `h i u ` + ts + ` "GET /a HTTP/1.1" 200  "-" "-"`,
		"size letters":         `h i u ` + ts + ` "GET /a HTTP/1.1" 200 12a "-" "-"`,
		"size double dash":     `h i u ` + ts + ` "GET /a HTTP/1.1" 200 -- "-" "-"`,
		"size overflow":        `h i u ` + ts + ` "GET /a HTTP/1.1" 200 99999999999999999999 "-" "-"`,
		"size decimal":         `h i u ` + ts + ` "GET /a HTTP/1.1" 200 1.5 "-" "-"`,
		"unclosed request":     `h i u ` + ts + ` "GET /a HTTP/1.1 200 1 - -`,
		"unquoted request":     `h i u ` + ts + ` GET 200 1 "-" "-"`,
		"escaped final quote":  `h i u ` + ts + ` "GET /a HTTP/1.1" 200 1 "-" "-\"`,
		"trailing backslash":   `h i u ` + ts + ` "GET /a HTTP/1.1" 200 1 "-" "-\`,
		"missing user agent":   `h i u ` + ts + ` "GET /a HTTP/1.1" 200 1 "-"`,
		"missing referer":      `h i u ` + ts + ` "GET /a HTTP/1.1" 200 1`,
		"no brackets":          `h i u 01/Mar/2027:10:00:00 +0100` + tail,
		"unclosed bracket":     `h i u [01/Mar/2027:10:00:00 +0100` + tail,
		"bad month":            `h i u [01/Foo/2027:10:00:00 +0100]` + tail,
		"lowercase month":      `h i u [01/mar/2027:10:00:00 +0100]` + tail,
		"numeric month":        `h i u [01/003/2027:10:00:00 +0100]` + tail,
		"single digit day":     `h i u [1/Mar/2027:10:00:00 +0100]` + tail,
		"single digit hour":    `h i u [01/Mar/2027:1:00:00 +0100]` + tail,
		"two digit year":       `h i u [01/Mar/27:10:00:00 +0100]` + tail,
		"day 00":               `h i u [00/Mar/2027:10:00:00 +0100]` + tail,
		"day 32":               `h i u [32/Mar/2027:10:00:00 +0100]` + tail,
		"feb 30":               `h i u [30/Feb/2027:10:00:00 +0100]` + tail,
		"feb 29 non-leap":      `h i u [29/Feb/2027:10:00:00 +0100]` + tail,
		"hour 24":              `h i u [01/Mar/2027:24:00:00 +0100]` + tail,
		"minute 60":            `h i u [01/Mar/2027:10:60:00 +0100]` + tail,
		"second 60":            `h i u [01/Mar/2027:10:00:60 +0100]` + tail,
		"no offset":            `h i u [01/Mar/2027:10:00:00]` + tail,
		"offset no sign":       `h i u [01/Mar/2027:10:00:00 0100]` + tail,
		"offset colon":         `h i u [01/Mar/2027:10:00:00 +01:00]` + tail,
		"offset Z":             `h i u [01/Mar/2027:10:00:00 Z]` + tail,
		"offset minutes 60":    `h i u [01/Mar/2027:10:00:00 +0160]` + tail,
		"offset hours 24":      `h i u [01/Mar/2027:10:00:00 +2400]` + tail,
		"fractional seconds":   `h i u [01/Mar/2027:10:00:00.5 +0100]` + tail,
		"iso time":             `h i u [2027-03-01T10:00:00+01:00]` + tail,
		"space in time":        `h i u [01/Mar/2027:10:00:00  +0100]` + tail,
		"tab separator":        "h\ti u " + ts + tail,
	}
	for name, line := range lines {
		t.Run(name, func(t *testing.T) {
			if e, ok := Parse(line); ok {
				t.Errorf("line is valid, want invalid: %q -> %+v", line, e)
			}
		})
	}
}

func TestParseTabInHostIsAccepted(t *testing.T) {
	// host, ident and user only must not hold a space; other bytes are
	// allowed, so "h\ti" is one field and the line lacks a user field.
	line := "h\ti x u [01/Mar/2027:10:00:00 +0100] \"GET /a HTTP/1.1\" 200 1 \"-\" \"-\""
	if _, ok := Parse(line); !ok {
		t.Errorf("line is invalid: %q", line)
	}
}

func TestParseLongLineIsLinear(t *testing.T) {
	// A long line of backslashes and quotes must not make the parser slow
	// or crash it.
	line := `h i u [01/Mar/2027:10:00:00 +0100] "` + strings.Repeat(`\"`, 500000) + `" 200 1 "-" "-"`
	e, ok := Parse(line)
	if !ok || e.HasPath {
		t.Errorf("ok=%v HasPath=%v", ok, e.HasPath)
	}
}
