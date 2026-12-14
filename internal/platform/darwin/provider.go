//go:build darwin

package darwin

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"

	"open-tj.local/opentj/internal/platform"
	"open-tj.local/opentj/internal/protocol"
	"open-tj.local/opentj/internal/tunnel"
)

// Provider implements platform.TunnelProvider on macOS using osascript
// administrator elevation, Unix socket IPC, pure-Go utun, and networksetup.
type Provider struct {
	HelperPath string
}

// NewProvider returns a macOS TunnelProvider. Empty HelperPath uses the running binary.
func NewProvider(helperPath string) *Provider {
	return &Provider{HelperPath: helperPath}
}

func (p *Provider) Supported() bool { return true }

func (p *Provider) Authorize(context.Context, platform.TunnelProgress) error { return nil }

func (p *Provider) PrepareNetwork(ctx context.Context, gatewayHost string) (*platform.NetworkContext, error) {
	dialer := &net.Dialer{Timeout: 15 * time.Second}
	return &platform.NetworkContext{
		DialContext: dialer.DialContext,
	}, nil
}

func (p *Provider) OpenTunnel(ctx context.Context, params platform.TunnelParams, progress platform.TunnelProgress) (platform.TunnelSession, error) {
	info, err := Inspect(SystemRun, params.GatewayIP)
	if err != nil {
		return nil, &platform.StartupError{Message: err.Error(), Cause: err}
	}
	if progress != nil {
		progress.Log("info", "network",
			fmt.Sprintf("网络预检完成 · 服务 %s · 出口 %s · VPN DNS %d 个", info.Service, info.Interface, len(params.DNS)))
	}

	cfg := NetworkConfig{
		IP:        params.Address,
		DNS:       params.DNS,
		Gateway:   params.GatewayIP,
		Router:    info.Router,
		Interface: info.Interface,
		Before:    info.Before,
	}

	conn, token, receiptPath, wait, cleanup, err := launchHelper(ctx, progress, p.HelperPath)
	if err != nil {
		return nil, err
	}

	var (
		finishOnce sync.Once
		receiptMu  sync.Mutex
		receipt    Receipt
	)
	finish := func() Receipt {
		finishOnce.Do(func() {
			_ = conn.Close()
			if wait != nil {
				_ = wait()
			}
			r := readReceipt(receiptPath)
			receiptMu.Lock()
			receipt = r
			receiptMu.Unlock()
			cleanup()
		})
		receiptMu.Lock()
		defer receiptMu.Unlock()
		return receipt
	}

	modified := false
	failClean := func(cause error) (platform.TunnelSession, error) {
		r := finish()
		if modified {
			report := buildRestoreReport(true, r, info, params.GatewayIP)
			if !report.NetworkRestored() {
				return nil, &StartupWithRestoreError{Err: cause, Report: report}
			}
		}
		return nil, cause
	}

	disconnect := context.AfterFunc(ctx, func() { _ = conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(90 * time.Second))
	reader := bufio.NewReader(conn)
	line, err := ReadLine(reader, 256)
	if err != nil || !VerifyToken(strings.TrimSpace(string(line)), token) {
		disconnect()
		return failClean(&platform.StartupError{Message: "helper authentication failed"})
	}
	if progress != nil {
		progress.Log("info", "helper", "管理员 helper 已通过握手，开始配置 utun、DNS 和路由")
	}
	modified = true

	if err := json.NewEncoder(conn).Encode(cfg); err != nil {
		disconnect()
		return failClean(&platform.StartupError{Message: err.Error(), Cause: err})
	}
	line, err = ReadLine(reader, 65536)
	if err != nil {
		disconnect()
		return failClean(&platform.StartupError{Message: err.Error(), Cause: err})
	}
	var ready Receipt
	if err := json.Unmarshal(line, &ready); err != nil || !ready.Ready {
		disconnect()
		return failClean(&platform.StartupError{Message: fmt.Sprintf("网络配置失败：%s", ready.Error)})
	}
	_ = conn.SetDeadline(time.Time{})

	dev := newHelperDevice(&BufferedConn{Conn: conn, Reader: reader}, ready.Interface)
	return &Session{
		dev:        dev,
		iface:      ready.Interface,
		info:       info,
		gatewayIP:  params.GatewayIP,
		disconnect: disconnect,
		finish:     finish,
	}, nil
}

func (p *Provider) WatchNetwork(context.Context) <-chan platform.NetworkChange { return nil }

func (p *Provider) UpdateStatus(string, string, bool) {}

func (p *Provider) CleanupIdle() {}

// StartupWithRestoreError preserves a restore report when helper setup fails
// after modifying host network settings.
type StartupWithRestoreError struct {
	Err    error
	Report platform.RestoreReport
}

func (e *StartupWithRestoreError) Error() string { return e.Err.Error() }
func (e *StartupWithRestoreError) Unwrap() error { return e.Err }
func (e *StartupWithRestoreError) RestoreReportValue() platform.RestoreReport {
	return e.Report
}

// Session represents an active macOS helper-managed utun session.
type Session struct {
	dev        *helperDevice
	iface      string
	info       Info
	gatewayIP  string
	disconnect func() bool
	finish     func() Receipt
	closeOnce  sync.Once
	report     platform.RestoreReport
}

func (s *Session) Device() tunnel.Device { return s.dev }
func (s *Session) Interface() string     { return s.iface }

func (s *Session) Close() platform.RestoreReport {
	s.closeOnce.Do(func() {
		if s.disconnect != nil {
			s.disconnect()
		}
		_ = s.dev.Close()
		receipt := s.finish()
		s.report = buildRestoreReport(true, receipt, s.info, s.gatewayIP)
	})
	return s.report
}

func buildRestoreReport(modified bool, receipt Receipt, info Info, gateway string) platform.RestoreReport {
	after, err := TakeSnapshot(SystemRun, info.Service)
	parentRestored := err == nil && reflect.DeepEqual(after, info.Before)
	router, iface, rerr := OuterRoute(SystemRun, gateway)
	outerRestored := rerr == nil && router == info.Router && iface == info.Interface
	return platform.RestoreReport{
		HostNetworkModified:    modified,
		CleanupConfirmed:       receipt.Clean,
		NetworkRestoreFailures: receipt.Failures,
		HelperError:            receipt.Error,
		ParentStateRestored:    parentRestored,
		OuterRouteRestored:     outerRestored,
	}
}

// helperDevice implements tunnel.Device over the helper Unix socket and keeps
// the helper's 15-second read lease alive via zero-length frames every 3s.
type helperDevice struct {
	conn      *BufferedConn
	iface     string
	writeMu   sync.Mutex
	stopLease chan struct{}
	leaseDone chan struct{}
	closeOnce sync.Once
}

func newHelperDevice(conn *BufferedConn, iface string) *helperDevice {
	d := &helperDevice{
		conn:      conn,
		iface:     iface,
		stopLease: make(chan struct{}),
		leaseDone: make(chan struct{}),
	}
	go d.leaseLoop()
	return d
}

func (d *helperDevice) leaseLoop() {
	defer close(d.leaseDone)
	t := time.NewTicker(3 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			d.writeMu.Lock()
			_ = d.conn.SetWriteDeadline(time.Now().Add(15 * time.Second))
			err := protocol.WriteFrame(d.conn, nil)
			d.writeMu.Unlock()
			if err != nil {
				return
			}
		case <-d.stopLease:
			return
		}
	}
}

func (d *helperDevice) ReadPacket() ([]byte, error) {
	for {
		pkt, err := protocol.ReadFrame(d.conn)
		if err != nil {
			return nil, err
		}
		if len(pkt) > 0 {
			return pkt, nil
		}
	}
}

func (d *helperDevice) WritePacket(pkt []byte) error {
	d.writeMu.Lock()
	defer d.writeMu.Unlock()
	_ = d.conn.SetWriteDeadline(time.Now().Add(30 * time.Second))
	return protocol.WriteFrame(d.conn, pkt)
}

func (d *helperDevice) Close() error {
	var err error
	d.closeOnce.Do(func() {
		close(d.stopLease)
		err = d.conn.Close()
		<-d.leaseDone
	})
	return err
}

func (d *helperDevice) Name() string { return d.iface }

func readReceipt(path string) Receipt {
	var receipt Receipt
	if path == "" {
		return receipt
	}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &receipt)
	}
	return receipt
}

func launchHelper(ctx context.Context, progress platform.TunnelProgress, helperPath string) (conn net.Conn, token, receiptPath string, wait func() error, cleanup func(), err error) {
	dir, err := os.MkdirTemp("", "opentj-")
	if err != nil {
		return nil, "", "", nil, nil, err
	}
	socketPath := filepath.Join(dir, "control.sock")
	receiptPath = filepath.Join(dir, "receipt.json")
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, "", "", nil, nil, err
	}

	var tokenBytes [32]byte
	if _, err := rand.Read(tokenBytes[:]); err != nil {
		_ = listener.Close()
		_ = os.RemoveAll(dir)
		return nil, "", "", nil, nil, err
	}
	token = hex.EncodeToString(tokenBytes[:])

	executable := helperPath
	if executable == "" {
		executable, _ = os.Executable()
	}
	command := shellQuote(executable) + " --helper " + shellQuote(socketPath) + " " +
		shellQuote(token) + " " + shellQuote(receiptPath)
	script := "do shell script " + appleScriptString(command) + " with administrator privileges"

	cmd := exec.Command("/usr/bin/osascript", "-e", script)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if progress != nil {
		progress.Progress("请在系统弹窗中授权创建 VPN 隧道", "helper")
	}
	if err := cmd.Start(); err != nil {
		_ = listener.Close()
		_ = os.RemoveAll(dir)
		return nil, "", "", nil, nil, err
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var closeOnce sync.Once
	cleanup = func() {
		closeOnce.Do(func() {
			_ = listener.Close()
			_ = os.RemoveAll(dir)
		})
	}
	stopProcess := func() {
		_ = cmd.Process.Kill()
		<-done
	}
	wait = func() error {
		select {
		case err := <-done:
			return err
		case <-time.After(45 * time.Second):
			_ = cmd.Process.Kill()
			return <-done
		}
	}

	accepted := make(chan net.Conn, 1)
	go func() {
		conn, err := listener.Accept()
		if err == nil {
			select {
			case accepted <- conn:
			case <-ctx.Done():
				_ = conn.Close()
			}
		}
	}()

	select {
	case conn = <-accepted:
	case <-done:
		cleanup()
		return nil, "", "", nil, nil, helperStartError(stderr.String())
	case <-ctx.Done():
		stopProcess()
		cleanup()
		return nil, "", "", nil, nil, ctx.Err()
	case <-time.After(90 * time.Second):
		stopProcess()
		cleanup()
		return nil, "", "", nil, nil, &platform.StartupError{Message: "管理员授权超时"}
	}
	return conn, token, receiptPath, wait, cleanup, nil
}

func helperStartError(stderr string) error {
	text := strings.TrimSpace(stderr)
	switch {
	case strings.Contains(text, "-128") || strings.Contains(text, "User canceled"):
		return &platform.UserCanceledError{Message: "已取消管理员授权，未做任何更改"}
	case strings.Contains(text, "not allowed") || strings.Contains(text, "not authorized"):
		return &platform.StartupError{Message: "系统拒绝了授权请求。请到「系统设置 → 隐私与安全性」允许 Open TJ 控制这台电脑后重试"}
	case text == "":
		return &platform.StartupError{Message: "管理员授权程序没有启动，请重试"}
	default:
		return &platform.StartupError{Message: fmt.Sprintf("管理员授权失败：%s", firstSentence(text))}
	}
}

func firstSentence(s string) string {
	if _, after, ok := strings.Cut(s, "execution error: "); ok {
		s = after
	}
	s = strings.TrimSpace(s)
	if line, _, ok := strings.Cut(s, "\n"); ok {
		s = line
	}
	if len(s) > 120 {
		s = s[:120] + "…"
	}
	return s
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'" }

func appleScriptString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}
