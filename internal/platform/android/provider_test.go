package android

import (
	"context"
	"errors"
	"testing"

	"golang.org/x/sys/unix"

	"open-tj.local/opentj/internal/platform"
	androidplugin "open-tj.local/opentj/native/android"
)

type fakeBridge struct {
	available     bool
	prepared      bool
	resolved      androidplugin.ResolveResult
	establishErr  error
	handler       androidplugin.EventHandler
	stopCalls     int
	clearCalls    int
	legacyAccount androidplugin.LegacyAccount
	tunFD         int
}

func (f *fakeBridge) Available() bool { return f.available }
func (f *fakeBridge) Status(context.Context) (androidplugin.Status, error) {
	return androidplugin.Status{VpnPrepared: f.prepared, NetworkAvailable: true, NetworkGeneration: 1}, nil
}
func (f *fakeBridge) RequestNotificationPermission(context.Context) (bool, error) { return true, nil }
func (f *fakeBridge) PrepareVPN(context.Context) (bool, error)                    { return f.prepared, nil }
func (f *fakeBridge) StartService(context.Context, string) (androidplugin.NetworkEvent, error) {
	return androidplugin.NetworkEvent{Available: true, Generation: 1, Transport: "Wi-Fi"}, nil
}
func (f *fakeBridge) ResolveHost(context.Context, string) (androidplugin.ResolveResult, error) {
	return f.resolved, nil
}
func (f *fakeBridge) ProtectSocket(context.Context, int, int64) error { return nil }
func (f *fakeBridge) EstablishTunnel(context.Context, androidplugin.TunnelRequest) (androidplugin.TunnelResult, error) {
	if f.establishErr != nil {
		return androidplugin.TunnelResult{}, f.establishErr
	}
	return androidplugin.TunnelResult{FD: f.tunFD, Interface: "tun0"}, nil
}
func (f *fakeBridge) UpdateNotification(context.Context, string, string, bool) error { return nil }
func (f *fakeBridge) StopService(context.Context) error {
	f.stopCalls++
	return nil
}
func (f *fakeBridge) LoadLegacyAccount(context.Context) (androidplugin.LegacyAccount, error) {
	return f.legacyAccount, nil
}
func (f *fakeBridge) ClearLegacyAccount(context.Context) error {
	f.clearCalls++
	return nil
}
func (f *fakeBridge) Subscribe(h androidplugin.EventHandler) func() {
	f.handler = h
	return func() {}
}

func TestProviderAuthorizeAndOpenCloseTunnel(t *testing.T) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_DGRAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fds[1])

	fb := &fakeBridge{
		available: true,
		prepared:  true,
		resolved:  androidplugin.ResolveResult{Addresses: []string{"202.120.1.1"}, Generation: 1, Transport: "Wi-Fi"},
		tunFD:     fds[0],
	}
	var disconnects, revokes int
	p := NewProvider(fb, Hooks{
		OnDisconnectRequested: func() { disconnects++ },
		OnRevoked:             func() { revokes++ },
	})
	defer p.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	watch := p.WatchNetwork(ctx)

	if err := p.Authorize(ctx, nil); err != nil {
		t.Fatal(err)
	}
	nc, err := p.PrepareNetwork(ctx, "vpn.tongji.cn")
	if err != nil {
		t.Fatal(err)
	}
	if nc.Generation != 1 || nc.Transport != "Wi-Fi" {
		t.Fatalf("unexpected network context: %+v", nc)
	}
	sess, err := p.OpenTunnel(ctx, platform.TunnelParams{
		Address:        "10.0.0.2",
		DNS:            []string{"10.0.0.1"},
		MTU:            1280,
		NetworkContext: nc,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if sess.Interface() != "tun0" {
		t.Fatalf("iface = %q", sess.Interface())
	}

	// Simulate Android events.
	fb.handler.OnNetworkChanged(androidplugin.NetworkEvent{Generation: 2, Available: true, Transport: "移动网络"})
	ev := <-watch
	if ev.Generation != 2 || ev.Transport != "移动网络" {
		t.Fatalf("unexpected watch event: %+v", ev)
	}
	fb.handler.OnDisconnectRequest()
	fb.handler.OnRevoked()
	if disconnects != 1 || revokes != 1 {
		t.Fatalf("disconnects=%d revokes=%d", disconnects, revokes)
	}

	report := sess.Close()
	if !report.NetworkRestored() {
		t.Fatal("android restore report should count as restored")
	}
	p.CleanupIdle()
	if fb.stopCalls != 1 {
		t.Fatalf("stopCalls = %d, want 1", fb.stopCalls)
	}
}

func TestProviderDeniedOrRevoked(t *testing.T) {
	fb := &fakeBridge{available: true, prepared: false}
	p := NewProvider(fb, Hooks{})
	err := p.Authorize(context.Background(), nil)
	var cancelErr *platform.UserCanceledError
	if !errors.As(err, &cancelErr) {
		t.Fatalf("expected UserCanceledError, got %T: %v", err, err)
	}

	fb.prepared = true
	fb.establishErr = &androidplugin.NativeError{Code: "Revoked", Message: "revoked"}
	_, err = p.OpenTunnel(context.Background(), platform.TunnelParams{Address: "10.0.0.2"}, nil)
	var revErr *platform.RevokedError
	if !errors.As(err, &revErr) {
		t.Fatalf("expected RevokedError, got %T: %v", err, err)
	}
}

func TestMigrateLegacyAccount(t *testing.T) {
	fb := &fakeBridge{
		available: true,
		legacyAccount: androidplugin.LegacyAccount{
			Found:    true,
			Username: "2250001",
			Password: "pw",
			Method:   "LDAP2",
			Remember: true,
		},
	}
	m := MigrateLegacyAccount(context.Background(), fb)
	if !m.Found || !m.HasPassword || m.Prefs.Username != "2250001" || m.Prefs.Method != "LDAP2" {
		t.Fatalf("unexpected migration: %+v", m)
	}
	if fb.clearCalls != 0 {
		t.Fatal("legacy account must not be cleared before Go persists it")
	}
	m.Cleanup()
	if fb.clearCalls != 1 {
		t.Fatalf("clearCalls = %d, want 1", fb.clearCalls)
	}
}
