# TraceHarbor

TraceHarbor converts a browser HAR recording into a standalone, offline performance report. Use it to compare a slow page with a newer version and find the requests worth investigating. Built locally with AI assistance for a Go capstone.

## Motivation

A page can load faster while one of its API calls still fails. Comparing two long browser logs by hand makes that easy to miss. TraceHarbor puts the timing changes and individual failures in one report, so developers can investigate without sending a network recording to an external service.

## Quick Start

[Download the demo report](https://raw.githubusercontent.com/ynnuSunny/traceharbor/main/demo.html) using **Save link as**, or clone the project and open the included file.

    git clone https://github.com/ynnuSunny/traceharbor.git
    cd traceharbor


Open `demo.html` in a browser. The demo compares two synthetic captures. The longest request drops from 1,100 ms to 480 ms, but the API still has a 503 response. Select Failures to isolate it. Sort by Longest first to investigate the next bottleneck.

In Windows PowerShell, install Go 1.22 or newer, open this folder and run

    go build -o TraceHarbor.exe .
    .\TraceHarbor.exe -base samples/before.har -out comparison.html samples/after.har
    Start-Process .\comparison.html

On macOS or Linux with Go 1.22 or newer, run

    go build -o traceharbor .
    ./traceharbor -base samples/before.har -out comparison.html samples/after.har

## Usage

For your own data, open your browser's developer tools, choose Network, reload the page and export a sanitized HAR. Keep recordings private. Run the program with a new filename for each report. The output path must not exist.

    .\TraceHarbor.exe -out my-page.html my-recording.har

### Run a performance check on Linux or macOS

Go 1.22 or newer, standard library only. Run from the project directory.

    go test -cover ./...
    go vet ./...
    go build -o traceharbor .
    ./traceharbor -base samples/before.har -p95 500 -out check.html samples/after.har

The program exits with 0 for success, 1 for invalid arguments or file errors, and 2 when P95 exceeds the optional positive threshold in milliseconds. It writes the report even on a budget failure. Flags go before the current file.

## How it works

1. Read log.entries from HAR JSON. Require HTTP(S) URLs, RFC3339 timestamps, nonnegative durations in milliseconds and response statuses. A malformed entry stops the run and reports its position.
2. Assign host aliases in input order. Request IDs are original entry numbers starting at one. Use those IDs to find the original request in the local recording.
3. Sort start and end events, counting ends before starts at the same instant. This gives peak concurrent requests without double-counting adjacent intervals. Zero-length events do not contribute. The span includes idle gaps.
4. Sort durations and select the nearest-rank 95th percentile. In small samples this may be the maximum. Failures include status 0 and HTTP 400 or above. Known body totals omit missing and negative body sizes. The wait segment is clamped to request duration. Missing waits appear as zero.
5. Embed only the derived fields in an HTML template. Baseline comparisons subtract baseline totals from current totals. Filters affect the waterfall only. No server, external library or internet connection is needed to read the report.

## Limits and privacy

No raw domains, paths, query strings, cookies, headers or response contents are copied into the report. Timing, sizes and status codes can still reveal patterns. Review any report before sharing. Only use trusted files. Parsing and browser rendering use memory proportional to the recording size. Sorting takes O(n log n) time. Capture span is not a browser page-load metric. For fair comparisons use the same flow, device, cache state and network conditions.

## Contributing

1. Fork the repository, clone your fork and create a branch from `main`.
2. Add a small synthetic example or regression test for the behavior you want to change. Keep real recordings out of commits.
3. Run `gofmt -w main.go main_test.go`, `go test ./...` and `go vet ./...`.
4. For dashboard changes, generate a fresh report from both samples and verify the host and failure filters.
5. Open a pull request against `main` describing the issue, expected behavior and tests you ran.
