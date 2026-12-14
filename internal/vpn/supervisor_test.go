package vpn

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"open-tj.local/opentj/internal/diagnostics"
	"open-tj.local/opentj/internal/platform"
	"open-tj.local/opentj/internal/protocol"
	"open-tj.local/opentj/internal/tunnel"
)

type fakeDevice struct {
	closed chan struct{}
	once   sync.Once
}

func newFakeDevice() *fakeDevice { return &fakeDevice{closed: make(chan struct{})} }
func (d *fakeDevice) ReadPacket() ([]byte, error) {
	<-d.closed
	return nil, io.EOF
}
func (d *fakeDevice) WritePacket([]byte) error { return nil }
func (d *fakeDevice) Close() error {
	d.once.Do(func() { close(d.closed) })
	return nil
}
func (d *fakeDevice) Name() string { return "utun99" }

type fakeSession struct {
	dev     *fakeDevice
	report  platform.RestoreReport
	onClose func()
}

func (s *fakeSession) Device() tunnel.Device { return s.dev }
func (s *fakeSession) Interface() string     { return s.dev.Name() }
func (s *fakeSession) Close() platform.RestoreReport {
	_ = s.dev.Close()
	if s.onClose != nil {
		s.onClose()
	}
	return s.report
}

type fakeProvider struct {
	mu           sync.Mutex
	restore      platform.RestoreReport
	authErr      error
	watchCh      chan platform.NetworkChange
	openCount    atomic.Int32
	cleanupCount atomic.Int32
}

func (p *fakeProvider) Supported() bool { return true }
func (p *fakeProvider) Authorize(context.Context, platform.TunnelProgress) error {
	return p.authErr
}
func (p *fakeProvider) PrepareNetwork(context.Context, string) (*platform.NetworkContext, error) {
	return &platform.NetworkContext{}, nil
}
func (p *fakeProvider) OpenTunnel(context.Context, platform.TunnelParams, platform.TunnelProgress) (platform.TunnelSession, error) {
	p.openCount.Add(1)
	p.mu.Lock()
	r := p.restore
	p.mu.Unlock()
	return &fakeSession{dev: newFakeDevice(), report: r}, nil
}
func (p *fakeProvider) WatchNetwork(ctx context.Context) <-chan platform.NetworkChange {
	return p.watchCh
}
func (p *fakeProvider) UpdateStatus(string, string, bool) {}
func (p *fakeProvider) CleanupIdle()                    { p.cleanupCount.Add(1) }

type testReporter struct {
	mu          sync.Mutex
	states      []State
	results     []Result
	reconnects  []int
	probes      [][]diagnostics.ProbeResult
	connected   int
	sleeping    int
	connectedCh chan struct{}
	probesCh    chan struct{}
}

func newTestReporter() *testReporter {
	return &testReporter{
		connectedCh: make(chan struct{}, 8),
		probesCh:    make(chan struct{}, 8),
	}
}

func (r *testReporter) StateChanged(state State, status, detail string) {
	r.mu.Lock()
	r.states = append(r.states, state)
	r.mu.Unlock()
}
func (r *testReporter) Progress(message, component string, probes []diagnostics.ProbeResult) {
	if component == "diagnostics" {
		r.mu.Lock()
		r.probes = append(r.probes, probes)
		r.mu.Unlock()
		select {
		case r.probesCh <- struct{}{}:
		default:
		}
	}
}
func (r *testReporter) Connected(iface string, dns []string) {
	r.mu.Lock()
	r.connected++
	r.mu.Unlock()
	select {
	case r.connectedCh <- struct{}{}:
	default:
	}
}
func (r *testReporter) Reconnecting(seconds int) {
	r.mu.Lock()
	r.reconnects = append(r.reconnects, seconds)
	r.mu.Unlock()
}
func (r *testReporter) Sleeping() {
	r.mu.Lock()
	r.sleeping++
	r.mu.Unlock()
}
func (r *testReporter) Result(res Result) {
	r.mu.Lock()
	r.results = append(r.results, res)
	r.mu.Unlock()
}
func (r *testReporter) Log(level, component, message string) {}
func (r *testReporter) Traffic(tunnel.TrafficSample)        {}

func startFakeGateway(t *testing.T, onTunnel func(net.Conn, int)) *httptest.Server {
	t.Helper()
	var attempts atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/prx/000/http/localhost/login":
			_ = r.ParseForm()
			if r.Form.Get("pwd") == "wrong" {
				w.WriteHeader(http.StatusOK)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "ANsession", Value: "tok"})
			w.Header().Set("Location", "/prx/000/http/localhost/welcome")
			w.WriteHeader(http.StatusFound)
		case "/prx/000/http/localhost/logout":
			w.WriteHeader(http.StatusFound)
		case "/prx/000/http/localhost/vpntunnel":
			n := int(attempts.Add(1))
			c, rw, err := w.(http.Hijacker).Hijack()
			if err != nil {
				return
			}
			defer c.Close()
			_, _ = rw.WriteString("HTTP/1.1 201 Created\r\n\r\n")
			_ = rw.Flush()
			for i, kind := range []byte{0x51, 0x55} {
				req := make([]byte, 16)
				if _, err = io.ReadFull(rw, req); err != nil {
					return
				}
				length := binary.LittleEndian.Uint32(req[12:])
				_, _ = io.CopyN(io.Discard, rw, int64(length))
				data := []byte(`{"keepalive_interval":30}`)
				if i == 1 {
					data = []byte(`{"client_ipv4":16777226,"dns_servers":[{"ipv4":["10.0.0.1"]}]}`)
				}
				_ = protocol.WriteAll(c, protocol.ConfigRequest(kind, data))
			}
			onTunnel(c, n)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func gatewayConfig(srv *httptest.Server, p platform.TunnelProvider) Config {
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	return Config{
		Gateway:        "example.com",
		GatewayAddress: srv.Listener.Addr().String(),
		TLS:            &tls.Config{RootCAs: pool, ServerName: "example.com"},
		Provider:       p,
		ProbeFn: func(ctx context.Context, dns string) []diagnostics.ProbeResult {
			return []diagnostics.ProbeResult{{Label: "校园网关", Status: 200}}
		},
		SleepFn: func(ctx context.Context, d time.Duration) error {
			return ctx.Err()
		},
	}
}

func TestSupervisorNormalDisconnectPropagatesRestoreConfirmation(t *testing.T) {
	srv := startFakeGateway(t, func(c net.Conn, _ int) {
		_, _ = io.Copy(io.Discard, c)
	})
	p := &fakeProvider{
		restore: platform.RestoreReport{
			HostNetworkModified: true,
			CleanupConfirmed:    true,
			ParentStateRestored: true,
			OuterRouteRestored:  true,
		},
	}
	rep := newTestReporter()
	sup := New(gatewayConfig(srv, p), rep)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		sup.Run(ctx, protocol.Credentials{Username: "u", Password: "ok", Method: "LDAP3"})
		close(done)
	}()

	<-rep.connectedCh
	<-rep.probesCh
	cancel()
	<-done

	rep.mu.Lock()
	defer rep.mu.Unlock()
	if len(rep.results) != 1 {
		t.Fatalf("results = %d, want 1", len(rep.results))
	}
	res := rep.results[0]
	if res.Site == nil || !res.Site.NetworkRestored() {
		t.Fatalf("P0 regression: restore report lost! got %+v", res.Site)
	}
	if len(rep.probes) != 1 {
		t.Fatalf("expected auto diagnostics on connect, got %d", len(rep.probes))
	}
	if p.cleanupCount.Load() != 1 {
		t.Fatalf("cleanupCount = %d, want 1", p.cleanupCount.Load())
	}
}

func TestSupervisorFailedRestoreTriggersRecoveryRequired(t *testing.T) {
	srv := startFakeGateway(t, func(c net.Conn, _ int) {
		_, _ = io.Copy(io.Discard, c)
	})
	p := &fakeProvider{
		restore: platform.RestoreReport{
			HostNetworkModified:    true,
			CleanupConfirmed:       false,
			ParentStateRestored:    false,
			OuterRouteRestored:     false,
			NetworkRestoreFailures: []string{"DNS 恢复失败"},
		},
	}
	rep := newTestReporter()
	sup := New(gatewayConfig(srv, p), rep)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		sup.Run(ctx, protocol.Credentials{Username: "u", Password: "ok", Method: "LDAP3"})
		close(done)
	}()

	<-rep.connectedCh
	<-rep.probesCh
	cancel()
	<-done

	rep.mu.Lock()
	defer rep.mu.Unlock()
	last := rep.states[len(rep.states)-1]
	if last != StateRecoveryRequired {
		t.Fatalf("last state = %q, want %q", last, StateRecoveryRequired)
	}
}

func TestSupervisorReconnectBackoffAndGatewayKillStop(t *testing.T) {
	srv := startFakeGateway(t, func(c net.Conn, attempt int) {
		if attempt < 3 {
			// Simulate abrupt network drop after tunnel comes up.
			time.Sleep(20 * time.Millisecond)
			_ = c.Close()
			return
		}
		// Third attempt: gateway actively terminates with reason 1 (preempted).
		_ = protocol.WriteAll(c, protocol.ATP(2, 1))
		time.Sleep(50 * time.Millisecond)
	})
	p := &fakeProvider{
		restore: platform.RestoreReport{
			HostNetworkModified: true,
			CleanupConfirmed:    true,
			ParentStateRestored: true,
			OuterRouteRestored:  true,
		},
	}
	rep := newTestReporter()
	cfg := gatewayConfig(srv, p)
	cfg.SleepFn = func(ctx context.Context, d time.Duration) error { return nil }
	sup := New(cfg, rep)

	sup.Run(context.Background(), protocol.Credentials{Username: "u", Password: "ok", Method: "LDAP3"})

	rep.mu.Lock()
	defer rep.mu.Unlock()
	if p.openCount.Load() != 3 {
		t.Fatalf("openCount = %d, want 3", p.openCount.Load())
	}
	if len(rep.reconnects) != 2 || rep.reconnects[0] != 2 || rep.reconnects[1] != 2 {
		// Connected resets attempt counter, so each drop after Connected starts at 2s.
		t.Fatalf("reconnects = %v, want [2 2]", rep.reconnects)
	}
	lastRes := rep.results[len(rep.results)-1]
	if lastRes.Site == nil || lastRes.Site.GatewayReason != 1 {
		t.Fatalf("lastRes = %+v", lastRes.Site)
	}
	if rep.states[len(rep.states)-1] != StateFailed {
		t.Fatalf("last state = %q, want failed", rep.states[len(rep.states)-1])
	}
}

func TestSupervisorAuthFailureStopsImmediately(t *testing.T) {
	srv := startFakeGateway(t, func(c net.Conn, _ int) {})
	p := &fakeProvider{}
	rep := newTestReporter()
	sup := New(gatewayConfig(srv, p), rep)

	sup.Run(context.Background(), protocol.Credentials{Username: "u", Password: "wrong", Method: "LDAP3"})

	rep.mu.Lock()
	defer rep.mu.Unlock()
	if len(rep.results) != 1 || len(rep.reconnects) != 0 {
		t.Fatalf("auth failure should stop immediately without retries: results=%d reconnects=%v", len(rep.results), rep.reconnects)
	}
	if rep.states[len(rep.states)-1] != StateFailed {
		t.Fatalf("last state = %q, want failed", rep.states[len(rep.states)-1])
	}
}

func TestSupervisorNetworkSwitchReconnects(t *testing.T) {
	srv := startFakeGateway(t, func(c net.Conn, _ int) {
		_, _ = io.Copy(io.Discard, c)
	})
	watch := make(chan platform.NetworkChange, 4)
	p := &fakeProvider{watchCh: watch}
	rep := newTestReporter()
	sup := New(gatewayConfig(srv, p), rep)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		sup.Run(ctx, protocol.Credentials{Username: "u", Password: "ok", Method: "LDAP3"})
		close(done)
	}()

	<-rep.connectedCh
	watch <- platform.NetworkChange{Available: true, Generation: 2, Transport: "移动网络"}
	<-rep.connectedCh
	<-rep.probesCh
	cancel()
	<-done

	if p.openCount.Load() != 2 {
		t.Fatalf("expected 2 tunnel openings across network switch, got %d", p.openCount.Load())
	}
}

func TestSupervisorSleepAndWake(t *testing.T) {
	srv := startFakeGateway(t, func(c net.Conn, _ int) {
		_, _ = io.Copy(io.Discard, c)
	})
	p := &fakeProvider{
		restore: platform.RestoreReport{
			HostNetworkModified: true,
			CleanupConfirmed:    true,
			ParentStateRestored: true,
			OuterRouteRestored:  true,
		},
	}
	rep := newTestReporter()
	sup := New(gatewayConfig(srv, p), rep)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		sup.Run(ctx, protocol.Credentials{Username: "u", Password: "ok", Method: "LDAP3"})
		close(done)
	}()

	<-rep.connectedCh
	sup.Sleep()
	time.Sleep(50 * time.Millisecond)
	sup.Wake()
	<-rep.connectedCh
	<-rep.probesCh
	cancel()
	<-done

	rep.mu.Lock()
	defer rep.mu.Unlock()
	if rep.sleeping == 0 || p.openCount.Load() != 2 {
		t.Fatalf("sleeping=%d openCount=%d", rep.sleeping, p.openCount.Load())
	}
}
