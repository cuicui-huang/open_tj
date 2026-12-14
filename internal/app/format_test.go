package app

import (
	"testing"
	"time"

	"open-tj.local/opentj/internal/diagnostics"
)

func TestBytesAndRateParts(t *testing.T) {
	if got := Bytes(512); got != "512 B" {
		t.Fatalf("Bytes(512) = %q", got)
	}
	if got := Bytes(1536); got != "1.5 KB" {
		t.Fatalf("Bytes(1536) = %q", got)
	}
	if got := Bytes(2048); got != "2 KB" {
		t.Fatalf("Bytes(2048) = %q", got)
	}
	if v, u := RateParts(4.4 * 1024 * 1024); v != "4.4" || u != "MB/s" {
		t.Fatalf("RateParts = %q %q", v, u)
	}
	if v, u := RateParts(1.25 * 1024); v != "1.25" || u != "KB/s" {
		t.Fatalf("RateParts = %q %q", v, u)
	}
}

func TestDurationAndExplainProbe(t *testing.T) {
	start := time.Unix(1000, 0)
	if got := Duration(start, start.Add(65*time.Second)); got != "01:05" {
		t.Fatalf("Duration = %q", got)
	}
	if got := Duration(start, start.Add(3665*time.Second)); got != "1:01:05" {
		t.Fatalf("Duration = %q", got)
	}
	if got := ProbeLevel(diagnostics.ProbeResult{Status: 200}); got != 0 {
		t.Fatalf("ProbeLevel ok = %d", got)
	}
	if got := ProbeLevel(diagnostics.ProbeResult{VPNDNSError: "timeout"}); got != 1 {
		t.Fatalf("ProbeLevel warn = %d", got)
	}
	if got := ProbeLevel(diagnostics.ProbeResult{Status: 502}); got != 2 {
		t.Fatalf("ProbeLevel err = %d", got)
	}
}
