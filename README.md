# Tally

`tally` reads web server access logs (Combined Log Format, optionally
followed by the request time in seconds) and prints a report: how many
requests there were, how they ended, which paths are asked for most, and
which responses were largest and slowest. Its exit code tells a script
whether too many requests failed.

Go 1.23 or later, standard library only. The tool only reads the files it
is given; it writes no files and uses no network.

## Build

    go build -o tally ./cmd/tally

`go build ./...` builds everything.

## Use

    tally [flags] [file ...]

Flags come before the file names and are written `--name value` or
`--name=value`.

- Files are read in the order given. `-` means standard input, and with no
  file name standard input is read.
- Gzip input (recognised by its first bytes `1f 8b`, not by the file name)
  is read transparently, in files and on standard input, including
  multi-member streams.
- Lines end in LF or CRLF; empty lines are ignored. A line that is not a
  valid log line, or is longer than 1048576 bytes, is only counted in
  `invalid`.

### Flags

| Flag | Meaning |
| --- | --- |
| `--format text\|json` | Output format. Default `text`. |
| `--top N` | Most entries kept in each of `top_paths`, `largest` and `slowest`, 1 to 1000. Default 10. |
| `--since T` | Count only requests at or after `T` (RFC 3339, e.g. `2027-03-01T09:00:00Z`). |
| `--until T` | Count only requests before `T` (RFC 3339). |
| `--status S` | Count only the given statuses: comma-separated codes (`100` to `599`) and classes (`1xx` to `5xx`), e.g. `404,5xx`. |
| `--max-error-rate P` | Exit with 1 when the exact percentage of 5xx requests is greater than `P` (0 to 100). |

Filters combine. Invalid lines are counted whatever the filters are.

### Output

Text output (default):

    requests: 3
    invalid: 0
    bytes: 700
    status: 1xx=0 2xx=2 3xx=0 4xx=0 5xx=1
    error_rate: 33.33%
    top paths:
      2 600 /a
      1 100 /b
    largest:
      500 200 GET /a 2027-03-01T09:00:00Z
    slowest:
      1.500 500 POST /b 2027-03-01T09:00:02Z

Control bytes in methods and paths are written as `\xNN`.

`--format json` prints one JSON object with the keys `requests`, `invalid`,
`bytes`, `status`, `error_rate`, `top_paths`, `largest` and `slowest`.

### Exit codes

| Code | Meaning |
| --- | --- |
| 0 | A report was printed. |
| 1 | A report was printed, but the 5xx percentage is greater than `--max-error-rate`. |
| 2 | Unknown flag, or a flag value that is not allowed. |
| 3 | A file cannot be read, or gzip input is damaged or cut off. |

On exit codes 2 and 3 a message is written to standard error and nothing to
standard output.

## Test

    go test ./...

`go vet ./...` should also succeed.
