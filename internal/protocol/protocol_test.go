package protocol

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSharedProtocolVectors(t *testing.T) {
	data, err := os.ReadFile("../../testdata/vpn-protocol.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors struct {
		Packets []struct {
			Command   uint16 `json:"command"`
			Parameter uint32 `json:"parameter"`
			Hex       string `json:"hex"`
		} `json:"control_packets"`
		Addresses []struct {
			Value   json.RawMessage `json:"value"`
			Address string          `json:"address"`
		} `json:"ipv4_values"`
		Common  map[string]json.RawMessage `json:"common"`
		Network map[string]json.RawMessage `json:"network"`
	}
	if err := json.Unmarshal(data, &vectors); err != nil {
		t.Fatal(err)
	}
	for _, vector := range vectors.Packets {
		if got := hex.EncodeToString(ATP(vector.Command, vector.Parameter)); got != vector.Hex {
			t.Fatalf("command %d: %s != %s", vector.Command, got, vector.Hex)
		}
	}
	for _, vector := range vectors.Addresses {
		got, err := IPv4(vector.Value)
		if err != nil || got != vector.Address {
			t.Fatalf("address: %s %v", got, err)
		}
	}
	cfg, err := ParseTunnelConfig(vectors.Common, vectors.Network)
	if err != nil {
		t.Fatalf("ParseTunnelConfig: %v", err)
	}
	if cfg.Address != "10.0.0.2" || cfg.KeepaliveInterval != 30*time.Second || len(cfg.DNS) != 2 {
		t.Fatalf("unexpected parsed config: %+v", cfg)
	}
}

func TestMockGatewayLoginConfigAndLogout(t *testing.T) {
	var mu sync.Mutex
	logout := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/prx/000/http/localhost/login":
			_ = r.ParseForm()
			if r.Form.Get("uname") != "user" || r.Form.Get("pwd") != "p &+密码" || r.Form.Get("method") != "LDAP3" {
				t.Error("form encoding mismatch")
			}
			http.SetCookie(w, &http.Cookie{Name: "ANsession", Value: "secret"})
			w.Header().Set("Location", "/prx/000/http/localhost/welcome")
			w.WriteHeader(http.StatusFound)
		case "/prx/000/http/localhost/logout":
			mu.Lock()
			logout++
			mu.Unlock()
			w.WriteHeader(http.StatusFound)
		case "/prx/000/http/localhost/vpntunnel":
			if !strings.Contains(r.Header.Get("Cookie"), "ANsession=secret") {
				t.Error("missing cookie")
			}
			c, rw, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			defer c.Close()
			_, _ = rw.WriteString("HTTP/1.1 201 Created\r\n\r\n")
			_ = rw.Flush()
			for i, kind := range []byte{0x51, 0x55} {
				request := make([]byte, 16)
				if _, err = io.ReadFull(rw, request); err != nil {
					return
				}
				n := binary.LittleEndian.Uint32(request[12:])
				_, _ = io.CopyN(io.Discard, rw, int64(n))
				data := []byte(`{"keepalive_interval":30}`)
				if i == 1 {
					data = []byte(`{"client_ipv4":16777226,"dns_servers":[{"ipv4":[16777226]}]}`)
				}
				response := ConfigRequest(kind, data)
				if err := WriteAll(c, response); err != nil {
					return
				}
			}
			_, _ = io.Copy(io.Discard, rw)
		}
	}))
	defer server.Close()
	pool := x509.NewCertPool()
	pool.AddCert(server.Certificate())
	g := Gateway{
		Host:    "example.com",
		Address: server.Listener.Addr().String(),
		TLS:     &tls.Config{RootCAs: pool, ServerName: "example.com"},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s, err := g.Login(ctx, Credentials{Username: "user", Password: "p &+密码", Method: "LDAP3"})
	if err != nil {
		t.Fatal(err)
	}
	if s.Config.Address != "10.0.0.1" {
		t.Fatalf("address = %q", s.Config.Address)
	}
	_ = s.Conn.Close()
	if err = g.Logout(s.Cookie); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if logout != 1 {
		t.Fatalf("logout = %d, want 1", logout)
	}
}

func TestRejectedCredentialsSubmittedOnceAndLoggedOut(t *testing.T) {
	var login, logout atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/prx/000/http/localhost/login":
			login.Add(1)
			http.SetCookie(w, &http.Cookie{Name: "ANsession", Value: "private"})
			w.WriteHeader(http.StatusOK)
		case "/prx/000/http/localhost/logout":
			logout.Add(1)
			w.WriteHeader(http.StatusFound)
		default:
			t.Error("unexpected request")
		}
	}))
	defer srv.Close()
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	g := Gateway{
		Host:    "example.com",
		Address: srv.Listener.Addr().String(),
		TLS:     &tls.Config{RootCAs: pool, ServerName: "example.com"},
	}
	_, err := g.Login(context.Background(), Credentials{Username: "user", Password: "password"})
	if err == nil {
		t.Fatal("rejected credentials accepted")
	}
	var authErr *AuthError
	if !errors.As(err, &authErr) {
		t.Fatalf("expected AuthError, got %T: %v", err, err)
	}
	if IsRetryable(err) {
		t.Fatal("AuthError must not be retryable")
	}
	if login.Load() != 1 || logout.Load() != 1 {
		t.Fatalf("login=%d logout=%d", login.Load(), logout.Load())
	}
}

func TestGateway503IsRetryableNetworkError(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	g := Gateway{
		Host:    "example.com",
		Address: srv.Listener.Addr().String(),
		TLS:     &tls.Config{RootCAs: pool, ServerName: "example.com"},
	}
	_, err := g.Login(context.Background(), Credentials{Username: "user", Password: "password"})
	if err == nil || !IsRetryable(err) {
		t.Fatalf("503 should be retryable NetworkError, got %T: %v", err, err)
	}
}

func TestCertificateVerificationCannotBeBypassed(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("untrusted request reached handler")
	}))
	defer srv.Close()
	g := Gateway{Host: "example.com", Address: srv.Listener.Addr().String()}
	if c, err := g.dial(context.Background()); err == nil {
		_ = c.Close()
		t.Fatal("untrusted certificate accepted")
	} else if !IsTLSError(err) || IsRetryable(err) {
		t.Fatalf("expected non-retryable TLSError, got %T: %v", err, err)
	}
}

func TestGatewayMessagesAndErrorClassification(t *testing.T) {
	if got := GatewayMessage(1); !strings.Contains(got, "其他设备登录") {
		t.Fatalf("reason 1 = %q", got)
	}
	if got := GatewayMessage(8); !strings.Contains(got, "拒绝") {
		t.Fatalf("reason 8 = %q", got)
	}
	if IsRetryable(&GatewayClosedError{Reason: 1}) {
		t.Fatal("GatewayClosedError must not be retryable")
	}
	if IsRetryable(&ProtocolError{Message: "bad"}) {
		t.Fatal("ProtocolError must not be retryable")
	}
	if got := (Credentials{Username: "u", Password: "secret"}).String(); strings.Contains(got, "secret") {
		t.Fatalf("Credentials.String leaked secret: %q", got)
	}
}

func TestSetupKeepaliveSendsHeartbeatsAndStops(t *testing.T) {
	writer, reader := net.Pipe()
	defer writer.Close()
	defer reader.Close()
	stop := StartSetupKeepalive(context.Background(), writer, 2*time.Second)
	defer stop()

	_ = reader.SetReadDeadline(time.Now().Add(2 * time.Second))
	packet := make([]byte, 20)
	if _, err := io.ReadFull(reader, packet); err != nil {
		t.Fatalf("no heartbeat: %v", err)
	}
	if packet[9] != 255 || binary.BigEndian.Uint16(packet[12:]) != 1 {
		t.Fatalf("not a heartbeat: %v", packet)
	}
	stop()
	stop()
}
