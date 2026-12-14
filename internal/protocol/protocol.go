package protocol

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"time"
)

// MTU is the IPv4 tunnel maximum transmission unit expected by the campus gateway.
const MTU = 1280

// WriteAll writes the complete slice p to w.
func WriteAll(w io.Writer, p []byte) error {
	for len(p) > 0 {
		n, err := w.Write(p)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		p = p[n:]
	}
	return nil
}

// ATP builds a 20-byte IPv4-encapsulated control packet (proto 255).
func ATP(command uint16, parameter uint32) []byte {
	p := make([]byte, 20)
	p[0] = 0x45
	p[9] = 255
	binary.BigEndian.PutUint16(p[2:], 20)
	binary.BigEndian.PutUint16(p[12:], command)
	binary.BigEndian.PutUint32(p[16:], parameter)
	return p
}

// ReadPacket reads a single IPv4 or ATP packet from the gateway stream.
func ReadPacket(r io.Reader) ([]byte, error) {
	h := make([]byte, 20)
	if _, err := io.ReadFull(r, h); err != nil {
		return nil, err
	}
	if h[0]>>4 != 4 || int(h[0]&15)*4 < 20 {
		return nil, &ProtocolError{Message: "invalid IPv4 header"}
	}
	n := int(binary.BigEndian.Uint16(h[2:]))
	if n < int(h[0]&15)*4 {
		return nil, &ProtocolError{Message: "invalid IPv4 length"}
	}
	p := make([]byte, n)
	copy(p, h)
	if _, err := io.ReadFull(r, p[20:]); err != nil {
		return nil, err
	}
	return p, nil
}

// WriteFrame writes a length-prefixed frame over a helper IPC stream.
// A zero-length slice is written as a 4-byte zero header (lease keepalive).
func WriteFrame(w io.Writer, p []byte) error {
	if len(p) > 65535 {
		return fmt.Errorf("frame too large")
	}
	var h [4]byte
	binary.BigEndian.PutUint32(h[:], uint32(len(p)))
	if err := WriteAll(w, h[:]); err != nil {
		return err
	}
	return WriteAll(w, p)
}

// ReadFrame reads a length-prefixed frame from a helper IPC stream.
func ReadFrame(r io.Reader) ([]byte, error) {
	var h [4]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(h[:])
	if n > 65535 || (n > 0 && n < 20) {
		return nil, fmt.Errorf("invalid frame length %d", n)
	}
	p := make([]byte, n)
	if _, err := io.ReadFull(r, p); err != nil {
		return nil, err
	}
	return p, nil
}

func readConfig(r io.Reader, kind byte) (map[string]json.RawMessage, error) {
	h := make([]byte, 16)
	if _, err := io.ReadFull(r, h); err != nil {
		return nil, err
	}
	n := binary.LittleEndian.Uint32(h[12:])
	if h[0] != kind || n > 1024*1024 {
		return nil, &ProtocolError{Message: "invalid config header"}
	}
	p := make([]byte, n)
	if _, err := io.ReadFull(r, p); err != nil {
		return nil, err
	}
	for len(p) > 0 && p[len(p)-1] == 0 {
		p = p[:len(p)-1]
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(p, &m); err != nil {
		return nil, &ProtocolError{Message: "invalid config JSON", Cause: err}
	}
	return m, nil
}

// ConfigRequest frames a gateway configuration request block.
func ConfigRequest(kind byte, payload []byte) []byte {
	p := make([]byte, 16+len(payload))
	p[0] = kind
	binary.LittleEndian.PutUint32(p[12:], uint32(len(payload)))
	copy(p[16:], payload)
	return p
}

// IPv4 parses either a dotted IPv4 string or a little-endian uint32 JSON value.
func IPv4(raw json.RawMessage) (string, error) {
	var s string
	if json.Unmarshal(raw, &s) == nil && net.ParseIP(s).To4() != nil {
		return s, nil
	}
	var n uint32
	if err := json.Unmarshal(raw, &n); err != nil {
		return "", err
	}
	p := make(net.IP, 4)
	binary.LittleEndian.PutUint32(p, n)
	return p.String(), nil
}

// TunnelConfig holds the normalized parameters negotiated with the gateway.
type TunnelConfig struct {
	Address           string
	DNS               []string
	KeepaliveInterval time.Duration
}

// ParseTunnelConfig extracts the client IPv4 address, DNS servers, and
// heartbeat period from the gateway's common and network JSON payloads.
func ParseTunnelConfig(common, network map[string]json.RawMessage) (TunnelConfig, error) {
	ip, err := IPv4(network["client_ipv4"])
	if err != nil {
		return TunnelConfig{}, &ProtocolError{Message: "网关未返回有效的客户端 IPv4 地址", Cause: err}
	}
	dns, err := parseDNS(network["dns_servers"])
	if err != nil {
		return TunnelConfig{}, &ProtocolError{Message: "网关未返回有效的 DNS 配置", Cause: err}
	}
	var keepalive int
	if raw, ok := common["keepalive_interval"]; ok {
		_ = json.Unmarshal(raw, &keepalive)
	}
	if keepalive <= 0 {
		keepalive = 30
	}
	return TunnelConfig{
		Address:           ip,
		DNS:               dns,
		KeepaliveInterval: time.Duration(keepalive) * time.Second,
	}, nil
}

func parseDNS(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var items []struct {
		IPv4 []json.RawMessage `json:"ipv4"`
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}
	var dns []string
	for _, item := range items {
		for _, value := range item.IPv4 {
			address, err := IPv4(value)
			if err != nil {
				return nil, err
			}
			dns = append(dns, address)
		}
	}
	if len(dns) > 4 {
		dns = dns[:4]
	}
	return dns, nil
}
