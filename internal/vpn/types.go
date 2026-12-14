package vpn

import (
	"fmt"

	"open-tj.local/opentj/internal/diagnostics"
	"open-tj.local/opentj/internal/platform"
	"open-tj.local/opentj/internal/protocol"
)

// State represents the unified cross-platform VPN connection state machine.
type State string

const (
	StateIdle             State = "idle"
	StateAuthorizing      State = "authorizing"
	StateConnecting       State = "connecting"
	StateConnected        State = "connected"
	StateDisconnecting    State = "disconnecting"
	StateReconnecting     State = "reconnecting"
	StateSuspended        State = "suspended"
	StateFailed           State = "failed"
	StateRecoveryRequired State = "recovery_required"
)

// Result is the outcome of one connection attempt.
type Result struct {
	Login       string      `json:"login,omitempty"`
	Error       string      `json:"error,omitempty"`
	LogoutError string      `json:"logout_error,omitempty"`
	Site        *SiteResult `json:"site_test,omitempty"`
}

// SiteResult describes the tunnel and how the host network was restored.
type SiteResult struct {
	HostNetworkModified    bool                      `json:"host_network_modified"`
	ConnectionError        string                    `json:"connection_error,omitempty"`
	StartupFailed          bool                      `json:"startup_failed,omitempty"`
	CleanupConfirmed       bool                      `json:"cleanup_confirmed,omitempty"`
	NetworkRestoreFailures []string                  `json:"network_restore_failures,omitempty"`
	HelperError            string                    `json:"helper_error,omitempty"`
	ParentStateRestored    bool                      `json:"parent_state_restored,omitempty"`
	OuterRouteRestored     bool                      `json:"outer_route_restored,omitempty"`
	ConnectivityProbes     []diagnostics.ProbeResult `json:"connectivity_probes,omitempty"`
	Diagnostics            Diagnostics               `json:"diagnostics,omitempty"`
	Connected              bool                      `json:"connected,omitempty"`
	GatewayReason          int                       `json:"gateway_reason,omitempty"`
}

// Diagnostics holds the tunnel counters collected at teardown.
type Diagnostics struct {
	DownloadBytes      int64   `json:"download_bytes"`
	UploadBytes        int64   `json:"upload_bytes"`
	ConnectedSeconds   float64 `json:"connected_seconds"`
	PacketsSent        int64   `json:"packets_sent"`
	PacketsReceived    int64   `json:"packets_received"`
	HeartbeatsReceived int64   `json:"heartbeats_received"`
}

// ApplyRestore copies platform restore verification fields into SiteResult.
func (s *SiteResult) ApplyRestore(r platform.RestoreReport) {
	if s == nil {
		return
	}
	s.HostNetworkModified = r.HostNetworkModified
	s.CleanupConfirmed = r.CleanupConfirmed
	s.NetworkRestoreFailures = append([]string(nil), r.NetworkRestoreFailures...)
	s.HelperError = r.HelperError
	s.ParentStateRestored = r.ParentStateRestored
	s.OuterRouteRestored = r.OuterRouteRestored
}

// NetworkRestored reports whether every host network change was confirmed
// undone. A session that never changed host network settings counts as restored.
func (s *SiteResult) NetworkRestored() bool {
	if s == nil || !s.HostNetworkModified {
		return true
	}
	return s.CleanupConfirmed && s.ParentStateRestored && s.OuterRouteRestored
}

// GatewayMessage explains a gateway termination reason code in user terms.
func GatewayMessage(reason int) string {
	return protocol.GatewayMessage(reason)
}

// Level returns "error" for a failed attempt or unconfirmed network restore,
// and "info" otherwise.
func (r Result) Level() string {
	if r.Error != "" {
		return "error"
	}
	if r.Site != nil && (r.Site.ConnectionError != "" || !r.Site.NetworkRestored()) {
		return "error"
	}
	return "info"
}

// Summary returns a concise Chinese status headline and detail line.
func (r Result) Summary() (status, detail string) {
	if r.Site != nil && r.Site.HostNetworkModified && !r.Site.NetworkRestored() {
		return "网络恢复需要检查", "部分网络设置未能确认恢复，请查看连接详情"
	}
	if r.Site != nil && r.Site.GatewayReason != 0 {
		return "连接失败", GatewayMessage(r.Site.GatewayReason)
	}
	err := r.Error
	if err == "" && r.Site != nil {
		err = r.Site.ConnectionError
		if err == "" {
			err = r.Site.HelperError
		}
	}
	if err != "" {
		return "连接失败", err
	}
	return "已断开", "网络设置已恢复"
}

func formatFailureMessage(err error) string {
	if err == nil {
		return ""
	}
	return fmt.Sprintf("%s", err.Error())
}
