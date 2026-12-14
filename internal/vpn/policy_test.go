package vpn

import (
	"errors"
	"testing"

	"open-tj.local/opentj/internal/platform"
	"open-tj.local/opentj/internal/protocol"
)

func TestBackoffSequence(t *testing.T) {
	want := []int{2, 4, 8, 16, 30, 30}
	for i, w := range want {
		if got := BackoffSeconds(i + 1); got != w {
			t.Errorf("BackoffSeconds(%d) = %d, want %d", i+1, got, w)
		}
	}
}

func TestRetryPolicy(t *testing.T) {
	clean := &SiteResult{
		HostNetworkModified: true,
		CleanupConfirmed:    true,
		ParentStateRestored: true,
		OuterRouteRestored:  true,
		Connected:           true,
	}
	result := Result{Site: clean}
	if !retryPolicy(result, nil, false, false, false, true) {
		t.Fatal("restored disconnect should retry")
	}
	if retryPolicy(result, nil, false, true, false, true) {
		t.Fatal("manual stop must not retry")
	}
	clean.StartupFailed = true
	clean.Connected = false
	if retryPolicy(result, nil, false, false, false, false) {
		t.Fatal("startup failure must stop")
	}
	if !retryPolicy(result, nil, true, false, false, false) {
		t.Fatal("sleep cancellation should resume after cleanup")
	}

	for name, reset := range map[string]func(){
		"cleanup":     func() { clean.CleanupConfirmed = false },
		"parent":      func() { clean.ParentStateRestored = false },
		"outer route": func() { clean.OuterRouteRestored = false },
	} {
		reset()
		if retryPolicy(result, nil, true, false, false, true) {
			t.Fatalf("sleep must not bypass failed recovery: %s", name)
		}
		clean.CleanupConfirmed, clean.ParentStateRestored, clean.OuterRouteRestored = true, true, true
	}

	if retryPolicy(Result{Error: "auth"}, &protocol.AuthError{Method: "LDAP3", StatusCode: 200}, false, false, false, true) {
		t.Fatal("AuthError must never retry")
	}
	if retryPolicy(Result{Error: "tls"}, &protocol.TLSError{Cause: errors.New("x509")}, false, false, false, true) {
		t.Fatal("TLSError must never retry")
	}
	if retryPolicy(Result{Error: "proto"}, &protocol.ProtocolError{Message: "bad"}, false, false, false, true) {
		t.Fatal("ProtocolError must never retry")
	}
	if retryPolicy(Result{Error: "revoked"}, &platform.RevokedError{Message: "revoked"}, false, false, false, true) {
		t.Fatal("RevokedError must never retry")
	}
	if !retryPolicy(Result{Error: "net"}, &protocol.NetworkError{Message: "reset"}, false, false, false, true) {
		t.Fatal("transient NetworkError after previous connection should retry")
	}
}

func TestGatewayTerminationStopsRetry(t *testing.T) {
	for _, reason := range []int{1, 8} {
		site := &SiteResult{
			HostNetworkModified: true,
			CleanupConfirmed:    true,
			ParentStateRestored: true,
			OuterRouteRestored:  true,
			Connected:           true,
			GatewayReason:       reason,
		}
		err := &protocol.GatewayClosedError{Reason: uint32(reason)}
		if retryPolicy(Result{Site: site}, err, false, false, false, true) {
			t.Fatalf("gateway termination %d must not retry", reason)
		}
		if retryPolicy(Result{Site: site}, err, true, false, false, true) {
			t.Fatalf("sleep must not bypass gateway termination %d", reason)
		}
	}
}

func TestGatewayMessagesAndResultSummary(t *testing.T) {
	cases := map[int]string{
		1: "账号已在其他设备登录，本连接被顶下线。请先断开其他设备后重试。",
		8: "网关拒绝了本次会话。请确认没有其他设备或客户端使用同一账号在线，然后重试。",
	}
	for reason, want := range cases {
		if got := GatewayMessage(reason); got != want {
			t.Errorf("GatewayMessage(%d) = %q", reason, got)
		}
	}
	result := Result{Site: &SiteResult{
		HostNetworkModified: true,
		CleanupConfirmed:    true,
		ParentStateRestored: true,
		OuterRouteRestored:  true,
		GatewayReason:       8,
		ConnectionError:     "网关终止会话，原因码 8",
	}}
	status, detail := result.Summary()
	if status != "连接失败" || detail != cases[8] {
		t.Fatalf("summary %q %q", status, detail)
	}
	if result.Level() != "error" {
		t.Fatalf("level %q", result.Level())
	}
}
