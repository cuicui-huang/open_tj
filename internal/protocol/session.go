package protocol

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"time"
)

// DefaultMethod is the LDAP authentication mode used by default.
const DefaultMethod = "LDAP3"

// Methods lists the authentication modes accepted by the campus gateway.
var Methods = []string{"LDAP3", "LDAP2", "LDAP", "default_method_localdb"}

// Credentials carries campus VPN login credentials. String redacts secrets.
type Credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Method   string `json:"method"`
}

// String redacts credentials so passwords never appear in logs or dumps.
func (Credentials) String() string { return "Credentials(redacted)" }

// Gateway authenticates with and opens tunnels to a campus VPN gateway.
type Gateway struct {
	Host        string
	Address     string
	TLS         *tls.Config
	DialContext func(ctx context.Context, network, addr string) (net.Conn, error)
}

// Session represents an authenticated, configured gateway tunnel connection.
type Session struct {
	Conn    net.Conn
	Reader  *bufio.Reader
	Common  map[string]json.RawMessage
	Network map[string]json.RawMessage
	Config  TunnelConfig
	Cookie  string
	Gateway Gateway
}

func (g Gateway) dial(ctx context.Context) (net.Conn, error) {
	address := g.Address
	if address == "" {
		address = net.JoinHostPort(g.Host, "443")
	}
	dialFn := g.DialContext
	if dialFn == nil {
		dialer := &net.Dialer{Timeout: 15 * time.Second}
		dialFn = dialer.DialContext
	}
	c, err := dialFn(ctx, "tcp", address)
	if err != nil {
		if IsTLSError(err) {
			return nil, &TLSError{Cause: err}
		}
		return nil, &NetworkError{Message: "连接 VPN 网关失败", Cause: err}
	}
	cfg := g.TLS
	if cfg == nil {
		cfg = &tls.Config{
			ServerName: g.Host,
			MinVersion: tls.VersionTLS12,
			CipherSuites: []uint16{
				tls.TLS_RSA_WITH_AES_128_CBC_SHA,
				tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
				tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
			},
		}
	}
	t := tls.Client(c, cfg)
	if err = t.HandshakeContext(ctx); err != nil {
		_ = c.Close()
		if IsTLSError(err) {
			return nil, &TLSError{Cause: err}
		}
		return nil, &NetworkError{Message: "TLS 握手失败", Cause: err}
	}
	return t, nil
}

func (g Gateway) request(ctx context.Context, path, cookie string, body url.Values) (*http.Response, []byte, error) {
	c, err := g.dial(ctx)
	if err != nil {
		return nil, nil, err
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	_ = c.SetDeadline(time.Now().Add(20 * time.Second))
	method := "GET"
	var reader io.Reader
	if body != nil {
		method = "POST"
		reader = strings.NewReader(body.Encode())
	}
	req, _ := http.NewRequest(method, "https://"+g.Host+path, reader)
	req.Header.Set("Cookie", "ANStandalone=true;"+cookie)
	req.Header.Set("appid", "SSPVPN")
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if err = req.Write(c); err != nil {
		return nil, nil, &NetworkError{Message: "发送网关请求失败", Cause: err}
	}
	res, err := http.ReadResponse(bufio.NewReader(c), req)
	if err != nil {
		return nil, nil, &NetworkError{Message: "读取网关响应失败", Cause: err}
	}
	defer res.Body.Close()
	p, err := io.ReadAll(io.LimitReader(res.Body, 1024*1024))
	if err != nil {
		return nil, nil, &NetworkError{Message: "读取网关响应体失败", Cause: err}
	}
	return res, p, nil
}

func deviceLabels() (deviceName, cpuid, hostname string) {
	if runtime.GOOS == "android" {
		return "OpenTJ Android", "opentj-android", "OpenTJ"
	}
	return "MotionVPN", "motionvpn-go", "MotionVPN"
}

// Login authenticates with the campus VPN gateway and opens the tunnel control stream.
func (g Gateway) Login(ctx context.Context, cred Credentials) (s *Session, err error) {
	if cred.Method == "" {
		cred.Method = DefaultMethod
	}
	devName, cpuID, hostLabel := deviceLabels()
	res, _, err := g.request(ctx, "/prx/000/http/localhost/login", "", url.Values{
		"method":      {cred.Method},
		"uname":       {cred.Username},
		"pwd":         {cred.Password},
		"pwd1":        {""},
		"pwd2":        {""},
		"deviceid":    {""},
		"device_name": {devName},
		"hardwareid":  {""},
	})
	if err != nil {
		return nil, err
	}
	var cookies []string
	for _, c := range res.Cookies() {
		if strings.ContainsAny(c.Name+c.Value, "\r\n") {
			continue
		}
		cookies = append(cookies, c.Name+"="+c.Value)
	}
	cookie := strings.Join(cookies, "; ")
	ok := false
	defer func() {
		if !ok && cookie != "" {
			_ = g.Logout(cookie)
		}
	}()

	if res.StatusCode == http.StatusTooManyRequests || (res.StatusCode >= 500 && res.StatusCode <= 599) {
		return nil, &NetworkError{Message: fmt.Sprintf("网关暂时不可用（HTTP %d）", res.StatusCode)}
	}
	loc := res.Header.Get("Location")
	welcome := false
	if loc != "" {
		if parsed, perr := url.Parse(loc); perr == nil {
			welcome = strings.HasSuffix(parsed.Path, "/welcome")
		} else {
			welcome = strings.Contains(loc, "/welcome")
		}
	}
	if res.StatusCode < 300 || res.StatusCode >= 400 || !welcome {
		return nil, &AuthError{Method: cred.Method, StatusCode: res.StatusCode}
	}

	c, err := g.dial(ctx)
	if err != nil {
		return nil, err
	}
	defer func() {
		if !ok {
			_ = c.Close()
		}
	}()
	cancel := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer cancel()
	_ = c.SetDeadline(time.Now().Add(20 * time.Second))

	var id [16]byte
	_, _ = rand.Read(id[:])
	req, _ := http.NewRequest("GET", "https://"+g.Host+"/prx/000/http/localhost/vpntunnel", nil)
	for k, v := range map[string]string{
		"Cookie":             "ANStandalone=true;" + cookie,
		"x-devtype":          "3",
		"appid":              "SSPVPN",
		"clientid":           hex.EncodeToString(id[:]),
		"cpuid":              cpuID,
		"hostname":           hostLabel,
		"PAYLOAD-IP-VERSION": "6",
	} {
		req.Header.Set(k, v)
	}
	if err = req.Write(c); err != nil {
		return nil, &NetworkError{Message: "发起隧道连接失败", Cause: err}
	}
	r := bufio.NewReaderSize(c, 65536)
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, &NetworkError{Message: "读取隧道响应头失败", Cause: err}
	}
	if !strings.Contains(line, " 201 ") {
		return nil, &ProtocolError{Message: fmt.Sprintf("不支持的隧道响应：%s", strings.TrimSpace(line))}
	}
	total := len(line)
	for {
		line, err = r.ReadString('\n')
		total += len(line)
		if err != nil {
			return nil, &NetworkError{Message: "读取隧道响应头失败", Cause: err}
		}
		if total > 65536 {
			return nil, &ProtocolError{Message: "oversized tunnel header"}
		}
		if line == "\r\n" {
			break
		}
	}
	if err = WriteAll(c, ConfigRequest(0x50, nil)); err != nil {
		return nil, &NetworkError{Message: "请求公共隧道配置失败", Cause: err}
	}
	common, err := readConfig(r, 0x51)
	if err != nil {
		return nil, err
	}
	if err = WriteAll(c, ConfigRequest(0x54, make([]byte, 32))); err != nil {
		return nil, &NetworkError{Message: "请求网络配置失败", Cause: err}
	}
	network, err := readConfig(r, 0x55)
	if err != nil {
		return nil, err
	}
	cfg, err := ParseTunnelConfig(common, network)
	if err != nil {
		return nil, err
	}
	_ = c.SetDeadline(time.Time{})
	ok = true
	return &Session{
		Conn:    c,
		Reader:  r,
		Common:  common,
		Network: network,
		Config:  cfg,
		Cookie:  cookie,
		Gateway: g,
	}, nil
}

// Logout terminates the HTTP session cookie on the gateway.
func (g Gateway) Logout(cookie string) error {
	if cookie == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, _, err := g.request(ctx, "/prx/000/http/localhost/logout", cookie, nil)
	return err
}

// StartSetupKeepalive keeps the tunnel session alive while the OS authorizes and
// configures the tunnel interface. The returned function is idempotent and waits
// for the keepalive goroutine to exit.
func StartSetupKeepalive(ctx context.Context, conn net.Conn, interval time.Duration) func() {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	period := interval / 2
	if period < 2*time.Second {
		period = 2 * time.Second
	}
	if period > 15*time.Second {
		period = 15 * time.Second
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	var once sync.Once
	send := func() bool {
		_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		_, err := conn.Write(ATP(1, 0))
		_ = conn.SetWriteDeadline(time.Time{})
		return err == nil
	}
	go func() {
		defer close(done)
		timer := time.NewTimer(min(period, time.Second))
		defer timer.Stop()
		for {
			select {
			case <-timer.C:
				if !send() {
					return
				}
				timer.Reset(period)
			case <-stop:
				return
			case <-ctx.Done():
				return
			}
		}
	}()
	return func() {
		once.Do(func() {
			close(stop)
			<-done
		})
	}
}
