// AC#8: --top N bounds (1..1000, default 10)
package main

import "testing"

func TestParseTopValid(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want int
	}{
		{"lower bound", "1", 1},
		{"mid", "25", 25},
		{"upper bound", "1000", 1000},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := parseTop(c.in)
			if err != nil {
				t.Fatalf("parseTop(%q) unexpected error: %v", c.in, err)
			}
			if got != c.want {
				t.Errorf("parseTop(%q) = %d, want %d", c.in, got, c.want)
			}
		})
	}
}

func TestParseArgsTopDefault(t *testing.T) {
	opts, err := parseArgs([]string{"access.log"})
	if err != nil {
		t.Fatalf("parseArgs unexpected error: %v", err)
	}
	if opts.top != 10 {
		t.Errorf("default top = %d, want 10", opts.top)
	}
}

func TestParseTopInvalid(t *testing.T) {
	cases := []struct {
		name string
		in   string
	}{
		{"empty", ""},
		{"zero", "0"},
		{"negative", "-1"},
		{"above upper bound", "1001"},
		{"non numeric", "abc"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := parseTop(c.in); err == nil {
				t.Errorf("parseTop(%q) expected error, got nil", c.in)
			}
		})
	}
}
