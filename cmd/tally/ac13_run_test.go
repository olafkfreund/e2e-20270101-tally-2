package main

// AC#13: Repo builds, vets, and has Go tests.
// This test proves the command builds and runs end to end, and that each
// package of the repo carries Go test files.

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const ac13Line = `10.0.0.1 - bob [01/Mar/2027:10:00:00 +0100] "GET /a HTTP/1.1" 200 500 "-" "agent/1.0"` + "\n"

func TestAC13RunPrintsReportAndExitsZero(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run(nil, strings.NewReader(ac13Line), &out, &errOut)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, errOut.String())
	}
	if !strings.Contains(out.String(), "requests: 1\n") {
		t.Errorf("output %q lacks %q", out.String(), "requests: 1")
	}
}

func TestAC13UnknownFlagExitsTwo(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run([]string{"--bogus"}, strings.NewReader(""), &out, &errOut)
	if code != 2 {
		t.Errorf("exit code = %d, want 2", code)
	}
	if out.Len() != 0 {
		t.Errorf("stdout = %q, want empty", out.String())
	}
}

func TestAC13EveryPackageHasGoTests(t *testing.T) {
	dirs := []string{
		".",
		filepath.Join("..", "..", "internal", "input"),
		filepath.Join("..", "..", "internal", "logline"),
		filepath.Join("..", "..", "internal", "report"),
	}
	for _, d := range dirs {
		d := d
		t.Run(d, func(t *testing.T) {
			matches, err := filepath.Glob(filepath.Join(d, "*_test.go"))
			if err != nil {
				t.Fatal(err)
			}
			if len(matches) == 0 {
				t.Errorf("no *_test.go files in %s", d)
			}
		})
	}
	if _, err := os.Stat(filepath.Join("..", "..", "go.mod")); err != nil {
		t.Errorf("go.mod missing: %v", err)
	}
}
