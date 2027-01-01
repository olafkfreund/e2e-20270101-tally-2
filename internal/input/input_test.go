package input

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type result struct {
	lines   []string
	tooLong int
	order   []string // "L" for a line, "T" for too long
}

func collect() (*result, LineFunc) {
	res := &result{}
	return res, func(line []byte, tooLong bool) {
		if tooLong {
			if line != nil {
				panic("too long line must be nil")
			}
			res.tooLong++
			res.order = append(res.order, "T")
			return
		}
		res.lines = append(res.lines, string(line))
		res.order = append(res.order, "L")
	}
}

func gz(t *testing.T, parts ...string) []byte {
	t.Helper()
	var out bytes.Buffer
	for _, p := range parts {
		w := gzip.NewWriter(&out)
		if _, err := w.Write([]byte(p)); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return out.Bytes()
}

func writeFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestReadLineEndings(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []string
	}{
		{"empty", "", nil},
		{"lf", "a\nb\n", []string{"a", "b"}},
		{"crlf", "a\r\nb\r\n", []string{"a", "b"}},
		{"mixed", "a\r\nb\nc", []string{"a", "b", "c"}},
		{"last without ending", "a\nb", []string{"a", "b"}},
		{"empty lines skipped", "\n\na\n\r\n\nb\n\n", []string{"a", "b"}},
		{"only newlines", "\n\r\n\n", nil},
		{"cr inside kept", "a\rb\n", []string{"a\rb"}},
		{"spaces kept", " a \n", []string{" a "}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, fn := collect()
			if err := Read(strings.NewReader(c.in), fn); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(res.lines, c.want) {
				t.Fatalf("got %q, want %q", res.lines, c.want)
			}
			if res.tooLong != 0 {
				t.Fatalf("unexpected too long lines: %d", res.tooLong)
			}
		})
	}
}

func TestReadLongLines(t *testing.T) {
	max := strings.Repeat("x", MaxLineLength)
	over := strings.Repeat("y", MaxLineLength+1)
	huge := strings.Repeat("z", 3*MaxLineLength+17)
	cases := []struct {
		name      string
		in        string
		wantOrder []string
		wantLines []string
	}{
		{"max lf", max + "\nok\n", []string{"L", "L"}, []string{max, "ok"}},
		{"max crlf", max + "\r\nok\n", []string{"L", "L"}, []string{max, "ok"}},
		{"max at eof", max, []string{"L"}, []string{max}},
		{"over lf", "a\n" + over + "\nok\n", []string{"L", "T", "L"}, []string{"a", "ok"}},
		{"over crlf", over + "\r\nok\r\n", []string{"T", "L"}, []string{"ok"}},
		{"over at eof", "a\n" + over, []string{"L", "T"}, []string{"a"}},
		{"huge", huge + "\nok\n" + huge + "\r\n", []string{"T", "L", "T"}, []string{"ok"}},
		{"max plus cr at eof", max + "\r", []string{"T"}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, fn := collect()
			if err := Read(strings.NewReader(c.in), fn); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(res.order, c.wantOrder) {
				t.Fatalf("order %v, want %v", res.order, c.wantOrder)
			}
			if len(res.lines) != len(c.wantLines) {
				t.Fatalf("got %d lines, want %d", len(res.lines), len(c.wantLines))
			}
			for i := range res.lines {
				if res.lines[i] != c.wantLines[i] {
					t.Fatalf("line %d differs (len %d, want len %d)", i, len(res.lines[i]), len(c.wantLines[i]))
				}
			}
		})
	}
}

func TestReadGzip(t *testing.T) {
	res, fn := collect()
	if err := Read(bytes.NewReader(gz(t, "a\nb\r\n", "c\n\nd")), fn); err != nil {
		t.Fatal(err)
	}
	want := []string{"a", "b", "c", "d"}
	if !reflect.DeepEqual(res.lines, want) {
		t.Fatalf("got %q, want %q", res.lines, want)
	}
}

func TestReadGzipLongLine(t *testing.T) {
	over := strings.Repeat("y", MaxLineLength+1)
	res, fn := collect()
	if err := Read(bytes.NewReader(gz(t, over+"\nok\n")), fn); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(res.order, []string{"T", "L"}) || res.lines[0] != "ok" {
		t.Fatalf("got order %v lines %q", res.order, res.lines)
	}
}

func TestReadNotGzip(t *testing.T) {
	// A single 1f byte, or 1f not followed by 8b, is plain text.
	for _, in := range []string{"\x1f", "\x1fa\n", "\x8b\x1f\n"} {
		res, fn := collect()
		if err := Read(strings.NewReader(in), fn); err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if len(res.lines) != 1 {
			t.Fatalf("%q: got %q", in, res.lines)
		}
	}
}

func TestReadDamagedGzip(t *testing.T) {
	good := gz(t, "a\nb\nc\n", "d\n")
	corrupt := append([]byte(nil), good...)
	// Flip a byte in the CRC of the first member.
	first := gz(t, "a\nb\nc\n")
	corrupt[len(first)-6] ^= 0xff

	cases := map[string][]byte{
		"magic only":      {0x1f, 0x8b},
		"header cut":      good[:5],
		"cut in data":     good[:len(first)/2],
		"cut in trailer":  good[:len(first)-3],
		"cut second":      good[:len(good)-2],
		"bad checksum":    corrupt,
		"trailing junk":   append(append([]byte(nil), good...), []byte("junk data")...),
		"bad header byte": append([]byte{0x1f, 0x8b, 0x00}, good[3:]...),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			_, fn := collect()
			if err := Read(bytes.NewReader(data), fn); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

type failReader struct{}

func (failReader) Read([]byte) (int, error) { return 0, errors.New("boom") }

func TestReadError(t *testing.T) {
	_, fn := collect()
	if err := Read(io.MultiReader(strings.NewReader("a\n"), failReader{}), fn); err == nil {
		t.Fatal("expected an error")
	}
}

func TestReadFilesOrderAndStdin(t *testing.T) {
	dir := t.TempDir()
	a := writeFile(t, dir, "a.log", []byte("a1\na2"))
	b := writeFile(t, dir, "b.txt", gz(t, "b1\n"))

	res, fn := collect()
	if err := ReadFiles([]string{b, "-", a, "-"}, strings.NewReader("s1\r\n"), fn); err != nil {
		t.Fatal(err)
	}
	want := []string{"b1", "s1", "a1", "a2"}
	if !reflect.DeepEqual(res.lines, want) {
		t.Fatalf("got %q, want %q", res.lines, want)
	}
}

func TestReadFilesNoNamesReadsStdin(t *testing.T) {
	res, fn := collect()
	if err := ReadFiles(nil, bytes.NewReader(gz(t, "x\n", "y\n")), fn); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(res.lines, []string{"x", "y"}) {
		t.Fatalf("got %q", res.lines)
	}
}

func TestReadFilesErrors(t *testing.T) {
	dir := t.TempDir()
	good := writeFile(t, dir, "good.log", []byte("a\n"))
	bad := writeFile(t, dir, "bad.log.gz", gz(t, "a\n")[:10])
	missing := filepath.Join(dir, "missing.log")

	for name, names := range map[string][]string{
		"missing":   {good, missing},
		"directory": {dir},
		"bad gzip":  {good, bad},
	} {
		t.Run(name, func(t *testing.T) {
			_, fn := collect()
			err := ReadFiles(names, strings.NewReader(""), fn)
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), names[len(names)-1]) {
				t.Fatalf("error %q does not name the file", err)
			}
		})
	}

	_, fn := collect()
	err := ReadFiles([]string{"-"}, bytes.NewReader([]byte{0x1f, 0x8b, 8}), fn)
	if err == nil || !strings.Contains(err.Error(), "standard input") {
		t.Fatalf("got %v, want a standard input error", err)
	}
}
