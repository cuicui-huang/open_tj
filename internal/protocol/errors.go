// Package protocol implements the Tongji campus VPN HTTP/TLS authentication,
// gateway configuration exchange, and IPv4/ATP wire framing shared across
// macOS and Android.
package protocol

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"strings"
)

// AuthError reports rejected credentials or invalid authentication parameters.
type AuthError struct {
	Method     string
	StatusCode int
	Message    string
}

func (e *AuthError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Method != "" && e.StatusCode != 0 {
		return fmt.Sprintf("认证失败（%s，HTTP %d），请核对账号、密码和认证方式", e.Method, e.StatusCode)
	}
	return "账号验证失败，请检查账号、密码和认证方式"
}

// ProtocolError reports an incompatible or malformed response from the gateway.
type ProtocolError struct {
	Message string
	Cause   error
}

func (e *ProtocolError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Cause != nil {
		return fmt.Sprintf("网关协议不兼容：%v", e.Cause)
	}
	return "网关协议不兼容"
}

func (e *ProtocolError) Unwrap() error { return e.Cause }

// TLSError reports certificate or TLS verification failures that must not be
// silently retried.
type TLSError struct {
	Cause error
}

func (e *TLSError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("服务器安全连接验证失败，请检查系统时间和网络：%v", e.Cause)
	}
	return "服务器安全连接验证失败，请检查系统时间和网络"
}

func (e *TLSError) Unwrap() error { return e.Cause }

// GatewayClosedError reports that the gateway ended the session itself. A
// reason of 1 means a newer login preempted this one; 8 is a generic rejection.
type GatewayClosedError struct {
	Reason uint32
}

func (e *GatewayClosedError) Error() string {
	return fmt.Sprintf("网关终止会话，原因码 %d", e.Reason)
}

// GatewayMessage explains a gateway termination in user terms.
func GatewayMessage(reason int) string {
	switch reason {
	case 1:
		return "账号已在其他设备登录，本连接被顶下线。请先断开其他设备后重试。"
	case 8:
		return "网关拒绝了本次会话。请确认没有其他设备或客户端使用同一账号在线，然后重试。"
	default:
		return fmt.Sprintf("网关终止了会话（原因码 %d）。请稍后重试；若持续出现，请确认账号未在其他设备登录。", reason)
	}
}

// NetworkError reports a transient transport or gateway availability error that
// can safely be retried with backoff.
type NetworkError struct {
	Message string
	Cause   error
}

func (e *NetworkError) Error() string {
	if e.Message != "" && e.Cause != nil {
		return fmt.Sprintf("%s：%v", e.Message, e.Cause)
	}
	if e.Message != "" {
		return e.Message
	}
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return "网络连接中断"
}

func (e *NetworkError) Unwrap() error { return e.Cause }

// IsTLSError reports whether err is a certificate or TLS validation failure.
func IsTLSError(err error) bool {
	if err == nil {
		return false
	}
	var tlsErr *TLSError
	if errors.As(err, &tlsErr) {
		return true
	}
	var certInvalid x509.CertificateInvalidError
	var unknownAuth x509.UnknownAuthorityError
	var hostErr x509.HostnameError
	var sysRoots x509.SystemRootsError
	var recordErr tls.RecordHeaderError
	return errors.As(err, &certInvalid) ||
		errors.As(err, &unknownAuth) ||
		errors.As(err, &hostErr) ||
		errors.As(err, &sysRoots) ||
		errors.As(err, &recordErr) ||
		strings.Contains(strings.ToLower(err.Error()), "x509:")
}

// IsRetryable reports whether an error during login or tunneling represents a
// transient network condition rather than a fatal credential/TLS/gateway error.
func IsRetryable(err error) bool {
	if err == nil {
		return false
	}
	var authErr *AuthError
	var protoErr *ProtocolError
	var closedErr *GatewayClosedError
	if errors.As(err, &authErr) || errors.As(err, &protoErr) || errors.As(err, &closedErr) || IsTLSError(err) {
		return false
	}
	var netErr *NetworkError
	if errors.As(err, &netErr) {
		return true
	}
	var opErr net.Error
	return errors.As(err, &opErr)
}
