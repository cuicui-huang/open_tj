// Package tunnel provides the shared bidirectional IPv4 data pump, heartbeat
// handling, and traffic metering used on both macOS and Android.
package tunnel

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"open-tj.local/opentj/internal/protocol"
)

// Device abstracts a platform tunnel endpoint (macOS helper IPC or Android TUN fd).
type Device interface {
	ReadPacket() ([]byte, error)
	WritePacket(packet []byte) error
	Close() error
	Name() string
}

// BridgeStats records packet and byte counters for an active tunnel session.
type BridgeStats struct {
	UploadBytes   atomic.Int64
	DownloadBytes atomic.Int64
	Sent          atomic.Int64
	Received      atomic.Int64
	Heartbeats    atomic.Int64
}

// TrafficSample is a 1-second traffic snapshot emitted to the UI.
type TrafficSample struct {
	UploadBPS     float64 `json:"upload_bps"`
	DownloadBPS   float64 `json:"download_bps"`
	UploadBytes   int64   `json:"upload_bytes"`
	DownloadBytes int64   `json:"download_bytes"`
}

// TrafficMeter computes upload/download rates between periodic samples.
type TrafficMeter struct {
	previous         time.Time
	upload, download int64
}

// NewTrafficMeter creates a meter anchored at now.
func NewTrafficMeter(now time.Time) *TrafficMeter {
	return &TrafficMeter{previous: now}
}

// Sample calculates the delta rates since the previous sample.
func (m *TrafficMeter) Sample(now time.Time, s *BridgeStats) TrafficSample {
	u, d := s.UploadBytes.Load(), s.DownloadBytes.Load()
	sample := TrafficSample{UploadBytes: u, DownloadBytes: d}
	seconds := now.Sub(m.previous).Seconds()
	if seconds > 0 {
		sample.UploadBPS = float64(max(0, u-m.upload)) / seconds
		sample.DownloadBPS = float64(max(0, d-m.download)) / seconds
	}
	m.previous = now
	m.upload = u
	m.download = d
	return sample
}

// Bridge runs independent readers and bounded writers between the gateway TLS
// stream and the platform tunnel device until ctx is cancelled or an error occurs.
func Bridge(ctx context.Context, gateway net.Conn, reader io.Reader, device Device, interval time.Duration, stats *BridgeStats) error {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	if stats == nil {
		stats = &BridgeStats{}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	out := make(chan []byte, 256)
	local := make(chan []byte, 256)
	errs := make(chan error, 5)
	var wg sync.WaitGroup

	send := func(ch chan []byte, p []byte) bool {
		select {
		case ch <- p:
			return true
		case <-ctx.Done():
			return false
		}
	}
	run := func(fn func() error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := fn()
			select {
			case errs <- err:
			case <-ctx.Done():
			}
		}()
	}

	// Gateway writer.
	run(func() error {
		for {
			select {
			case p := <-out:
				_ = gateway.SetWriteDeadline(time.Now().Add(30 * time.Second))
				if err := protocol.WriteAll(gateway, p); err != nil {
					return err
				}
				stats.Sent.Add(1)
				if len(p) >= 20 && p[9] != 255 {
					stats.UploadBytes.Add(int64(len(p)))
				}
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	})

	// Local TUN device writer.
	run(func() error {
		for {
			select {
			case p := <-local:
				if err := device.WritePacket(p); err != nil {
					return err
				}
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	})

	// Gateway reader.
	run(func() error {
		lastReply := time.Time{}
		for {
			_ = gateway.SetReadDeadline(time.Now().Add(4*interval + 10*time.Second))
			p, err := protocol.ReadPacket(reader)
			if err != nil {
				return err
			}
			stats.Received.Add(1)
			if p[9] != 255 {
				stats.DownloadBytes.Add(int64(len(p)))
			}
			if p[9] == 255 {
				cmd := binary.BigEndian.Uint16(p[12:])
				switch cmd {
				case 1:
					stats.Heartbeats.Add(1)
					if time.Since(lastReply) >= interval/2 {
						lastReply = time.Now()
						if !send(out, protocol.ATP(1, 0)) {
							return ctx.Err()
						}
					}
				case 2:
					return &protocol.GatewayClosedError{Reason: binary.BigEndian.Uint32(p[16:])}
				case 4:
					if !send(out, protocol.ATP(5, 0)) {
						return ctx.Err()
					}
				}
			} else if !send(local, p) {
				return ctx.Err()
			}
		}
	})

	// Local TUN device reader.
	run(func() error {
		for {
			p, err := device.ReadPacket()
			if err != nil {
				return err
			}
			if len(p) == 0 {
				continue
			}
			// Drop IPv6 packets locally if any leak onto the interface.
			if p[0]>>4 == 6 {
				continue
			}
			if !send(out, p) {
				return ctx.Err()
			}
		}
	})

	// Periodic gateway keepalive ticker.
	run(func() error {
		ping := time.NewTicker(interval)
		defer ping.Stop()
		for {
			select {
			case <-ping.C:
				if !send(out, protocol.ATP(1, 0)) {
					return ctx.Err()
				}
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	})

	var err error
	select {
	case err = <-errs:
	case <-ctx.Done():
		err = ctx.Err()
	}
	cancel()
	_ = gateway.Close()
	_ = device.Close()
	wg.Wait()
	return err
}
