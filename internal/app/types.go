// Package app implements the bound MyGo service, application state snapshot,
// real-time events, credential/preference orchestration, and log management.
package app

import (
	"github.com/egoist/mygo"

	"open-tj.local/opentj/internal/diagnostics"
	"open-tj.local/opentj/internal/logging"
	"open-tj.local/opentj/internal/platform"
	"open-tj.local/opentj/internal/tunnel"
	"open-tj.local/opentj/internal/vpn"
)

// MyGo Events pushed from Go to every open window (main window + tray popover).
var (
	EventVPNState        = mygo.NewEvent[VPNStateEvent]("vpn:state")
	EventVPNTraffic      = mygo.NewEvent[VPNTrafficEvent]("vpn:traffic")
	EventVPNDiagnostics  = mygo.NewEvent[VPNDiagnosticsEvent]("vpn:diagnostics")
	EventVPNLog          = mygo.NewEvent[VPNLogEvent]("vpn:log")
	EventAppPreferences  = mygo.NewEvent[PreferencesEvent]("app:preferences")
	EventAppCapabilities = mygo.NewEvent[CapabilitiesEvent]("app:capabilities")
)

// ConnectRequest is sent by the frontend when the user initiates a connection.
// Password is only held in memory for this session and is never stored in
// snapshots, preferences, logs, or browser storage.
type ConnectRequest struct {
	Username         string `json:"username"`
	Password         string `json:"password"`
	Method           string `json:"method"`
	Remember         bool   `json:"remember"`
	UseSavedPassword bool   `json:"useSavedPassword"`
}

// PreferencesRequest updates user preferences.
type PreferencesRequest struct {
	Username      *string `json:"username,omitempty"`
	Method        *string `json:"method,omitempty"`
	Remember      *bool   `json:"remember,omitempty"`
	AutoConnect   *bool   `json:"autoConnect,omitempty"`
	NotifyConnect *bool   `json:"notifyOnConnect,omitempty"`
	OpenAtLogin   *bool   `json:"openAtLogin,omitempty"`
	Appearance    *string `json:"appearance,omitempty"`
}

// PreferencesState is the non-secret account and preference view returned to the UI.
type PreferencesState struct {
	Username        string `json:"username"`
	Method          string `json:"method"`
	Remember        bool   `json:"remember"`
	AutoConnect     bool   `json:"autoConnect"`
	NotifyOnConnect bool   `json:"notifyOnConnect"`
	OpenAtLogin     bool   `json:"openAtLogin"`
	Appearance      string `json:"appearance"`
}

// VPNStatePayload carries the current session state without credentials.
type VPNStatePayload struct {
	State            vpn.State `json:"state"`
	Status           string    `json:"status"`
	Detail           string    `json:"detail"`
	Interface        string    `json:"iface"`
	ConnectedAt      string    `json:"connectedAt,omitempty"`
	Active           bool      `json:"active"`
	Stopping         bool      `json:"stopping"`
	Connected        bool      `json:"connected"`
	Error            string    `json:"error,omitempty"`
	GatewayReason    int       `json:"gatewayReason,omitempty"`
	RecoveryRequired bool      `json:"recoveryRequired"`
	RestoreFailures  []string  `json:"restoreFailures,omitempty"`
}

// VPNStateEvent is emitted on `vpn:state`.
type VPNStateEvent struct {
	Seq       uint64          `json:"seq"`
	SessionID uint64          `json:"sessionId"`
	Payload   VPNStatePayload `json:"payload"`
}

// TrafficSnapshot holds live rates, totals, and 60-second sparkline histories.
type TrafficSnapshot struct {
	UploadBPS     float64   `json:"uploadBps"`
	DownloadBPS   float64   `json:"downloadBps"`
	UploadBytes   int64     `json:"uploadBytes"`
	DownloadBytes int64     `json:"downloadBytes"`
	UploadHistory []float64 `json:"uploadHistory"`
	DownHistory   []float64 `json:"downHistory"`
}

// VPNTrafficEvent is emitted on `vpn:traffic`.
type VPNTrafficEvent struct {
	Seq       uint64               `json:"seq"`
	SessionID uint64               `json:"sessionId"`
	Sample    tunnel.TrafficSample `json:"sample"`
	Snapshot  TrafficSnapshot      `json:"snapshot"`
}

// DiagnosticsSnapshot holds the latest campus probe results.
type DiagnosticsSnapshot struct {
	Checking  bool                      `json:"checking"`
	UpdatedAt string                    `json:"updatedAt,omitempty"`
	Probes    []diagnostics.ProbeResult `json:"probes"`
}

// VPNDiagnosticsEvent is emitted on `vpn:diagnostics`.
type VPNDiagnosticsEvent struct {
	Seq       uint64              `json:"seq"`
	SessionID uint64              `json:"sessionId"`
	Payload   DiagnosticsSnapshot `json:"payload"`
}

// VPNLogEvent is emitted on `vpn:log`.
type VPNLogEvent struct {
	Seq       uint64         `json:"seq"`
	SessionID uint64         `json:"sessionId"`
	Reset     bool           `json:"reset,omitempty"`
	Entry     *logging.Entry `json:"entry,omitempty"`
	Warnings  int            `json:"warnings"`
	Errors    int            `json:"errors"`
}

// PreferencesEvent is emitted on `app:preferences`.
type PreferencesEvent struct {
	Seq                 uint64           `json:"seq"`
	Preferences         PreferencesState `json:"preferences"`
	HasStoredCredential bool             `json:"hasStoredCredential"`
	CredentialError     string           `json:"credentialError,omitempty"`
	LoginError          string           `json:"loginError,omitempty"`
}

// CapabilitiesEvent is emitted on `app:capabilities`.
type CapabilitiesEvent struct {
	Seq          uint64                `json:"seq"`
	Capabilities platform.Capabilities `json:"capabilities"`
}

// LogQuery filters and paginates the in-memory log buffer.
type LogQuery struct {
	Level  string `json:"level"`
	Search string `json:"search"`
	Limit  int    `json:"limit"`
	Offset int    `json:"offset"`
}

// LogPage returns filtered logs and warning/error counts.
type LogPage struct {
	Entries  []logging.Entry `json:"entries"`
	Total    int             `json:"total"`
	Warnings int             `json:"warnings"`
	Errors   int             `json:"errors"`
}

// LicenseNotice describes a third-party dependency notice shown in Settings.
type LicenseNotice struct {
	Name    string `json:"name"`
	License string `json:"license"`
	Detail  string `json:"detail"`
}

// AppSnapshot is returned by OpenTJ.GetSnapshot() to hydrate the frontend cleanly.
type AppSnapshot struct {
	Seq                 uint64                `json:"seq"`
	SessionID           uint64                `json:"sessionId"`
	Version             string                `json:"version"`
	Gateway             string                `json:"gateway"`
	FirstLaunch         bool                  `json:"firstLaunch"`
	HasStoredCredential bool                  `json:"hasStoredCredential"`
	CredentialError     string                `json:"credentialError,omitempty"`
	LoginError          string                `json:"loginError,omitempty"`
	Preferences         PreferencesState      `json:"preferences"`
	VPN                 VPNStatePayload       `json:"vpn"`
	Traffic             TrafficSnapshot       `json:"traffic"`
	Diagnostics         DiagnosticsSnapshot   `json:"diagnostics"`
	Capabilities        platform.Capabilities `json:"capabilities"`
	Logs                LogPage               `json:"logs"`
}
