package diagnostics

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestProbeDoesNotFollowRedirectOrStoreBody(t *testing.T) {
	called := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called++
		w.Header().Set("Location", "https://example.invalid/secret")
		w.WriteHeader(http.StatusFound)
		_, _ = w.Write([]byte("private page"))
	}))
	defer s.Close()
	r := Probe(context.Background(), s.URL, net.DefaultResolver, net.DefaultResolver)
	if r.Status != http.StatusFound || r.Error != "" || called != 1 || r.Location != "https://example.invalid/secret" {
		t.Fatalf("%+v calls=%d", r, called)
	}
}

func TestProbeCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	r := Probe(ctx, "https://example.invalid", net.DefaultResolver, net.DefaultResolver)
	if r.Error == "" || time.Since(start) > time.Second {
		t.Fatalf("cancellation failed: %+v", r)
	}
}

func TestProbeRefusesUntrustedTLS(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("untrusted request sent")
	}))
	defer s.Close()
	r := Probe(context.Background(), s.URL, net.DefaultResolver, net.DefaultResolver)
	if r.Error == "" || r.Status != 0 {
		t.Fatal("untrusted TLS accepted")
	}
}

func TestTunnelDNSErrorNamesTheDialedServer(t *testing.T) {
	r := ProbeResult{VPNDNSError: "lookup a.test on 223.6.6.6:53: dial udp 10.5.0.1:53: i/o timeout"}
	nameDialTarget(&r, "10.5.0.1:53")
	if !strings.HasPrefix(r.VPNDNSError, "查询 10.5.0.1:53") {
		t.Fatalf("dialed server not named: %q", r.VPNDNSError)
	}
	nameDialTarget(&r, "10.5.0.1:53")
	if strings.Count(r.VPNDNSError, "查询 ") != 1 {
		t.Fatalf("prefix applied twice: %q", r.VPNDNSError)
	}
}

func TestProbeTargetsAreCampus(t *testing.T) {
	if len(targets) != 4 {
		t.Fatalf("got %d probes, want 4", len(targets))
	}
	seenPublic := 0
	for _, target := range targets {
		u, err := url.Parse(target.URL)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(u.Hostname(), "tongji.edu.cn") {
			t.Fatalf("unexpected non-campus target %q", target.URL)
		}
		if u.Hostname() == "www.tongji.edu.cn" {
			seenPublic++
		}
	}
	if seenPublic != 1 {
		t.Fatalf("seenPublic = %d, want 1", seenPublic)
	}
}

func TestCampusHostStopsForeignRedirects(t *testing.T) {
	for _, h := range []string{"tongji.edu.cn", "sso.tongji.edu.cn", "www.tongji.edu.cn"} {
		if !campusHost(h) {
			t.Errorf("campusHost(%q) = false", h)
		}
	}
	for _, h := range []string{"ping0.cc", "evil.tongji.edu.cn.example.com", "tongji.edu.cn.evil.com"} {
		if campusHost(h) {
			t.Errorf("campusHost(%q) = true, want false", h)
		}
	}
}
