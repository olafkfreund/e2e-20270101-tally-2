// AC#3: A valid line is one request. An invalid line is only counted, in
// `invalid`, and the rest of the input is still read.
package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

const (
	ac3Good1 = `h - - [01/Mar/2027:10:00:00 +0100] "GET /a HTTP/1.1" 200 100 "-" "ua"`
	ac3Good2 = `h - - [01/Mar/2027:10:00:01 +0100] "GET /b HTTP/1.1" 500 200 "-" "ua"`
)

func ac3Run(t *testing.T, in string) (requests, invalid, bytesSum int64, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run([]string{"--format", "json"}, strings.NewReader(in), &out, &errOut)
	var r struct {
		Requests int64 `json:"requests"`
		Invalid  int64 `json:"invalid"`
		Bytes    int64 `json:"bytes"`
	}
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		t.Fatalf("output is not JSON: %v: %q", err, out.String())
	}
	return r.Requests, r.Invalid, r.Bytes, code
}

func TestInvalidLinesOnlyCountedAndReadingContinues(t *testing.T) {
	tests := []struct {
		name         string
		input        string
		wantRequests int64
		wantInvalid  int64
		wantBytes    int64
	}{
		{"invalid between valid", ac3Good1 + "\nthis is not a log line\n" + ac3Good2 + "\n", 2, 1, 300},
		{"invalid first", "garbage\n" + ac3Good1 + "\n", 1, 1, 100},
		{"invalid last without newline", ac3Good1 + "\ngarbage", 1, 1, 100},
		{"several invalid", "a\n" + ac3Good1 + "\nb\nc\n" + ac3Good2 + "\n", 2, 3, 300},
		{"only invalid", "x\ny\n", 0, 2, 0},
		{"trailing data makes line invalid", ac3Good1 + " extra\n" + ac3Good2 + "\n", 1, 1, 200},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, inv, b, code := ac3Run(t, tt.input)
			if code != 0 && code != 1 {
				t.Errorf("exit code = %d, want a report to be printed", code)
			}
			if req != tt.wantRequests {
				t.Errorf("requests = %d, want %d", req, tt.wantRequests)
			}
			if inv != tt.wantInvalid {
				t.Errorf("invalid = %d, want %d", inv, tt.wantInvalid)
			}
			if b != tt.wantBytes {
				t.Errorf("bytes = %d, want %d", b, tt.wantBytes)
			}
		})
	}
}

func TestInvalidCountedRegardlessOfFilters(t *testing.T) {
	in := ac3Good1 + "\nbad\n" + ac3Good2 + "\n"
	var out, errOut bytes.Buffer
	run([]string{"--format", "json", "--status", "404"}, strings.NewReader(in), &out, &errOut)
	var r struct {
		Requests int64 `json:"requests"`
		Invalid  int64 `json:"invalid"`
	}
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		t.Fatalf("output is not JSON: %v", err)
	}
	if r.Requests != 0 || r.Invalid != 1 {
		t.Errorf("requests=%d invalid=%d, want 0 and 1", r.Requests, r.Invalid)
	}
}
