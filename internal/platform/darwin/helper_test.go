//go:build darwin

package darwin

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"open-tj.local/opentj/internal/platform"
	"open-tj.local/opentj/internal/protocol"
	"open-tj.local/opentj/internal/tunnel"
)

type fakeHelperTunnelDevice struct {
	incoming, outgoing chan []byte
	closed             chan struct{}
	once               sync.Once
}

func newFakeHelperTunnelDevice() *fakeHelperTunnelDevice {
	return &fakeHelperTunnelDevice{
		incoming: make(chan []byte, 8),
		outgoing: make(chan []byte, 8),
		closed:   make(chan struct{}),
	}
}

func (d *fakeHelperTunnelDevice) ReadPacket() ([]byte, error) {
	select {
	case p := <-d.outgoing:
		return p, nil
	case <-d.closed:
		return nil, io.EOF
	}
}

func (d *fakeHelperTunnelDevice) WritePacket(p []byte) error {
	cp := append([]byte(nil), p...)
	select {
	case d.incoming <- cp:
		return nil
	case <-d.closed:
		return io.EOF
	}
}

func (d *fakeHelperTunnelDevice) Close() error {
	d.once.Do(func() { close(d.closed) })
	return nil
}

func (d *fakeHelperTunnelDevice) Name() string { return "utun-test" }

func packet(i int) []byte {
	p := make([]byte, 1280)
	p[0] = 0x45
	p[9] = 6
	binary.BigEndian.PutUint16(p[2:], uint16(len(p)))
	binary.BigEndian.PutUint32(p[20:], uint32(i))
	return p
}

func TestHelperDuplexAndParentDeath(t *testing.T) {
	a, b := net.Pipe()
	d := newFakeHelperTunnelDevice()
	done := make(chan error, 1)
	go func() { done <- helperPump(context.Background(), a, a, d, func() error { return nil }) }()
	p := packet(42)
	if err := protocol.WriteFrame(b, p); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-d.incoming:
		if len(got) != 1280 {
			t.Fatal(len(got))
		}
	case <-time.After(time.Second):
		t.Fatal("packet not delivered")
	}
	d.outgoing <- p
	if _, err := protocol.ReadFrame(b); err != nil {
		t.Fatal(err)
	}
	_ = b.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("helper survived parent death")
	}
}

func TestHelperGuardFailureStopsForwarding(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	d := newFakeHelperTunnelDevice()
	done := make(chan error, 1)
	go func() {
		done <- helperPump(context.Background(), a, a, d, func() error { return errors.New("injected IPv6 conflict") })
	}()
	select {
	case err := <-done:
		if err.Error() != "injected IPv6 conflict" {
			t.Fatal(err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("guard failed to stop helper")
	}
}

func TestOwnedRoutesRemovedBeforeDeviceClose(t *testing.T) {
	a, b := net.Pipe()
	d := newFakeHelperTunnelDevice()
	done := make(chan error, 1)
	called := make(chan bool, 1)
	go func() {
		done <- helperPump(context.Background(), a, a, d, func() error { return nil }, func() {
			select {
			case <-d.closed:
				called <- false
			default:
				called <- true
			}
		})
	}()
	_ = b.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("cleanup hung")
	}
	if !<-called {
		t.Fatal("device closed before route cleanup")
	}
	select {
	case <-d.closed:
	default:
		t.Fatal("device not closed after cleanup")
	}
}

func TestHelperReadyAndFirstPacketInSameRead(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	var wire bytes.Buffer
	wire.WriteString("{\"ready\":true}\n")
	p := packet(123)
	_ = protocol.WriteFrame(&wire, p)
	go func() { _ = protocol.WriteAll(b, wire.Bytes()) }()
	r := bufio.NewReader(a)
	if _, err := ReadLine(r, 65536); err != nil {
		t.Fatal(err)
	}
	if r.Buffered() == 0 {
		t.Fatal("fixture did not buffer packet")
	}
	gateway, remote := net.Pipe()
	defer remote.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	dev := newHelperDevice(&BufferedConn{Conn: a, Reader: r}, "utun9")
	go func() {
		done <- tunnel.Bridge(ctx, gateway, gateway, dev, time.Hour, &tunnel.BridgeStats{})
	}()
	_ = remote.SetReadDeadline(time.Now().Add(time.Second))
	got, err := protocol.ReadPacket(remote)
	if err != nil || !bytes.Equal(got, p) {
		t.Fatalf("first buffered packet lost: %v", err)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("shutdown hung")
	}
}

func TestHandshakeLineLimit(t *testing.T) {
	for _, size := range []int{64, 8192} {
		r := bufio.NewReader(strings.NewReader(strings.Repeat("x", size) + "\n"))
		if _, err := ReadLine(r, 32); err == nil {
			t.Fatal("unbounded line accepted")
		}
	}
	if _, err := ReadLine(bufio.NewReader(strings.NewReader("truncated")), 32); err == nil {
		t.Fatal("truncated line accepted")
	}
}

func TestDisabledServiceDoesNotReusePreviousName(t *testing.T) {
	run := func(...string) (string, error) {
		return "(1) Wi-Fi\n(Hardware Port: Wi-Fi, Device: en0)\n(*) Ethernet\n(Hardware Port: Ethernet, Device: en5)", nil
	}
	if _, err := ActiveService(run, "en5"); err == nil {
		t.Fatal("disabled service matched Wi-Fi")
	}
}

func TestInvalidHelperConfigNeverRunsCommands(t *testing.T) {
	calls := 0
	n := Network{Run: func(...string) (string, error) { calls++; return "", nil }}
	if err := n.Configure("utun9"); err == nil {
		t.Fatal("missing config accepted")
	}
	if calls != 0 {
		t.Fatal("invalid config executed commands")
	}
}

func TestHelperStartErrorExplainsCancellation(t *testing.T) {
	cases := []struct {
		name     string
		stderr   string
		want     string
		canceled bool
	}{
		{"canceled", "0:55: execution error: User canceled. (-128)\n", "已取消管理员授权", true},
		{"refused", "0:55: execution error: Open TJ is not allowed to send keystrokes. (1002)", "隐私与安全性", false},
		{"silent", "", "没有启动", false},
		{"other", "0:55: execution error: something odd happened (42)\nmore", "something odd happened", false},
	}
	for _, tc := range cases {
		err := helperStartError(tc.stderr)
		if !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: helperStartError = %q, want %q", tc.name, err.Error(), tc.want)
		}
		var cancelErr *platform.UserCanceledError
		if tc.canceled && !errors.As(err, &cancelErr) {
			t.Errorf("%s: expected UserCanceledError, got %T", tc.name, err)
		}
	}
}

func TestTrayIconAndRateFormatting(t *testing.T) {
	idle := trayIcon(false, false)
	connecting := trayIcon(false, true)
	connected := trayIcon(true, true)
	if len(idle) == 0 || bytes.Equal(idle, connecting) || bytes.Equal(connecting, connected) {
		t.Fatal("tray icons should be distinct non-empty PNGs")
	}
	v, u := formatRateParts(1536)
	if v != "1.5" || u != "KB/s" {
		t.Fatalf("formatRateParts = %q %q", v, u)
	}
}
