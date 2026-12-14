// Package platform defines the OS-neutral interfaces isolating macOS and
// Android system differences behind the shared VPN core.
package platform

import (
	"context"
	"net"

	"open-tj.local/opentj/internal/credentials"
	"open-tj.local/opentj/internal/settings"
	"open-tj.local/opentj/internal/tunnel"
)

// TunnelParams holds the negotiated gateway parameters needed to bring up the
// platform tunnel interface.
type TunnelParams struct {
	Address        string
	DNS            []string
	MTU            int
	GatewayIP      string
	Detail         string
	NetworkContext *NetworkContext
}

// NetworkContext carries platform-specific pre-flight state gathered before
// establishing the gateway connection (physical route snapshot on macOS,
// underlying physical network generation on Android).
type NetworkContext struct {
	DialContext func(ctx context.Context, network, addr string) (net.Conn, error)
	Generation  int64
	Transport   string
	Data        any
}

// NetworkChange signals that the underlying OS physical network changed.
type NetworkChange struct {
	Available  bool
	Generation int64
	Transport  string
}

// RestoreReport summarizes host network cleanup after a tunnel closes.
type RestoreReport struct {
	HostNetworkModified    bool     `json:"host_network_modified"`
	CleanupConfirmed       bool     `json:"cleanup_confirmed,omitempty"`
	NetworkRestoreFailures []string `json:"network_restore_failures,omitempty"`
	HelperError            string   `json:"helper_error,omitempty"`
	ParentStateRestored    bool     `json:"parent_state_restored,omitempty"`
	OuterRouteRestored     bool     `json:"outer_route_restored,omitempty"`
}

// NetworkRestored reports whether every host network modification was confirmed
// undone. A session that never modified host network settings counts as restored.
func (r RestoreReport) NetworkRestored() bool {
	if !r.HostNetworkModified {
		return true
	}
	return r.CleanupConfirmed && r.ParentStateRestored && r.OuterRouteRestored
}

// TunnelSession represents an active platform tunnel interface and its cleanup hook.
type TunnelSession interface {
	Device() tunnel.Device
	Interface() string
	Close() RestoreReport
}

// TunnelProgress receives status messages during privileged authorization/setup.
type TunnelProgress interface {
	Progress(message, component string)
	Log(level, component, message string)
}

// TunnelProvider abstracts OS VPN permission, pre-flight network selection,
// tunnel interface creation, and cleanup.
type TunnelProvider interface {
	Supported() bool
	Authorize(ctx context.Context, progress TunnelProgress) error
	PrepareNetwork(ctx context.Context, gatewayHost string) (*NetworkContext, error)
	OpenTunnel(ctx context.Context, params TunnelParams, progress TunnelProgress) (TunnelSession, error)
	WatchNetwork(ctx context.Context) <-chan NetworkChange
	UpdateStatus(title, detail string, connected bool)
	CleanupIdle()
}

// Capabilities describes platform features and permission states exposed to the UI.
type Capabilities struct {
	Platform                 string `json:"platform"`
	SupportsOpenAtLogin      bool   `json:"supportsOpenAtLogin"`
	SupportsTray             bool   `json:"supportsTray"`
	SupportsWindowShortcuts  bool   `json:"supportsWindowShortcuts"`
	SupportsFileLogs         bool   `json:"supportsFileLogs"`
	SupportsSleepWake        bool   `json:"supportsSleepWake"`
	SupportsVpnPermission    bool   `json:"supportsVpnPermission"`
	SupportsNotifyPermission bool   `json:"supportsNotifyPermission"`
	VpnAuthorized            bool   `json:"vpnAuthorized"`
	NotificationAuthorized   bool   `json:"notificationAuthorized"`
	NetworkAvailable         bool   `json:"networkAvailable"`
	NetworkTransport         string `json:"networkTransport,omitempty"`
	CanOpenTunnel            bool   `json:"canOpenTunnel"`
}

// MigratedAccount holds legacy preferences and credentials migrated from an
// earlier platform-specific release (macOS SwiftUI / Android 0.2.1).
type MigratedAccount struct {
	Found           bool
	Prefs           settings.Preferences
	Creds           credentials.Credentials
	HasPassword     bool
	DecryptionError string
	Cleanup         func()
}

// UserCanceledError reports that the user declined a system prompt.
type UserCanceledError struct {
	Message string
}

func (e *UserCanceledError) Error() string { return e.Message }

// RevokedError reports that system VPN authorization was revoked or missing.
type RevokedError struct {
	Message string
}

func (e *RevokedError) Error() string { return e.Message }

// StartupError reports a fatal pre-tunnel setup failure that should not retry.
type StartupError struct {
	Message string
	Cause   error
}

func (e *StartupError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return "隧道初始化失败"
}

func (e *StartupError) Unwrap() error { return e.Cause }

// NetworkChangedError signals that the physical network switched mid-attempt.
type NetworkChangedError struct {
	Message string
}

func (e *NetworkChangedError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return "网络发生变化，正在重新连接"
}
