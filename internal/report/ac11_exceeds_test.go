// AC#11: --max-error-rate exit code 1 using exact percentage.
// The exit code is 1 when the exact percentage of 5xx requests, before
// rounding, is greater than P; with no requests it is 0.
package report

import (
	"math/big"
	"testing"
)

func TestErrorRateExceedsExactPercentage(t *testing.T) {
	cases := []struct {
		name      string
		requests  int64
		errors    int64
		threshold string
		want      bool
	}{
		{"equal is not greater", 100, 5, "5", false},
		{"just above threshold", 100, 5, "4.99", true},
		{"just below threshold", 100, 5, "5.01", false},
		{"one third exact exceeds rounded 33.33", 3, 1, "33.33", true},
		{"one third does not exceed 33.34", 3, 1, "33.34", false},
		{"all errors against 99.99", 4, 4, "99.99", true},
		{"all errors against 100", 4, 4, "100", false},
		{"no errors against 0", 10, 0, "0", false},
		{"one error against 0", 10, 1, "0", true},
		{"no requests is never exceeded", 0, 0, "0", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, ok := new(big.Rat).SetString(tc.threshold)
			if !ok {
				t.Fatalf("bad threshold %q", tc.threshold)
			}
			r := Report{Requests: tc.requests}
			r.Status[4] = tc.errors
			if got := r.ErrorRateExceeds(p); got != tc.want {
				t.Errorf("ErrorRateExceeds(%s) with %d/%d 5xx = %v, want %v",
					tc.threshold, tc.errors, tc.requests, got, tc.want)
			}
		})
	}
}
