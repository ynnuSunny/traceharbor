package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"io"
	"math"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"
)

//go:embed template.html
var page string

// Only decode the fields required for the report. Never export raw URLs.
type Entry struct {
	Started  string `json:"startedDateTime"`
	Time     *float64
	Request  struct{ URL string }
	Response struct {
		Status   *int
		BodySize *int64
		Content  struct{ MimeType string }
	}
	Timings struct{ Wait float64 }
}
type Row struct {
	ID, Host, Kind        string
	Status                int
	Start, Duration, Wait float64
	Bytes                 int64
}
type Summary struct {
	Span                  float64
	Bytes                 int64
	Errors, Unknown, Peak int
	P95                   float64
	Count                 int
}
type Report struct {
	Current  Summary
	Baseline *Summary
	Rows     []Row
}

func kind(m string) string {
	m = strings.ToLower(strings.Split(m, ";")[0])
	switch {
	case strings.HasPrefix(m, "image/"):
		return "Image"
	case strings.Contains(m, "javascript"):
		return "Script"
	case strings.Contains(m, "json"):
		return "JSON"
	case strings.Contains(m, "css"):
		return "Style"
	case strings.Contains(m, "html"):
		return "HTML"
	case strings.Contains(m, "font"):
		return "Font"
	}
	return "Other"
}
func analyze(r io.Reader) (Summary, []Row, error) {
	var har struct{ Log struct{ Entries []Entry } }
	var zero Summary
	if err := json.NewDecoder(r).Decode(&har); err != nil {
		return zero, nil, errors.New("invalid HAR JSON")
	}
	entries := har.Log.Entries
	if len(entries) == 0 {
		return zero, nil, errors.New("missing or empty log.entries")
	}
	var first time.Time
	times := make([]time.Time, len(entries))
	for i, e := range entries {
		t, err := time.Parse(time.RFC3339Nano, e.Started)
		if err != nil || e.Time == nil || *e.Time < 0 || e.Response.Status == nil {
			return zero, nil, fmt.Errorf("entry %d needs an RFC3339 start, nonnegative time and response status", i+1)
		}
		times[i] = t
		if i == 0 || t.Before(first) {
			first = t
		}
	}
	var s Summary
	var rows []Row
	var durations []float64
	type event struct {
		at     float64
		change int
	}
	var events []event
	hosts := map[string]string{}
	for i, e := range entries {
		u, err := url.Parse(e.Request.URL)
		if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return zero, nil, fmt.Errorf("entry %d needs an HTTP(S) URL", i+1)
		}
		host := strings.ToLower(u.Hostname())
		if hosts[host] == "" {
			hosts[host] = fmt.Sprintf("H%02d", len(hosts)+1)
		}
		row := Row{ID: fmt.Sprintf("%03d", i+1), Host: hosts[host], Kind: kind(e.Response.Content.MimeType), Status: *e.Response.Status, Start: times[i].Sub(first).Seconds() * 1000, Duration: *e.Time, Wait: math.Min(*e.Time, math.Max(0, e.Timings.Wait)), Bytes: -1}
		if v := e.Response.BodySize; v != nil && *v >= 0 {
			row.Bytes = *v
			s.Bytes += *v
		} else {
			s.Unknown++
		}
		if row.Status == 0 || row.Status >= 400 {
			s.Errors++
		}
		end := row.Start + row.Duration
		s.Span = math.Max(s.Span, end)
		if row.Duration > 0 {
			events = append(events, event{row.Start, 1}, event{end, -1})
		}
		durations = append(durations, row.Duration)
		rows = append(rows, row)
	}
	sort.Slice(events, func(i, j int) bool {
		a, b := events[i], events[j]
		if a.at == b.at {
			return a.change < b.change
		}
		return a.at < b.at
	})
	active := 0
	for _, ev := range events {
		active += ev.change
		if active > s.Peak {
			s.Peak = active
		}
	}
	sort.Float64s(durations)
	s.Count = len(rows)
	s.P95 = durations[int(math.Ceil(.95*float64(s.Count)))-1]
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Start < rows[j].Start })
	return s, rows, nil
}
func read(path string) (Summary, []Row, error) {
	f, err := os.Open(path)
	if err != nil {
		return Summary{}, nil, err
	}
	defer f.Close()
	return analyze(f)
}
func render(w io.Writer, d Report) error {
	t, err := template.New("report").Parse(page)
	if err != nil {
		return err
	}
	return t.Execute(w, d)
}
func run() int {
	base := flag.String("base", "", "baseline HAR")
	out := flag.String("out", "report.html", "new HTML output path")
	budget := flag.Float64("p95", 0, "fail with exit 2 above this many ms (0 disables)")
	flag.Parse()
	if flag.NArg() != 1 || *budget < 0 {
		fmt.Fprintln(os.Stderr, "usage: traceharbor [-base before.har] [-out result.html] [-p95 500] after.har")
		return 1
	}
	var d Report
	var err error
	d.Current, d.Rows, err = read(flag.Arg(0))
	if err == nil && *base != "" {
		var s Summary
		s, _, err = read(*base)
		d.Baseline = &s
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	f, err := os.OpenFile(*out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	err = render(f, d)
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		os.Remove(*out)
		fmt.Fprintln(os.Stderr, "could not save report")
		return 1
	}
	s := d.Current
	fmt.Printf("%d requests | %.1f ms span | %.1f ms p95 | %d failures | peak %d concurrent\n", s.Count, s.Span, s.P95, s.Errors, s.Peak)
	if *budget > 0 && s.P95 > *budget {
		fmt.Fprintln(os.Stderr, "p95 budget exceeded")
		return 2
	}
	return 0
}
func main() { os.Exit(run()) }
