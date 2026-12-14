// Package vpn runs the unified cross-platform VPN session supervisor:
// platform authorization, gateway authentication, tunnel lifecycle,
// automatic diagnostics, network switching, sleep/wake, and reconnect backoff.
package vpn

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"open-tj.local/opentj/internal/diagnostics"
	"open-tj.local/opentj/internal/platform"
	"open-tj.local/opentj/internal/protocol"
	"open-tj.local/opentj/internal/tunnel"
)

// DefaultGateway is the Tongji campus VPN gateway host.
const DefaultGateway = "vpn.tongji.cn"

// Config configures the VPN supervisor.
type Config struct {
	Gateway        string
	GatewayAddress string
	TLS            *tls.Config
	Provider       platform.TunnelProvider
	// ProbeFn overrides diagnostics.ProbeSites in tests.
	ProbeFn func(ctx context.Context, dns string) []diagnostics.ProbeResult
	// SleepFn overrides time.After in tests for fast deterministic backoff verification.
	SleepFn func(ctx context.Context, d time.Duration) error
}

// Reporter receives live state transitions, diagnostics, logs, and traffic samples.
type Reporter interface {
	StateChanged(state State, status, detail string)
	Progress(message, component string, probes []diagnostics.ProbeResult)
	Connected(iface string, dns []string)
	Reconnecting(seconds int)
	Sleeping()
	Result(result Result)
	Log(level, component, message string)
	Traffic(sample tunnel.TrafficSample)
}

// Supervisor owns the connection loop, network switching, and sleep/wake handling.
type Supervisor struct {
	cfg      Config
	reporter Reporter
	wake     chan struct{}

	mu            sync.Mutex
	sleeping      bool
	sessionCancel context.CancelFunc
}

// New creates a supervisor reporting to r.
func New(cfg Config, r Reporter) *Supervisor {
	if cfg.Gateway == "" {
		cfg.Gateway = DefaultGateway
	}
	if cfg.ProbeFn == nil {
		cfg.ProbeFn = diagnostics.ProbeSites
	}
	if cfg.SleepFn == nil {
		cfg.SleepFn = defaultSleep
	}
	return &Supervisor{
		cfg:      cfg,
		reporter: r,
		wake:     make(chan struct{}, 1),
	}
}

func defaultSleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Sleep pauses the supervisor during system sleep on macOS.
func (s *Supervisor) Sleep() {
	s.mu.Lock()
	s.sleeping = true
	cancel := s.sessionCancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Wake resumes the supervisor after Sleep.
func (s *Supervisor) Wake() {
	s.mu.Lock()
	s.sleeping = false
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Supervisor) isSleeping() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sleeping
}

func (s *Supervisor) setSessionCancel(cancel context.CancelFunc) {
	s.mu.Lock()
	s.sessionCancel = cancel
	sleeping := s.sleeping
	s.mu.Unlock()
	if cancel != nil && sleeping {
		cancel()
	}
}

type progressAdapter struct {
	r Reporter
}

func (p progressAdapter) Progress(message, component string) {
	if p.r != nil {
		p.r.Progress(message, component, nil)
	}
}

func (p progressAdapter) Log(level, component, message string) {
	if p.r != nil {
		p.r.Log(level, component, message)
	}
}

// Run executes the VPN connection loop until ctx is cancelled or a non-retryable
// failure occurs. Platform idle resources are always cleaned up on return.
func (s *Supervisor) Run(ctx context.Context, cred protocol.Credentials) {
	if s.cfg.Provider == nil {
		s.reporter.StateChanged(StateFailed, "暂不可用", "未配置平台隧道提供程序")
		s.reporter.Result(Result{Error: "未配置平台隧道提供程序"})
		return
	}
	defer s.cfg.Provider.CleanupIdle()

	watch := s.cfg.Provider.WatchNetwork(ctx)
	attempt := 0
	everConnected := false
	networkAvailable := true

	for ctx.Err() == nil {
		if s.isSleeping() {
			s.reporter.Sleeping()
			s.reporter.StateChanged(StateSuspended, "已暂停", "系统休眠，唤醒后自动连接")
			select {
			case <-s.wake:
			case <-ctx.Done():
				s.reporter.StateChanged(StateIdle, "已断开", "连接已结束")
				return
			}
			continue
		}

		if !networkAvailable && watch != nil {
			s.reporter.StateChanged(StateReconnecting, "等待网络", "等待可用的 Wi-Fi 或移动网络")
			s.reporter.Log("info", "network", "等待可用的 Wi-Fi 或移动网络")
			select {
			case ev, ok := <-watch:
				if ok {
					networkAvailable = ev.Available
				}
			case <-ctx.Done():
				s.reporter.StateChanged(StateIdle, "已断开", "连接已结束")
				return
			}
			continue
		}

		// Step 1: Authorizing (platform permission + foreground service if needed).
		s.reporter.StateChanged(StateAuthorizing, "正在授权", "正在检查系统 VPN 授权")
		s.cfg.Provider.UpdateStatus("Open TJ", "正在检查系统 VPN 授权", false)
		authCtx, stopAuth := context.WithCancel(ctx)
		s.setSessionCancel(stopAuth)
		authErr := s.cfg.Provider.Authorize(authCtx, progressAdapter{r: s.reporter})
		stopAuth()
		s.setSessionCancel(nil)

		if authErr != nil {
			if ctx.Err() != nil {
				s.reporter.Result(Result{})
				s.reporter.StateChanged(StateIdle, "已断开", "连接已取消")
				return
			}
			if s.isSleeping() {
				continue
			}
			var cancelErr *platform.UserCanceledError
			if errors.As(authErr, &cancelErr) {
				s.reporter.Log("info", "app", authErr.Error())
				s.reporter.StateChanged(StateIdle, "未连接", authErr.Error())
				return
			}
			s.reporter.Log("error", "app", authErr.Error())
			s.reporter.Result(Result{Error: authErr.Error()})
			s.reporter.StateChanged(StateFailed, "连接失败", authErr.Error())
			return
		}

		// Step 2: Connecting & running tunnel attempt, monitoring network switch.
		attemptCtx, stopAttempt := context.WithCancel(ctx)
		s.setSessionCancel(stopAttempt)
		var (
			switchMu      sync.Mutex
			networkSwitch bool
		)
		stopWatch := make(chan struct{})
		watchDone := make(chan struct{})
		if watch != nil {
			go func() {
				defer close(watchDone)
				for {
					select {
					case ev, ok := <-watch:
						if !ok {
							return
						}
						switchMu.Lock()
						networkSwitch = true
						networkAvailable = ev.Available
						switchMu.Unlock()
						s.reporter.Log("info", "network", "底层网络发生变化，正在重建会话")
						stopAttempt()
						return
					case <-stopWatch:
						return
					}
				}
			}()
		} else {
			close(watchDone)
		}

		s.reporter.StateChanged(StateConnecting, "正在连接", "正在验证 VPN 账号…")
		s.cfg.Provider.UpdateStatus("Open TJ", "正在验证 VPN 账号", false)
		result, connected, attemptErr := s.attempt(attemptCtx, cred)

		close(stopWatch)
		<-watchDone
		stopAttempt()
		s.setSessionCancel(nil)

		switchMu.Lock()
		switched := networkSwitch
		switchMu.Unlock()

		if connected {
			everConnected = true
			attempt = 0
		}

		s.reporter.Result(result)
		if result.Site != nil && !result.Site.NetworkRestored() {
			s.reporter.StateChanged(StateRecoveryRequired, "网络恢复需要检查", "部分网络设置未能确认恢复，请查看连接详情")
			return
		}

		if ctx.Err() != nil {
			s.reporter.StateChanged(StateIdle, "已断开", "网络设置已恢复")
			return
		}

		if s.isSleeping() {
			continue
		}

		var cancelErr *platform.UserCanceledError
		if errors.As(attemptErr, &cancelErr) {
			s.reporter.StateChanged(StateIdle, "未连接", cancelErr.Error())
			return
		}

		var netChangedErr *platform.NetworkChangedError
		if errors.As(attemptErr, &netChangedErr) {
			switched = true
		}

		retry := retryPolicy(result, attemptErr, s.isSleeping(), ctx.Err() != nil, switched, everConnected)
		if !retry {
			status, detail := result.Summary()
			if result.Error != "" || (result.Site != nil && (result.Site.ConnectionError != "" || result.Site.GatewayReason != 0)) {
				s.reporter.StateChanged(StateFailed, status, detail)
			} else {
				s.reporter.StateChanged(StateIdle, status, detail)
			}
			return
		}

		if switched {
			// Immediately loop back after the old session and tunnel device have drained.
			s.reporter.StateChanged(StateReconnecting, "等待重连", "网络发生变化，正在重新连接")
			s.cfg.Provider.UpdateStatus("Open TJ", "网络发生变化，正在重新连接", false)
			continue
		}

		attempt++
		seconds := BackoffSeconds(attempt)
		s.reporter.Reconnecting(seconds)
		s.reporter.StateChanged(StateReconnecting, "等待重连", fmt.Sprintf("将在 %d 秒后重新连接", seconds))
		s.cfg.Provider.UpdateStatus("Open TJ", fmt.Sprintf("将在 %d 秒后重新连接", seconds), false)
		if err := s.cfg.SleepFn(ctx, time.Duration(seconds)*time.Second); err != nil {
			s.reporter.StateChanged(StateIdle, "已断开", "网络设置已恢复")
			return
		}
	}
	s.reporter.StateChanged(StateIdle, "已断开", "网络设置已恢复")
}

func (s *Supervisor) attempt(ctx context.Context, cred protocol.Credentials) (Result, bool, error) {
	netCtx, err := s.cfg.Provider.PrepareNetwork(ctx, s.cfg.Gateway)
	if err != nil {
		return Result{Error: formatFailureMessage(err)}, false, err
	}

	gateway := protocol.Gateway{
		Host:    s.cfg.Gateway,
		Address: s.cfg.GatewayAddress,
		TLS:     s.cfg.TLS,
	}
	if netCtx != nil && netCtx.DialContext != nil {
		gateway.DialContext = netCtx.DialContext
	}

	session, err := gateway.Login(ctx, cred)
	if err != nil {
		return Result{Error: formatFailureMessage(err)}, false, err
	}
	s.reporter.Log("info", "session", "认证成功，TLS 隧道配置已读取")
	s.reporter.Log("info", "session", fmt.Sprintf("会话已建立 · 心跳间隔 %d 秒", int(session.Config.KeepaliveInterval.Seconds())))

	site, tunnelErr := s.tunnel(ctx, session, netCtx)
	_ = session.Conn.Close()
	result := Result{Login: "welcome", Site: &site}
	if lerr := session.Gateway.Logout(session.Cookie); lerr != nil {
		result.LogoutError = lerr.Error()
	}
	return result, site.Connected, tunnelErr
}

// tunnel uses a named return value (site) and explicit cleanup before returning
// so host network restoration confirmations are never lost across defers.
func (s *Supervisor) tunnel(ctx context.Context, session *protocol.Session, netCtx *platform.NetworkContext) (site SiteResult, outErr error) {
	gatewayAddress := s.cfg.Gateway
	if session.Conn.RemoteAddr() != nil {
		if host, _, err := net.SplitHostPort(session.Conn.RemoteAddr().String()); err == nil && host != "" {
			gatewayAddress = host
		}
	}

	stopKeepalive := protocol.StartSetupKeepalive(ctx, session.Conn, session.Config.KeepaliveInterval)
	defer stopKeepalive()

	setupStarted := time.Now()
	tunSess, err := s.cfg.Provider.OpenTunnel(ctx, platform.TunnelParams{
		Address:        session.Config.Address,
		DNS:            session.Config.DNS,
		MTU:            protocol.MTU,
		GatewayIP:      gatewayAddress,
		Detail:         "已连接同济校园网",
		NetworkContext: netCtx,
	}, progressAdapter{r: s.reporter})
	if err != nil {
		if errReport, ok := extractRestoreReport(err); ok {
			site.ApplyRestore(errReport)
		}
		site.ConnectionError = formatFailureMessage(err)
		site.StartupFailed = true
		return site, err
	}
	s.reporter.Log("info", "network", fmt.Sprintf("隧道配置完成，用时 %.1f 秒", time.Since(setupStarted).Seconds()))

	// Always close the tunnel session and capture restore confirmation before returning.
	closed := false
	finishTunnel := func() {
		if closed {
			return
		}
		closed = true
		report := tunSess.Close()
		site.ApplyRestore(report)
		if report.HostNetworkModified {
			level, msg := "info", "网络恢复核对完成"
			if !report.NetworkRestored() {
				level, msg = "warning", "网络恢复尚未全部确认，请检查连接结果"
			}
			s.reporter.Log(level, "cleanup", msg)
		} else {
			s.reporter.Log("info", "cleanup", "隧道已关闭，系统网络已交还操作系统")
		}
	}
	defer finishTunnel()

	stopKeepalive()

	iface := tunSess.Interface()
	s.reporter.Connected(iface, session.Config.DNS)
	s.reporter.StateChanged(StateConnected, "已连接", "IPv4 流量通过 VPN · "+iface)
	s.cfg.Provider.UpdateStatus("Open TJ", "IPv4 流量已通过校园 VPN", true)

	stats := &tunnel.BridgeStats{}
	telemetryCtx, stopTelemetry := context.WithCancel(ctx)
	telemetryDone := make(chan struct{})
	go func() {
		defer close(telemetryDone)
		meter := tunnel.NewTrafficMeter(time.Now())
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case now := <-ticker.C:
				s.reporter.Traffic(meter.Sample(now, stats))
			case <-telemetryCtx.Done():
				return
			}
		}
	}()

	probeCtx, stopProbes := context.WithTimeout(ctx, 25*time.Second)
	probeDone := make(chan []diagnostics.ProbeResult, 1)
	go func() {
		var results []diagnostics.ProbeResult
		if len(session.Config.DNS) > 0 {
			results = s.cfg.ProbeFn(probeCtx, session.Config.DNS[0])
		} else {
			results = s.cfg.ProbeFn(probeCtx, "")
		}
		if probeCtx.Err() == nil {
			s.reporter.Progress(diagnostics.ProbeSummary(results), "diagnostics", results)
		}
		probeDone <- results
	}()

	started := time.Now()
	bridgeErr := tunnel.Bridge(ctx, session.Conn, session.Reader, tunSess.Device(), session.Config.KeepaliveInterval, stats)

	stopTelemetry()
	<-telemetryDone
	s.reporter.Traffic(tunnel.TrafficSample{
		UploadBytes:   stats.UploadBytes.Load(),
		DownloadBytes: stats.DownloadBytes.Load(),
	})

	stopProbes()
	site.ConnectivityProbes = <-probeDone
	site.Diagnostics = Diagnostics{
		DownloadBytes:      stats.DownloadBytes.Load(),
		UploadBytes:        stats.UploadBytes.Load(),
		ConnectedSeconds:   time.Since(started).Seconds(),
		PacketsSent:        stats.Sent.Load(),
		PacketsReceived:    stats.Received.Load(),
		HeartbeatsReceived: stats.Heartbeats.Load(),
	}
	site.Connected = true

	if bridgeErr != nil && !errors.Is(bridgeErr, context.Canceled) {
		site.ConnectionError = bridgeErr.Error()
		var closedErr *protocol.GatewayClosedError
		if errors.As(bridgeErr, &closedErr) {
			site.GatewayReason = int(closedErr.Reason)
		}
	}

	finishTunnel()
	return site, bridgeErr
}

func extractRestoreReport(err error) (platform.RestoreReport, bool) {
	type reporter interface {
		RestoreReportValue() platform.RestoreReport
	}
	var r reporter
	if errors.As(err, &r) {
		return r.RestoreReportValue(), true
	}
	return platform.RestoreReport{}, false
}
