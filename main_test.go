package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func capture(rows ...string) string { return `{"log":{"entries":[` + strings.Join(rows, ",") + `]}}` }
func item(start, ms int) string {
	return fmt.Sprintf(`{"startedDateTime":"2026-01-01T00:00:00.%03dZ","time":%d,"request":{"url":"https://private.example/account?token=SECRET","headers":[{"name":"Cookie","value":"PRIVATE"}]},"response":{"status":200,"content":{"mimeType":"image/png","text":"HIDDEN"}}}`, start, ms)
}
func TestConcurrency(t *testing.T) {
	for _, c := range []struct {
		entries []string
		peak    int
		span    float64
	}{
		{[]string{item(100, 50), item(0, 100), item(40, 0)}, 1, 150},
		{[]string{item(20, 40), item(0, 100), item(10, 25)}, 3, 100},
		{[]string{item(50, 0)}, 0, 0},
	} {
		s, r, err := analyze(strings.NewReader(capture(c.entries...)))
		if err != nil || s.Peak != c.peak || s.Span != c.span || r[0].Start != 0 {
			t.Fatal(s, err)
		}
	}
}
func TestNearestRank(t *testing.T) {
	var rows []string
	for i := 1; i <= 20; i++ {
		rows = append(rows, item(i, i))
	}
	s, _, err := analyze(strings.NewReader(capture(rows...)))
	if err != nil || s.P95 != 19 {
		t.Fatal(s, err)
	}
}
func TestPrivacy(t *testing.T) {
	s, r, err := analyze(strings.NewReader(capture(item(0, 2))))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err = render(&buf, Report{s, &s, r}); err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"private.example", "/account", "SECRET", "PRIVATE", "HIDDEN"} {
		if strings.Contains(buf.String(), secret) {
			t.Errorf("leaked %q", secret)
		}
	}
	if !strings.Contains(buf.String(), "H01") {
		t.Fatal("missing host alias")
	}
}
func TestBadInput(t *testing.T) {
	for _, raw := range []string{"{", "{}", capture(), capture(item(0, -1)), capture(strings.Replace(item(0, 1), "https:", "file:", 1)), capture("{}")} {
		if _, _, err := analyze(strings.NewReader(raw)); err == nil {
			t.Error("accepted invalid input")
		}
	}
}
func TestDemo(t *testing.T) {
	s, r, err := read("samples/after.har")
	if err != nil || s.Count != 10 || s.Span != 680 || s.P95 != 480 || s.Peak != 6 || s.Unknown != 1 || s.Errors != 1 || s.Bytes != 200025 || r[2].Host != r[1].Host {
		t.Fatal(s, err)
	}
}
