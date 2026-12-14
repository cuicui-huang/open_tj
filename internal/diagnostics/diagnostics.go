// Package diagnostics probes campus HTTPS targets to verify system DNS,
// tunnel DNS, TCP/TLS reachability, and intranet vs public internet routing.
package diagnostics

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strings"
	"sync"
	"time"
)

// ProbeResult captures DNS, TCP, TLS, and HTTP timings for a single probe URL.
type ProbeResult struct {
	nextLocation    string
	Location        string        `json:"redirect_location,omitempty"`
	Redirects       []ProbeResult `json:"redirects,omitempty"`
	URL             string        `json:"url"`
	SystemAddresses []string      `json:"system_addresses,omitempty"`
	SystemDNSError  string        `json:"system_dns_error,omitempty"`
	VPNAddresses    []string      `json:"vpn_addresses,omitempty"`
	VPNDNSError     string        `json:"vpn_dns_error,omitempty"`
	SystemDNSMS     int64         `json:"system_dns_ms"`
	VPNDNSMS        int64         `json:"vpn_dns_ms"`
	TCPMS           int64         `json:"tcp_ms"`
	TLSMS           int64         `json:"tls_ms"`
	FirstByteMS     int64         `json:"first_byte_ms"`
	TotalMS         int64         `json:"total_ms"`
	Status          int           `json:"http_status,omitempty"`
	Error           string        `json:"error,omitempty"`
	Label           string        `json:"label,omitempty"`
	Proves          string        `json:"proves,omitempty"`
}

// Target describes a campus diagnostic destination.
type Target struct {
	URL    string
	Label  string
	Proves string
}

var targets = []Target{
	{URL: "https://xlcp.tongji.edu.cn", Label: "校园网关", Proves: "网关可达，认证服务在线"},
	{URL: "https://software.tongji.edu.cn", Label: "软件镜像站", Proves: "校内资源可访问"},
	{URL: "https://sso.tongji.edu.cn", Label: "统一身份认证", Proves: "单点登录服务在线"},
	{URL: "https://www.tongji.edu.cn", Label: "同济主页", Proves: "公网访问正常"},
}

// TunnelResolver returns a resolver targeting the first VPN DNS server.
func TunnelResolver(dns []string) *net.Resolver {
	if len(dns) == 0 {
		return net.DefaultResolver
	}
	addr := dns[0]
	if _, _, err := net.SplitHostPort(addr); err != nil {
		addr = net.JoinHostPort(addr, "53")
	}
	return &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, addr)
		},
	}
}

// Probe tests a single HTTPS URL using the given system and VPN resolvers.
func Probe(ctx context.Context, target string, system, vpn *net.Resolver) ProbeResult {
	result := ProbeResult{URL: target}
	if u, err := url.Parse(target); err == nil {
		u.RawQuery = ""
		u.Fragment = ""
		result.URL = u.String()
	}
	req, err := http.NewRequestWithContext(ctx, "GET", target, nil)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	lookup := func(resolver *net.Resolver) ([]string, int64, string) {
		start := time.Now()
		lookupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		addresses, err := resolver.LookupHost(lookupCtx, req.URL.Hostname())
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		return addresses, time.Since(start).Milliseconds(), msg
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		result.SystemAddresses, result.SystemDNSMS, result.SystemDNSError = lookup(system)
	}()
	go func() {
		defer wg.Done()
		result.VPNAddresses, result.VPNDNSMS, result.VPNDNSError = lookup(vpn)
	}()
	wg.Wait()

	dialer := &net.Dialer{Timeout: 5 * time.Second, Resolver: system}
	transport := &http.Transport{
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 8 * time.Second,
		DisableKeepAlives:     true,
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport:     transport,
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	start := time.Now()
	var mu sync.Mutex
	trace := &httptrace.ClientTrace{
		ConnectDone: func(network, addr string, err error) {
			mu.Lock()
			if err == nil {
				result.TCPMS = time.Since(start).Milliseconds()
			}
			mu.Unlock()
		},
		TLSHandshakeDone: func(_ tls.ConnectionState, err error) {
			mu.Lock()
			if err == nil {
				result.TLSMS = time.Since(start).Milliseconds()
			}
			mu.Unlock()
		},
		GotFirstResponseByte: func() {
			mu.Lock()
			result.FirstByteMS = time.Since(start).Milliseconds()
			mu.Unlock()
		},
	}
	req = req.WithContext(httptrace.WithClientTrace(ctx, trace))
	response, err := client.Do(req)
	if err != nil {
		result.Error = err.Error()
	} else {
		result.Status = response.StatusCode
		if location, lerr := response.Location(); lerr == nil && location.User == nil {
			result.nextLocation = location.String()
			location.RawQuery = ""
			location.Fragment = ""
			result.Location = location.String()
		}
		_, err = io.Copy(io.Discard, io.LimitReader(response.Body, 32768))
		_ = response.Body.Close()
		if err != nil {
			result.Error = err.Error()
		}
	}
	mu.Lock()
	result.TotalMS = time.Since(start).Milliseconds()
	mu.Unlock()
	return result
}

// ProbeSites checks all four campus targets using dns as the tunnel resolver.
func ProbeSites(ctx context.Context, dns string) []ProbeResult {
	var results []ProbeResult
	if dns != "" {
		addr := dns
		if _, _, err := net.SplitHostPort(addr); err != nil {
			addr = net.JoinHostPort(addr, "53")
		}
		results = ProbeSitesWith(ctx, net.DefaultResolver, TunnelResolver([]string{addr}))
		for i := range results {
			nameDialTarget(&results[i], addr)
		}
		return results
	}
	return ProbeSitesWith(ctx, net.DefaultResolver, net.DefaultResolver)
}

func nameDialTarget(r *ProbeResult, addr string) {
	if r.VPNDNSError != "" && !strings.HasPrefix(r.VPNDNSError, "查询 ") {
		r.VPNDNSError = fmt.Sprintf("查询 %s 失败：%s", addr, r.VPNDNSError)
	}
	for i := range r.Redirects {
		nameDialTarget(&r.Redirects[i], addr)
	}
}

// ProbeSitesWith runs the campus targets concurrently with explicit resolvers.
func ProbeSitesWith(ctx context.Context, system, vpn *net.Resolver) []ProbeResult {
	results := make([]ProbeResult, len(targets))
	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Add(1)
		go func(i int, target string) {
			defer wg.Done()
			results[i] = Probe(ctx, target, system, vpn)
			results[i].Label = targets[i].Label
			results[i].Proves = targets[i].Proves
			seen := map[string]bool{target: true}
			next := results[i].nextLocation
			for hops := 0; next != "" && hops < 5 && ctx.Err() == nil; hops++ {
				u, err := url.Parse(next)
				if err != nil || (u.Scheme != "https" && u.Scheme != "http") || !campusHost(u.Hostname()) {
					break
				}
				if seen[next] {
					results[i].Error = "检测到重定向循环"
					break
				}
				seen[next] = true
				hop := Probe(ctx, next, system, vpn)
				results[i].Redirects = append(results[i].Redirects, hop)
				next = hop.nextLocation
			}
		}(i, t.URL)
	}
	wg.Wait()
	return results
}

func campusHost(host string) bool {
	return strings.HasSuffix(host, ".tongji.edu.cn") || host == "tongji.edu.cn"
}

// ProbeSummary formats probe results as a multi-line diagnostic string.
func ProbeSummary(results []ProbeResult) string {
	message := "连接诊断："
	for _, r := range results {
		state := fmt.Sprintf("HTTP %d，%d ms", r.Status, r.TotalMS)
		if r.Error != "" {
			state = r.Error
		}
		message += fmt.Sprintf("\n%s：%s；系统 DNS %d ms，VPN DNS %d ms", r.URL, state, r.SystemDNSMS, r.VPNDNSMS)
		for _, hop := range r.Redirects {
			status := fmt.Sprintf("HTTP %d，%d ms", hop.Status, hop.TotalMS)
			if hop.Error != "" {
				status = hop.Error
			}
			message += fmt.Sprintf("\n  → %s：%s", hop.URL, status)
		}
	}
	return message
}
