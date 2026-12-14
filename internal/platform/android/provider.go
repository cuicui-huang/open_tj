package android

import (
	"context"
	"errors"
	"net"
	"strconv"
	"sync"
	"syscall"
	"time"

	"open-tj.local/opentj/internal/platform"
	"open-tj.local/opentj/internal/protocol"
	"open-tj.local/opentj/internal/tunnel"
	androidplugin "open-tj.local/opentj/native/android"
)

// Hooks delivers Android system VPN events (notification stop, revoke) to the app.
type Hooks struct {
	OnDisconnectRequested func()
	OnRevoked             func()
}

// Provider implements platform.TunnelProvider using the Android MyGo Kotlin plugin.
type Provider struct {
	bridge androidplugin.Bridge
	hooks  Hooks

	mu        sync.Mutex
	watchers  []chan platform.NetworkChange
	unsub     func()
	subscribed bool
}

// NewProvider creates an Android TunnelProvider backed by bridge.
// If bridge is nil, androidplugin.Default() is used.
func NewProvider(bridge androidplugin.Bridge, hooks Hooks) *Provider {
	if bridge == nil {
		bridge = androidplugin.Default()
	}
	return &Provider{bridge: bridge, hooks: hooks}
}

func (p *Provider) Supported() bool {
	return p.bridge != nil && p.bridge.Available()
}

// StartWatchingEvents registers listeners for Android VPN events once.
func (p *Provider) StartWatchingEvents() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.subscribed || p.bridge == nil || !p.bridge.Available() {
		return
	}
	p.subscribed = true
	p.unsub = p.bridge.Subscribe(androidplugin.EventHandler{
		OnNetworkChanged: func(ev androidplugin.NetworkEvent) {
			p.broadcastNetworkChange(platform.NetworkChange{
				Available:  ev.Available,
				Generation: ev.Generation,
				Transport:  ev.Transport,
			})
		},
		OnDisconnectRequest: func() {
			if p.hooks.OnDisconnectRequested != nil {
				p.hooks.OnDisconnectRequested()
			}
		},
		OnRevoked: func() {
			if p.hooks.OnRevoked != nil {
				p.hooks.OnRevoked()
			}
		},
	})
}

// Close releases plugin event subscriptions.
func (p *Provider) Close() {
	p.mu.Lock()
	unsub := p.unsub
	p.unsub = nil
	p.subscribed = false
	p.mu.Unlock()
	if unsub != nil {
		unsub()
	}
}

func (p *Provider) broadcastNetworkChange(ev platform.NetworkChange) {
	p.mu.Lock()
	watchers := append([]chan platform.NetworkChange(nil), p.watchers...)
	p.mu.Unlock()
	for _, ch := range watchers {
		select {
		case ch <- ev:
		default:
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- ev:
			default:
			}
		}
	}
}

func (p *Provider) Authorize(ctx context.Context, progress platform.TunnelProgress) error {
	p.StartWatchingEvents()
	if progress != nil {
		progress.Progress("正在检查 Android VPN 授权", "android")
	}
	granted, err := p.bridge.PrepareVPN(ctx)
	if err != nil {
		return mapAndroidError(err)
	}
	if !granted {
		return &platform.UserCanceledError{Message: "未授予系统 VPN 权限，已取消连接"}
	}
	ev, err := p.bridge.StartService(ctx, "正在验证 VPN 账号")
	if err != nil {
		return mapAndroidError(err)
	}
	if progress != nil && ev.Transport != "" {
		progress.Log("info", "network", "当前底层网络："+ev.Transport)
	}
	return nil
}

func (p *Provider) PrepareNetwork(ctx context.Context, gatewayHost string) (*platform.NetworkContext, error) {
	res, err := p.bridge.ResolveHost(ctx, gatewayHost)
	if err != nil {
		return nil, mapAndroidError(err)
	}
	if len(res.Addresses) == 0 {
		return nil, &protocol.NetworkError{Message: "暂时无法解析 VPN 服务器"}
	}
	// Prefer IPv4 addresses first since the campus gateway tunnel negotiates IPv4.
	ordered := orderIPsPreferV4(res.Addresses)
	gen := res.Generation

	dialFn := func(dialCtx context.Context, network, addr string) (net.Conn, error) {
		_, port, err := net.SplitHostPort(addr)
		if err != nil {
			port = "443"
		}
		var lastErr error
		for _, ip := range ordered {
			dialer := &net.Dialer{
				Timeout: 15 * time.Second,
				Control: func(network, address string, c syscall.RawConn) error {
					var ctrlErr error
					if cerr := c.Control(func(fd uintptr) {
						ctrlErr = p.bridge.ProtectSocket(dialCtx, int(fd), gen)
					}); cerr != nil {
						return cerr
					}
					return mapAndroidError(ctrlErr)
				},
			}
			conn, derr := dialer.DialContext(dialCtx, "tcp", net.JoinHostPort(ip, port))
			if derr == nil {
				return conn, nil
			}
			lastErr = derr
			if dialCtx.Err() != nil {
				break
			}
		}
		if lastErr == nil {
			return nil, &protocol.NetworkError{Message: "无法连接 VPN 网关"}
		}
		return nil, lastErr
	}

	return &platform.NetworkContext{
		DialContext: dialFn,
		Generation:  gen,
		Transport:   res.Transport,
	}, nil
}

func (p *Provider) OpenTunnel(ctx context.Context, params platform.TunnelParams, progress platform.TunnelProgress) (platform.TunnelSession, error) {
	var gen int64
	if params.NetworkContext != nil {
		gen = params.NetworkContext.Generation
	}
	mtu := params.MTU
	if mtu <= 0 {
		mtu = protocol.MTU
	}
	res, err := p.bridge.EstablishTunnel(ctx, androidplugin.TunnelRequest{
		Address:            params.Address,
		DNS:                params.DNS,
		MTU:                mtu,
		Detail:             params.Detail,
		ExpectedGeneration: gen,
	})
	if err != nil {
		return nil, mapAndroidError(err)
	}
	dev, err := NewFDDevice(res.FD, res.Interface, mtu)
	if err != nil {
		return nil, &platform.StartupError{Message: "无法接管 Android TUN 设备", Cause: err}
	}
	if progress != nil {
		progress.Log("info", "network", "Android VPN 接口已建立 · "+dev.Name()+" · DNS "+strconv.Itoa(len(params.DNS))+" 个")
	}
	return &Session{dev: dev}, nil
}

func (p *Provider) WatchNetwork(ctx context.Context) <-chan platform.NetworkChange {
	ch := make(chan platform.NetworkChange, 4)
	p.mu.Lock()
	p.watchers = append(p.watchers, ch)
	p.mu.Unlock()
	go func() {
		<-ctx.Done()
		p.mu.Lock()
		for i, w := range p.watchers {
			if w == ch {
				p.watchers = append(p.watchers[:i], p.watchers[i+1:]...)
				break
			}
		}
		p.mu.Unlock()
		close(ch)
	}()
	return ch
}

func (p *Provider) UpdateStatus(title, detail string, connected bool) {
	if p.bridge == nil || !p.bridge.Available() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = p.bridge.UpdateNotification(ctx, title, detail, connected)
}

func (p *Provider) CleanupIdle() {
	if p.bridge == nil || !p.bridge.Available() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = p.bridge.StopService(ctx)
}

// Session represents an active Android VpnService TUN session.
type Session struct {
	dev       *FDDevice
	closeOnce sync.Once
}

func (s *Session) Device() tunnel.Device { return s.dev }
func (s *Session) Interface() string     { return s.dev.Name() }

func (s *Session) Close() platform.RestoreReport {
	s.closeOnce.Do(func() {
		_ = s.dev.Close()
	})
	return platform.RestoreReport{HostNetworkModified: false}
}

func orderIPsPreferV4(addrs []string) []string {
	var v4, v6 []string
	for _, a := range addrs {
		ip := net.ParseIP(a)
		if ip != nil && ip.To4() != nil {
			v4 = append(v4, a)
		} else {
			v6 = append(v6, a)
		}
	}
	return append(v4, v6...)
}

func mapAndroidError(err error) error {
	if err == nil {
		return nil
	}
	var ne *androidplugin.NativeError
	if errors.As(err, &ne) {
		switch ne.Code {
		case "Unauthorized", "Revoked":
			return &platform.RevokedError{Message: ne.Message}
		case "NetworkChanged":
			return &platform.NetworkChangedError{Message: ne.Message}
		case "NoNetwork", "DnsFailed", "DnsTimeout", "GatewayNetwork":
			return &protocol.NetworkError{Message: ne.Message}
		case "ServiceStartFailed", "VpnPrepareFailed", "ServiceNotRunning", "EstablishFailed", "ProtectSocketFailed":
			return &platform.StartupError{Message: ne.Message, Cause: err}
		}
	}
	return err
}
