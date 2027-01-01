// AC#9: --since/--until/--status filters combine.
// A record matches only when it satisfies every filter that is set.

package report

import (
	"testing"
	"time"

	"tally/internal/logline"
)

func TestFilterMatchCombinesSinceUntilStatus(t *testing.T) {
	since := time.Date(2024, 1, 1, 10, 0, 0, 0, time.UTC)
	until := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	set, err := ParseStatusSet("404")
	if err != nil {
		t.Fatalf("ParseStatusSet: %v", err)
	}

	f := Filter{Since: &since, Until: &until, Status: set}

	cases := []struct {
		name   string
		at     time.Time
		status int
		want   bool
	}{
		{"in range and status matches", time.Date(2024, 1, 1, 11, 0, 0, 0, time.UTC), 404, true},
		{"in range but status differs", time.Date(2024, 1, 1, 11, 0, 0, 0, time.UTC), 200, false},
		{"before since, status matches", time.Date(2024, 1, 1, 9, 0, 0, 0, time.UTC), 404, false},
		{"after until, status matches", time.Date(2024, 1, 1, 13, 0, 0, 0, time.UTC), 404, false},
		{"out of range and status differs", time.Date(2024, 1, 1, 13, 0, 0, 0, time.UTC), 500, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := f.Match(logline.Entry{Time: tc.at, Status: tc.status})
			if got != tc.want {
				t.Errorf("Match(%v, %d) = %v, want %v", tc.at, tc.status, got, tc.want)
			}
		})
	}
}

func TestFilterMatchSinceOnlyAndStatus(t *testing.T) {
	since := time.Date(2024, 1, 1, 10, 0, 0, 0, time.UTC)
	set, err := ParseStatusSet("500")
	if err != nil {
		t.Fatalf("ParseStatusSet: %v", err)
	}
	f := Filter{Since: &since, Status: set}

	if !f.Match(logline.Entry{Time: time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC), Status: 500}) {
		t.Errorf("expected match for entry after since with status 500")
	}
	if f.Match(logline.Entry{Time: time.Date(2023, 12, 31, 0, 0, 0, 0, time.UTC), Status: 500}) {
		t.Errorf("expected no match for entry before since")
	}
}
