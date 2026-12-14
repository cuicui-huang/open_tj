// Package androidplugin exposes the Go-to-Kotlin bridge for Open TJ's Android
// VpnService, underlying network tracking, notification permission, and legacy
// 0.2.1 credential migration.
package androidplugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// PluginID is the identifier registered in mygo-plugin.json.
const PluginID = "opentjvpn"

// Status describes the current Android VPN authorization and permission state.
type Status struct {
	VpnPrepared         bool   `json:"vpnPrepared"`
	NotificationGranted bool   `json:"notificationGranted"`
	ServiceRunning      bool   `json:"serviceRunning"`
	NetworkAvailable    bool   `json:"networkAvailable"`
	NetworkGeneration   int64  `json:"networkGeneration"`
	NetworkTransport    string `json:"networkTransport"`
}

// TunnelRequest configures Android VpnService.Builder.
type TunnelRequest struct {
	Address            string   `json:"address"`
	DNS                []string `json:"dns"`
	MTU                int      `json:"mtu"`
	Detail             string   `json:"detail"`
	ExpectedGeneration int64    `json:"expectedGeneration"`
}

// TunnelResult returns the detached TUN file descriptor and interface name.
type TunnelResult struct {
	FD        int    `json:"fd"`
	Interface string `json:"interface"`
}

// ResolveResult lists resolved IP addresses and the physical network generation used.
type ResolveResult struct {
	Addresses  []string `json:"addresses"`
	Generation int64    `json:"generation"`
	Transport  string   `json:"transport"`
}

// NetworkEvent is emitted when Android's underlying physical network changes.
type NetworkEvent struct {
	Generation int64  `json:"generation"`
	Available  bool   `json:"available"`
	Transport  string `json:"transport"`
}

// LegacyAccount holds account settings migrated from Open TJ Android 0.2.1.
type LegacyAccount struct {
	Found           bool   `json:"found"`
	Username        string `json:"username"`
	Password        string `json:"password,omitempty"`
	Method          string `json:"method"`
	Remember        bool   `json:"remember"`
	DecryptionError string `json:"decryptionError,omitempty"`
}

// EventHandler receives asynchronous events emitted by the Kotlin plugin.
type EventHandler struct {
	OnNetworkChanged     func(NetworkEvent)
	OnRevoked            func()
	OnDisconnectRequest  func()
	OnServiceDestroyed   func()
}

// Bridge abstracts the native Android plugin calls so internal/platform/android
// can be tested on desktop hosts without an Android runtime.
type Bridge interface {
	Available() bool
	Status(ctx context.Context) (Status, error)
	RequestNotificationPermission(ctx context.Context) (bool, error)
	PrepareVPN(ctx context.Context) (bool, error)
	StartService(ctx context.Context, detail string) (NetworkEvent, error)
	ResolveHost(ctx context.Context, host string) (ResolveResult, error)
	ProtectSocket(ctx context.Context, fd int, expectedGeneration int64) error
	EstablishTunnel(ctx context.Context, req TunnelRequest) (TunnelResult, error)
	UpdateNotification(ctx context.Context, title, detail string, connected bool) error
	StopService(ctx context.Context) error
	LoadLegacyAccount(ctx context.Context) (LegacyAccount, error)
	ClearLegacyAccount(ctx context.Context) error
	Subscribe(handler EventHandler) func()
}

// ErrUnavailable reports that the Android native plugin is not present on this platform.
var ErrUnavailable = errors.ErrUnsupported

// NativeError preserves the Kotlin PluginFailure code so callers can inspect it.
type NativeError struct {
	Code    string
	Message string
}

func (e *NativeError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("android plugin error: %s", e.Code)
}

// UnmarshalJSONHelper decodes JSON payloads from plugin events safely.
func UnmarshalEvent[T any](raw []byte) (T, bool) {
	var out T
	if len(raw) == 0 {
		return out, false
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, false
	}
	return out, true
}
