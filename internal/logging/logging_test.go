package logging

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSanitizeRedactsSecrets(t *testing.T) {
	cases := []struct {
		in  string
		bad string
	}{
		{"POST uname=2250001&pwd=mySecret123&method=LDAP3", "mySecret123"},
		{"Cookie: ANsession=abc123def", "abc123def"},
		{"Authorization: Bearer eyJhbGciOiJIUzI1NiJ9", "eyJhbGciOiJIUzI1NiJ9"},
		{"https://user:pass123@vpn.tongji.cn/login", "pass123"},
		{"token=deadbeef0123", "deadbeef0123"},
	}
	for _, tc := range cases {
		got := Sanitize(tc.in)
		if strings.Contains(got, tc.bad) {
			t.Errorf("Sanitize(%q) leaked %q: %q", tc.in, tc.bad, got)
		}
		if !strings.Contains(got, "[REDACTED]") {
			t.Errorf("Sanitize(%q) missing marker: %q", tc.in, got)
		}
	}
}

func TestWriteAddsTimestampLevelAndSanitizes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "logs", "connections.jsonl")
	sink := NewSink(path)
	sink.Write("log", map[string]any{"level": "warning", "message": "failed with password=hunter2"})
	sink.Write("reconnecting", map[string]any{"seconds": 2})

	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	var lines []map[string]any
	for scanner.Scan() {
		var line map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &line); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, line)
	}
	if len(lines) != 2 {
		t.Fatalf("%d lines", len(lines))
	}
	if msg, _ := lines[0]["message"].(string); strings.Contains(msg, "hunter2") {
		t.Fatalf("leaked secret to JSONL: %q", msg)
	}
	if lines[1]["level"] != "warning" {
		t.Fatalf("derived level %v", lines[1])
	}
}

func TestNilSinkAndRotation(t *testing.T) {
	var nilSink *Sink
	nilSink.Write("log", nil)

	NewSink("").Write("log", map[string]any{"message": "memory only"})

	dir := t.TempDir()
	path := filepath.Join(dir, "connections.jsonl")
	if err := os.WriteFile(path, []byte(strings.Repeat("x", maxBytes+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	NewSink(path).Write("log", nil)
	if _, err := os.Stat(path + ".previous"); err != nil {
		t.Fatalf("rotated file: %v", err)
	}
}
