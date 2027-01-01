// Package input reads access log lines from files and standard input.
//
// Input may be plain text or gzip-compressed; gzip is recognised by its
// magic bytes (1f 8b), not by the file name, and every member of a
// multi-member gzip stream is read. Lines end in LF or CRLF, the last line
// counts without a line ending, and empty lines are skipped.
package input

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
)

// MaxLineLength is the longest line, in bytes without its line ending,
// that is passed on as content. Longer lines are reported as too long.
const MaxLineLength = 1048576

// Stdin is the file name that stands for standard input.
const Stdin = "-"

// LineFunc receives each non-empty line. When tooLong is true the line was
// longer than MaxLineLength and line is nil. The line slice is only valid
// until LineFunc returns.
type LineFunc func(line []byte, tooLong bool)

// ReadFiles reads the named files in order and calls fn for every line.
// The name "-" means stdin; with no names stdin is read. The first file
// that cannot be opened or read, or holds damaged or cut-off gzip data,
// stops reading and its error is returned.
func ReadFiles(names []string, stdin io.Reader, fn LineFunc) error {
	if len(names) == 0 {
		names = []string{Stdin}
	}
	for _, name := range names {
		if err := readFile(name, stdin, fn); err != nil {
			return err
		}
	}
	return nil
}

func readFile(name string, stdin io.Reader, fn LineFunc) error {
	label := name
	var r io.Reader
	if name == Stdin {
		label = "standard input"
		r = stdin
	} else {
		f, err := os.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		r = f
	}
	if err := Read(r, fn); err != nil {
		return fmt.Errorf("%s: %w", label, err)
	}
	return nil
}

// Read reads r, decompressing it when it starts with the gzip magic bytes,
// and calls fn for every line.
func Read(r io.Reader, fn LineFunc) error {
	br := bufio.NewReaderSize(r, 64*1024)
	magic, err := br.Peek(2)
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	if !isGzip(magic) {
		return scanLines(br, fn)
	}
	zr, err := gzip.NewReader(br)
	if err != nil {
		return gzipError(err)
	}
	defer zr.Close()
	if err := scanLines(zr, fn); err != nil {
		return gzipError(err)
	}
	return nil
}

func gzipError(err error) error {
	if errors.Is(err, io.EOF) {
		err = io.ErrUnexpectedEOF
	}
	return fmt.Errorf("gzip: %w", err)
}

// scanLines splits r into lines. Lines longer than MaxLineLength are not
// buffered beyond MaxLineLength+1 bytes; the rest is discarded up to the
// next LF.
func scanLines(r io.Reader, fn LineFunc) error {
	br := bufio.NewReaderSize(r, 64*1024)
	// Content plus a possible CR before LF fits in MaxLineLength+1 bytes;
	// anything more is too long whatever follows.
	const keep = MaxLineLength + 1
	var buf []byte
	tooLong := false
	emit := func(atLF bool) {
		if !tooLong && atLF && len(buf) > 0 && buf[len(buf)-1] == '\r' {
			buf = buf[:len(buf)-1]
		}
		switch {
		case tooLong || len(buf) > MaxLineLength:
			fn(nil, true)
		case len(buf) > 0:
			fn(buf, false)
		}
		buf = buf[:0]
		tooLong = false
	}
	for {
		chunk, err := br.ReadSlice('\n')
		atLF := len(chunk) > 0 && chunk[len(chunk)-1] == '\n'
		if atLF {
			chunk = chunk[:len(chunk)-1]
		}
		if !tooLong {
			if len(buf)+len(chunk) > keep {
				tooLong = true
				buf = buf[:0]
			} else {
				buf = append(buf, chunk...)
			}
		}
		if atLF {
			emit(true)
		}
		switch {
		case err == nil, errors.Is(err, bufio.ErrBufferFull):
			continue
		case errors.Is(err, io.EOF):
			if tooLong || len(buf) > 0 {
				emit(false)
			}
			return nil
		default:
			return err
		}
	}
}

// isGzip reports whether b starts with the gzip magic bytes.
func isGzip(b []byte) bool {
	return bytes.HasPrefix(b, []byte{0x1f, 0x8b})
}
