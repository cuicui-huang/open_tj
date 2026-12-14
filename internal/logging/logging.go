// Package logging provides unified log sanitization, structured log entries,
// and rotating JSONL diagnostic persistence on macOS (memory-only when path is empty).
package logging

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"
)

const maxBytes = 2 * 1024 * 1024

var (
	authHeaderPattern = regexp.MustCompile(`(?i)(authorization\s*[:=]\s*(?:bearer|basic)\s+)\S+`)
	kvSecretPattern   = regexp.MustCompile(`(?i)(password|passwd|pwd|cookie|set-cookie|token|secret|authorization)\s*[:=]\s*("[^"]*"|'[^']*'|[^\s,;&]+)`)
	urlCredPattern    = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://[^/\s:@]+:)([^@\s/]+)(@)`)
	formPwdPattern    = regexp.MustCompile(`(?i)\b(pwd|password|token)=([^&\s]+)`)
)

// Sanitize redacts passwords, cookies, tokens, and authorization secrets from log text.
func Sanitize(text string) string {
	if text == "" {
		return ""
	}
	text = urlCredPattern.ReplaceAllString(text, `${1}[REDACTED]${3}`)
	text = authHeaderPattern.ReplaceAllString(text, `${1}[REDACTED]`)
	text = formPwdPattern.ReplaceAllString(text, `${1}=[REDACTED]`)
	text = kvSecretPattern.ReplaceAllString(text, `${1}=[REDACTED]`)
	return text
}

// Entry represents a single structured log item shared between Go and React.
type Entry struct {
	ID        int    `json:"id"`
	Timestamp string `json:"timestamp"`
	Level     string `json:"level"`
	Component string `json:"component"`
	Message   string `json:"message"`
}

// Sink appends one JSON object per line to a file. A nil Sink or empty path
// discards file writes cleanly (used on Android where memory logs are default).
type Sink struct {
	mu   sync.Mutex
	path string
}

// NewSink returns a rotating JSONL file sink writing to path.
func NewSink(path string) *Sink {
	return &Sink{path: path}
}

// Write appends a sanitized diagnostic event to the JSONL log file.
func (s *Sink) Write(event string, fields map[string]any) {
	if s == nil || s.path == "" {
		return
	}
	sanitized := make(map[string]any, len(fields)+3)
	for k, v := range fields {
		switch val := v.(type) {
		case string:
			sanitized[k] = Sanitize(val)
		default:
			sanitized[k] = val
		}
	}
	if _, ok := sanitized["timestamp"]; !ok {
		sanitized["timestamp"] = time.Now().UTC().Format(time.RFC3339Nano)
	}
	sanitized["event"] = event
	if _, ok := sanitized["level"]; !ok {
		sanitized["level"] = levelFor(event)
	}
	data, err := json.Marshal(sanitized)
	if err != nil {
		return
	}
	data = append(data, '\n')

	s.mu.Lock()
	defer s.mu.Unlock()
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	if info, err := os.Stat(s.path); err == nil && info.Size() > maxBytes {
		_ = os.Rename(s.path, s.path+".previous")
	}
	f, err := os.OpenFile(s.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	_, _ = f.Write(data)
	_ = f.Close()
}

func levelFor(event string) string {
	switch event {
	case "reconnecting":
		return "warning"
	case "failed":
		return "error"
	default:
		return "info"
	}
}
