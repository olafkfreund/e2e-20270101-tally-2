// AC#2: Gzip detected by magic bytes (1f 8b), not by name, in files and on
// standard input, and all members of a multi-member gzip stream are read.
package input_test

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tally/internal/input"
)

func tfgen_gz(t *testing.T, s string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := w.Write([]byte(s)); err != nil {
		t.Fatalf("gzip write: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	return b.Bytes()
}

// readAll calls the target and collects lines. Signature is adjusted later.
func tfgen_readAll(t *testing.T, paths []string, stdin string) ([]string, error) {
	t.Helper()
	var lines []string
	err := input.ReadFiles(paths, strings.NewReader(stdin), func(line []byte, tooLong bool) {
		lines = append(lines, string(line))
	})
	return lines, err
}

func TestGzipDetectedByMagicBytesNotName(t *testing.T) {
	data := tfgen_gz(t, "a\nb\n")
	if data[0] != 0x1f || data[1] != 0x8b {
		t.Fatalf("test input is not gzip: % x", data[:2])
	}
	dir := t.TempDir()
	for _, name := range []string{"plain.log", "x.gz", "noext"} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := tfgen_readAll(t, []string{p}, "")
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", name, err)
		}
		if want := []string{"a", "b"}; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
}

func TestPlainFileNamedGzIsNotDecompressed(t *testing.T) {
	p := filepath.Join(t.TempDir(), "plain.gz")
	if err := os.WriteFile(p, []byte("x\ny\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := tfgen_readAll(t, []string{p}, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := []string{"x", "y"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestGzipMultiMemberFile(t *testing.T) {
	data := append(tfgen_gz(t, "one\ntwo\n"), tfgen_gz(t, "three\n")...)
	data = append(data, tfgen_gz(t, "four\n")...)
	p := filepath.Join(t.TempDir(), "multi.log")
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := tfgen_readAll(t, []string{p}, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := []string{"one", "two", "three", "four"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestGzipOnStdinMultiMember(t *testing.T) {
	data := append(tfgen_gz(t, "one\n"), tfgen_gz(t, "two\n")...)
	got, err := tfgen_readAll(t, nil, string(data))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := []string{"one", "two"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestGzipOnStdinViaDash(t *testing.T) {
	got, err := tfgen_readAll(t, []string{"-"}, string(tfgen_gz(t, "p\nq\n")))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := []string{"p", "q"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
