// AC#1: Input is read from the named files in the order given; `-` means
// standard input, and with no file name standard input is read. Lines end in
// LF or CRLF, and the last line counts without one. Empty lines are ignored.
package input

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func tfgen_writeTemp(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return p
}

func tfgen_readAll_(paths []string, stdin string) ([]string, error) {
	var got []string
	err := ReadFiles(paths, strings.NewReader(stdin), func(line []byte, tooLong bool) {
		got = append(got, string(line))
	})
	return got, err
}

func TestTFGenReadFilesInOrderAndLineEndings(t *testing.T) {
	dir := t.TempDir()
	a := tfgen_writeTemp(t, dir, "a.log", "a1\na2\n")
	b := tfgen_writeTemp(t, dir, "b.log", "b1\r\nb2\r\n")
	c := tfgen_writeTemp(t, dir, "c.log", "c1\n\nc2\n")
	d := tfgen_writeTemp(t, dir, "d.log", "d1\r\n\r\nd2")

	tests := []struct {
		name  string
		paths []string
		want  []string
	}{
		{"single LF file", []string{a}, []string{"a1", "a2"}},
		{"CRLF file has no carriage returns", []string{b}, []string{"b1", "b2"}},
		{"files read in given order", []string{b, a}, []string{"b1", "b2", "a1", "a2"}},
		{"empty lines are ignored", []string{c}, []string{"c1", "c2"}},
		{"three files in order", []string{a, b, c}, []string{"a1", "a2", "b1", "b2", "c1", "c2"}},
		{"CRLF empty line ignored and last line without ending counts", []string{d}, []string{"d1", "d2"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tfgen_readAll_(tc.paths, "")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTFGenReadFilesStdinWhenNoFiles(t *testing.T) {
	got, err := tfgen_readAll_(nil, "x\r\ny\n\nz")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"x", "y", "z"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestReadFilesDashMeansStdinInOrder(t *testing.T) {
	dir := t.TempDir()
	a := tfgen_writeTemp(t, dir, "a.log", "a1\n")
	b := tfgen_writeTemp(t, dir, "b.log", "b1\n")
	got, err := tfgen_readAll_([]string{a, "-", b}, "s1\ns2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"a1", "s1", "s2", "b1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestTFGenReadFilesMissingFileErrors(t *testing.T) {
	_, err := tfgen_readAll_([]string{filepath.Join(t.TempDir(), "missing.log")}, "")
	if err == nil {
		t.Fatal("expected error for missing file, got nil")
	}
}
