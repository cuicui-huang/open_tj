package tunnel

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"open-tj.local/opentj/internal/protocol"
)

type memDevice struct {
	incoming, outgoing chan []byte
	closed             chan struct{}
	once               sync.Once
}

func newMemDevice() *memDevice {
	return &memDevice{
		incoming: make(chan []byte, 256),
		outgoing: make(chan []byte, 256),
		closed:   make(chan struct{}),
	}
}

func (d *memDevice) ReadPacket() ([]byte, error) {
	select {
	case p := <-d.outgoing:
		return p, nil
	case <-d.closed:
		return nil, io.EOF
	}
}

func (d *memDevice) WritePacket(p []byte) error {
	cp := append([]byte(nil), p...)
	select {
	case d.incoming <- cp:
		return nil
	case <-d.closed:
		return io.EOF
	}
}

func (d *memDevice) Close() error {
	d.once.Do(func() { close(d.closed) })
	return nil
}

func (d *memDevice) Name() string { return "mem0" }

func testPacket(i int) []byte {
	p := make([]byte, 1280)
	p[0] = 0x45
	p[9] = 6
	binary.BigEndian.PutUint16(p[2:], uint16(len(p)))
	binary.BigEndian.PutUint32(p[20:], uint32(i))
	return p
}

func TestTrafficMeter(t *testing.T) {
	start := time.Unix(100, 0)
	m := NewTrafficMeter(start)
	var s BridgeStats
	s.UploadBytes.Store(2048)
	s.DownloadBytes.Store(4096)
	got := m.Sample(start.Add(2*time.Second), &s)
	if got.UploadBPS != 1024 || got.DownloadBPS != 2048 {
		t.Fatalf("unexpected sample: %+v", got)
	}
	if got.UploadBytes != 2048 || got.DownloadBytes != 4096 {
		t.Fatalf("unexpected totals: %+v", got)
	}
}

func TestBridgeIdleKeepaliveNoEchoStorm(t *testing.T) {
	a, b := net.Pipe()
	d := newMemDevice()
	ctx, cancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
	defer cancel()
	defer b.Close()

	done := make(chan error, 1)
	stats := &BridgeStats{}
	go func() { done <- Bridge(ctx, a, a, d, 100*time.Millisecond, stats) }()
	go func() {
		for {
			p, err := protocol.ReadPacket(b)
			if err != nil {
				return
			}
			if p[9] == 255 {
				if protocol.WriteAll(b, p) != nil {
					return
				}
			}
		}
	}()
	<-done
	if n := stats.Heartbeats.Load(); n == 0 || n > 15 {
		t.Fatalf("heartbeat echo count %d", n)
	}
}

func TestBridgeConcurrentSaturatedTraffic(t *testing.T) {
	a, b := net.Pipe()
	d := newMemDevice()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	stats := &BridgeStats{}
	done := make(chan error, 1)
	go func() { done <- Bridge(ctx, a, a, d, 100*time.Millisecond, stats) }()

	const count = 2048
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	worker := func(fn func() error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- fn()
		}()
	}
	worker(func() error {
		for i := 0; i < count; i++ {
			select {
			case d.outgoing <- testPacket(i):
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		return nil
	})
	worker(func() error {
		for i := 0; i < count; i++ {
			if err := protocol.WriteAll(b, testPacket(i)); err != nil {
				return err
			}
		}
		return nil
	})
	worker(func() error {
		for i := 0; i < count; {
			p, err := protocol.ReadPacket(b)
			if err != nil {
				return err
			}
			if p[9] == 255 {
				continue
			}
			if binary.BigEndian.Uint32(p[20:]) != uint32(i) {
				return fmt.Errorf("upstream corruption at %d", i)
			}
			i++
		}
		return nil
	})
	worker(func() error {
		for i := 0; i < count; {
			select {
			case p := <-d.incoming:
				if binary.BigEndian.Uint32(p[20:]) != uint32(i) {
					return fmt.Errorf("downstream corruption at %d", i)
				}
				i++
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		return nil
	})
	wg.Wait()
	for i := 0; i < 4; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	cancel()
	_ = b.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("shutdown hung")
	}
}

func TestBridgeDropsIPv6Packets(t *testing.T) {
	a, b := net.Pipe()
	d := newMemDevice()
	defer b.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Bridge(ctx, a, a, d, time.Hour, &BridgeStats{}) }()

	v6 := make([]byte, 40)
	v6[0] = 0x60
	d.outgoing <- v6
	v4 := testPacket(99)
	d.outgoing <- v4

	_ = b.SetReadDeadline(time.Now().Add(time.Second))
	got, err := protocol.ReadPacket(b)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, v4) {
		t.Fatalf("expected IPv4 packet after dropping IPv6")
	}
	cancel()
	<-done
}

func TestBridgeGatewayKillReason(t *testing.T) {
	a, b := net.Pipe()
	d := newMemDevice()
	defer b.Close()

	done := make(chan error, 1)
	go func() { done <- Bridge(context.Background(), a, bufio.NewReader(a), d, time.Hour, &BridgeStats{}) }()
	_ = protocol.WriteAll(b, protocol.ATP(2, 1))
	select {
	case err := <-done:
		var closed *protocol.GatewayClosedError
		if !errors.As(err, &closed) || closed.Reason != 1 {
			t.Fatalf("expected GatewayClosedError(1), got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("kill ignored")
	}
}
