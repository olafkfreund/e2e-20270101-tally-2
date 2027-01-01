// Command tally reads web server access logs and prints a report: how many
// requests there were, how they ended, which paths are asked for most and
// which responses were largest and slowest.
//
//	tally [flags] [file ...]
//
// Exit codes: 0 a report was printed; 1 a report was printed and the 5xx
// percentage is greater than --max-error-rate; 2 unknown flag or a flag
// value that is not allowed; 3 a file cannot be read or gzip input is
// damaged or cut off. On 2 and 3 nothing is written to standard output.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/big"
	"os"
	"strconv"
	"strings"
	"time"

	"tally/internal/input"
	"tally/internal/logline"
	"tally/internal/report"
)

// Exit codes.
const (
	exitOK        = 0
	exitErrorRate = 1
	exitUsage     = 2
	exitInput     = 3
)

const usage = "usage: tally [--format text|json] [--top N] [--since T] [--until T] [--status S] [--max-error-rate P] [file ...]"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// options holds the parsed command line.
type options struct {
	format       string
	top          int
	filter       report.Filter
	maxErrorRate *big.Rat
	files        []string
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	opts, err := parseArgs(args)
	if err != nil {
		fmt.Fprintf(stderr, "tally: %v\n%s\n", err, usage)
		return exitUsage
	}

	agg := report.New(opts.top, opts.filter)
	err = input.ReadFiles(opts.files, stdin, func(line []byte, tooLong bool) {
		if tooLong {
			agg.AddInvalid()
			return
		}
		e, ok := logline.Parse(string(line))
		if !ok {
			agg.AddInvalid()
			return
		}
		agg.Add(e)
	})
	if err != nil {
		fmt.Fprintf(stderr, "tally: %v\n", err)
		return exitInput
	}

	r := agg.Report()
	// The report is built in memory first so that a failed write never
	// leaves a partial report mixed with an error.
	var out bytes.Buffer
	if err := report.Write(&out, r, opts.format); err != nil {
		fmt.Fprintf(stderr, "tally: %v\n", err)
		return exitInput
	}
	if _, err := stdout.Write(out.Bytes()); err != nil {
		fmt.Fprintf(stderr, "tally: writing output: %v\n", err)
		return exitInput
	}

	if opts.maxErrorRate != nil && r.ErrorRateExceeds(opts.maxErrorRate) {
		return exitErrorRate
	}
	return exitOK
}

// parseArgs parses the flags, which come before the file names.
func parseArgs(args []string) (*options, error) {
	opts := &options{format: report.FormatText, top: report.DefaultTop}

	fs := flag.NewFlagSet("tally", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}

	fs.Func("format", "output format: text or json", func(s string) error {
		if !report.ValidFormat(s) {
			return errors.New("want text or json")
		}
		opts.format = s
		return nil
	})
	fs.Func("top", "most entries per list, 1 to 1000", func(s string) error {
		n, err := parseTop(s)
		if err != nil {
			return err
		}
		opts.top = n
		return nil
	})
	fs.Func("since", "count requests at or after this RFC 3339 time", func(s string) error {
		t, err := parseTime(s)
		if err != nil {
			return err
		}
		opts.filter.Since = &t
		return nil
	})
	fs.Func("until", "count requests before this RFC 3339 time", func(s string) error {
		t, err := parseTime(s)
		if err != nil {
			return err
		}
		opts.filter.Until = &t
		return nil
	})
	fs.Func("status", "count only these statuses, such as 404,5xx", func(s string) error {
		set, err := report.ParseStatusSet(s)
		if err != nil {
			return err
		}
		opts.filter.Status = set
		return nil
	})
	fs.Func("max-error-rate", "exit 1 when the 5xx percentage is greater, 0 to 100", func(s string) error {
		p, err := parsePercent(s)
		if err != nil {
			return err
		}
		opts.maxErrorRate = p
		return nil
	})

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil, errors.New("help requested")
		}
		return nil, errors.New(doubleDash(err.Error()))
	}
	opts.files = fs.Args()
	return opts, nil
}

// doubleDash rewrites the flag package's "-name" in an error message to
// "--name", the form tally documents.
func doubleDash(msg string) string {
	for _, prefix := range []string{"for flag -", "not defined: -", "argument: -"} {
		msg = strings.Replace(msg, prefix, prefix+"-", 1)
	}
	return msg
}

// parseTop parses a decimal integer from report.MinTop to report.MaxTop.
func parseTop(s string) (int, error) {
	if !allDigits(s) {
		return 0, fmt.Errorf("want a whole number from %d to %d", report.MinTop, report.MaxTop)
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < report.MinTop || n > report.MaxTop {
		return 0, fmt.Errorf("want a whole number from %d to %d", report.MinTop, report.MaxTop)
	}
	return n, nil
}

// parseTime parses an RFC 3339 time such as 2027-03-01T10:00:00+01:00.
func parseTime(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, errors.New("want an RFC 3339 time such as 2027-03-01T09:00:00Z")
	}
	return t, nil
}

// parsePercent parses a decimal number from 0 to 100, such as 5 or 2.5,
// exactly, so the error rate can be compared without rounding.
func parsePercent(s string) (*big.Rat, error) {
	bad := errors.New("want a number from 0 to 100")
	if !isDecimal(s) {
		return nil, bad
	}
	p, ok := new(big.Rat).SetString(s)
	if !ok || p.Sign() < 0 || p.Cmp(big.NewRat(100, 1)) > 0 {
		return nil, bad
	}
	return p, nil
}

// isDecimal reports whether s is digits, optionally with one dot that has
// a digit on at least one side, such as "5", "2.5", "0.25" or ".5".
func isDecimal(s string) bool {
	digits, dots := 0, 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c >= '0' && c <= '9':
			digits++
		case c == '.':
			dots++
		default:
			return false
		}
	}
	return digits > 0 && dots <= 1
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
