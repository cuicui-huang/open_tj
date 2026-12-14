//go:build !android

package androidplugin

import "context"

type stubBridge struct{}

// Default returns a non-Android stub bridge that reports ErrUnavailable.
func Default() Bridge {
	return stubBridge{}
}

func (stubBridge) Available() bool { return false }

func (stubBridge) Status(context.Context) (Status, error) {
	return Status{}, ErrUnavailable
}

func (stubBridge) RequestNotificationPermission(context.Context) (bool, error) {
	return false, ErrUnavailable
}

func (stubBridge) PrepareVPN(context.Context) (bool, error) {
	return false, ErrUnavailable
}

func (stubBridge) StartService(context.Context, string) (NetworkEvent, error) {
	return NetworkEvent{}, ErrUnavailable
}

func (stubBridge) ResolveHost(context.Context, string) (ResolveResult, error) {
	return ResolveResult{}, ErrUnavailable
}

func (stubBridge) ProtectSocket(context.Context, int, int64) error {
	return ErrUnavailable
}

func (stubBridge) EstablishTunnel(context.Context, TunnelRequest) (TunnelResult, error) {
	return TunnelResult{}, ErrUnavailable
}

func (stubBridge) UpdateNotification(context.Context, string, string, bool) error {
	return ErrUnavailable
}

func (stubBridge) StopService(context.Context) error {
	return ErrUnavailable
}

func (stubBridge) LoadLegacyAccount(context.Context) (LegacyAccount, error) {
	return LegacyAccount{}, ErrUnavailable
}

func (stubBridge) ClearLegacyAccount(context.Context) error {
	return ErrUnavailable
}

func (stubBridge) Subscribe(EventHandler) func() {
	return func() {}
}
