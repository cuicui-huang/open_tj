package android

import (
	"context"
	"encoding/binary"
	"net"
	"testing"

	"golang.org/x/sys/unix"
)

func ipv4Packet(payload byte) []byte {
	p := make([]byte, 24)
	p[0] = 0x45
	p[9] = 17
	binary.BigEndian.PutUint16(p[2:], uint16(len(p)))
	p[20] = payload
	return p
}

func TestFDDeviceReadWriteAndFiltersIPv6(t *testing.T) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_DGRAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	dev, err := NewFDDevice(fds[0], "tun0", 1280)
	if err != nil {
		_ = unix.Close(fds[1])
		t.Fatal(err)
	}
	defer dev.Close()
	peer, err := NewFDDevice(fds[1], "peer", 1280)
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()

	// Send IPv6 packet (must be ignored) followed by IPv4 packet.
	v6 := make([]byte, 40)
	v6[0] = 0x60
	if err := peer.WritePacket(v6); err != nil {
		t.Fatal(err)
	}
	want := ipv4Packet(0x7a)
	if err := peer.WritePacket(want); err != nil {
		t.Fatal(err)
	}

	got, err := dev.ReadPacket()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) || got[20] != 0x7a {
		t.Fatalf("unexpected packet: %x", got)
	}

	// Write back through dev and read on raw peer fd.
	if err := dev.WritePacket(ipv4Packet(0x55)); err != nil {
		t.Fatal(err)
	}
	got2, err := peer.ReadPacket()
	if err != nil || got2[20] != 0x55 {
		t.Fatalf("reverse read failed: %v %x", err, got2)
	}
}

func TestFDDeviceCloseUnblocksRead(t *testing.T) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_DGRAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fds[1])
	dev, err := NewFDDevice(fds[0], "tun0", 1280)
	if err != nil {
		t.Fatal(err)
	}
	errCh := make(chan error, 1)
	go func() {
		_, rerr := dev.ReadPacket()
		errCh <- rerr
	}()
	_ = dev.Close()
	_ = dev.Close() // idempotent
	if rerr := <-errCh; rerr == nil {
		t.Fatal("expected error after Close")
	}
	var _ context.Context
	var _ net.Conn
}
