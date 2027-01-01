// AC#12: Exit 2 on usage errors, exit 3 on input errors, empty stdout.
package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestExitCodesOnUsageAndInputErrors(t *testing.T) {
	cases := []struct {
		name     string
		args     []string
		stdin    string
		wantCode int
	}{
		{"unknown flag is usage error", []string{"--no-such-flag"}, "", 2},
		{"invalid flag value is usage error", []string{"--top", "abc"}, "", 2},
		{"nonexistent input file is input error", []string{"/nonexistent/path/access.log"}, "", 3},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			got := run(tc.args, strings.NewReader(tc.stdin), &stdout, &stderr)
			if got != tc.wantCode {
				t.Errorf("exit code = %d, want %d", got, tc.wantCode)
			}
			if stdout.Len() != 0 {
				t.Errorf("stdout = %q, want empty", stdout.String())
			}
		})
	}
}
