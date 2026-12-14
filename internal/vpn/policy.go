package vpn

import (
	"errors"

	"open-tj.local/opentj/internal/platform"
	"open-tj.local/opentj/internal/protocol"
)

// BackoffSeconds returns the reconnect delay sequence: 2, 4, 8, 16, 30 seconds.
func BackoffSeconds(attempt int) int {
	if attempt < 1 {
		attempt = 1
	}
	if attempt > 5 {
		attempt = 5
	}
	return min(30, 1<<attempt)
}

// retryPolicy determines whether the supervisor should schedule another attempt.
// It stops on user cancellation, credential/TLS/protocol/revocation errors,
// gateway-initiated session terminations, or unconfirmed host network recovery.
func retryPolicy(result Result, err error, sleeping, stopped, networkSwitch, everConnected bool) bool {
	if stopped {
		return false
	}
	if result.Site != nil && !result.Site.NetworkRestored() {
		return false
	}
	if result.Site != nil && result.Site.GatewayReason != 0 {
		return false
	}
	if isFatalError(err) {
		return false
	}
	if sleeping {
		return true
	}
	if networkSwitch {
		return true
	}
	if result.Site != nil && result.Site.HostNetworkModified && result.Site.StartupFailed {
		return false
	}
	if result.Site != nil && result.Site.Connected {
		return true
	}
	if everConnected && protocol.IsRetryable(err) {
		return true
	}
	return false
}

func isFatalError(err error) bool {
	if err == nil {
		return false
	}
	var (
		authErr   *protocol.AuthError
		protoErr  *protocol.ProtocolError
		closedErr *protocol.GatewayClosedError
		cancelErr *platform.UserCanceledError
		revErr    *platform.RevokedError
		startErr  *platform.StartupError
	)
	return errors.As(err, &authErr) ||
		errors.As(err, &protoErr) ||
		errors.As(err, &closedErr) ||
		errors.As(err, &cancelErr) ||
		errors.As(err, &revErr) ||
		errors.As(err, &startErr) ||
		protocol.IsTLSError(err)
}
