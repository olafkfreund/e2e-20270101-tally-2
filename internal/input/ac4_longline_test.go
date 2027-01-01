// AC#4: Line length limit 1048576 bytes.
// Lines up to 1048576 bytes must be read successfully; a line longer than
// 1048576 bytes (1048577) must be reported as too long.

package input

import (
	"strings"
	"testing"
)

func TestReadLineLengthLimit(t *testing.T) {
	atLimit := strings.Repeat("a", 1048576)
	overLimit := strings.Repeat("a", 1048577)

	if len(atLimit) != 1048576 {
		t.Fatalf("setup: len(atLimit) = %d, want 1048576", len(atLimit))
	}
	if len(overLimit) != 1048577 {
		t.Fatalf("setup: len(overLimit) = %d, want 1048577", len(overLimit))
	}

	t.Run("line at limit is accepted", func(t *testing.T) {
		calls, tooLongCalls, gotLen := 0, 0, 0
		err := Read(strings.NewReader(atLimit+"\n"), func(line []byte, tooLong bool) {
			calls++
			if tooLong {
				tooLongCalls++
			}
			gotLen = len(line)
		})
		if err != nil {
			t.Errorf("expected no error for 1048576-byte line, got %v", err)
		}
		if calls != 1 || tooLongCalls != 0 {
			t.Errorf("calls=%d tooLong=%d, want 1 and 0", calls, tooLongCalls)
		}
		if gotLen != 1048576 {
			t.Errorf("line length = %d, want 1048576", gotLen)
		}
	})

	t.Run("line over limit is reported too long", func(t *testing.T) {
		calls, tooLongCalls := 0, 0
		_ = Read(strings.NewReader(overLimit+"\n"), func(line []byte, tooLong bool) {
			calls++
			if tooLong {
				tooLongCalls++
			}
		})
		if calls != 1 || tooLongCalls != 1 {
			t.Errorf("calls=%d tooLong=%d, want 1 and 1 for 1048577-byte line", calls, tooLongCalls)
		}
	})
}
