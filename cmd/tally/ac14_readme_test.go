// AC#14: README documents build, usage, test, all flags and exit codes.
// README.md explains how to build (`go build`), use and test (`go test`) the
// tool, and lists every flag (written with two dashes) and every exit code.
package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func readReadme(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatalf("cannot read README.md: %v", err)
	}
	return string(b)
}

func TestReadmeMentionsBuildUseAndTest(t *testing.T) {
	readme := readReadme(t)
	cases := []string{"go build", "go test", "tally"}
	for _, want := range cases {
		t.Run(want, func(t *testing.T) {
			if !strings.Contains(readme, want) {
				t.Errorf("README.md does not mention %q", want)
			}
		})
	}
}

func TestReadmeListsEveryFlagWithTwoDashes(t *testing.T) {
	readme := readReadme(t)
	flags := []string{
		"--format",
		"--top",
		"--since",
		"--until",
		"--status",
		"--max-error-rate",
	}
	for _, f := range flags {
		t.Run(f, func(t *testing.T) {
			if !strings.Contains(readme, f) {
				t.Errorf("README.md does not list flag %q", f)
			}
		})
	}
}

func TestReadmeListsEveryExitCode(t *testing.T) {
	readme := readReadme(t)
	for _, code := range []string{"0", "1", "2", "3"} {
		t.Run(code, func(t *testing.T) {
			re := regexp.MustCompile(`(?m)(^|[^0-9.])` + code + `([^0-9.]|$)`)
			if !re.MatchString(readme) {
				t.Errorf("README.md does not mention exit code %s", code)
			}
		})
	}
	if !strings.Contains(strings.ToLower(readme), "exit") {
		t.Errorf("README.md does not mention exit codes")
	}
}
