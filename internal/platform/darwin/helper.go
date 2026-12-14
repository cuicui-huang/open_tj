//go:build darwin

package darwin

import (
	"bufio"
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"time"

	"open-tj.local/opentj/internal/protocol"
)

// Receipt reports helper startup and cleanup confirmation.
type Receipt struct {
	Ready     bool     `json:"ready,omitempty"`
	Interface string   `json:"interface,omitempty"`
	Error     string   `json:"error,omitempty"`
	Clean     bool     `json:"cleanup_confirmed"`
	Failures  []string `json:"network_restore_failures,omitempty"`
}

// BufferedConn keeps bytes read ahead during the helper's JSON handshake.
type BufferedConn struct {
	net.Conn
	Reader *bufio.Reader
}

func (c *BufferedConn) Read(p []byte) (int, error) { return c.Reader.Read(p) }

// ReadLine bounds handshake memory without discarding subsequent packet frames.
func ReadLine(r *bufio.Reader, limit int) ([]byte, error) {
	var line []byte
	for {
		part, err := r.ReadSlice('\n')
		if len(line)+len(part) > limit {
			return nil, fmt.Errorf("helper handshake exceeds %d bytes", limit)
		}
		line = append(line, part...)
		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil {
			return nil, err
		}
		if len(line) == 0 {
			return nil, io.ErrUnexpectedEOF
		}
		return line, nil
	}
}

// VerifyToken checks the helper handshake token in constant time.
func VerifyToken(got, want string) bool {
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

type helperTunnelDevice interface {
	ReadPacket() ([]byte, error)
	WritePacket([]byte) error
	Close() error
	Name() string
}

func helperPump(ctx context.Context, c net.Conn, r io.Reader, d helperTunnelDevice, verify func() error, beforeClose ...func()) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	errs := make(chan error, 3)
	var wg sync.WaitGroup
	run := func(fn func() error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case errs <- fn():
			case <-ctx.Done():
			}
		}()
	}
	run(func() error {
		for {
			_ = c.SetReadDeadline(time.Now().Add(15 * time.Second))
			p, err := protocol.ReadFrame(r)
			if err != nil {
				return err
			}
			if len(p) > 0 {
				if err = d.WritePacket(p); err != nil {
					return err
				}
			}
		}
	})
	run(func() error {
		for {
			p, err := d.ReadPacket()
			if err != nil {
				return err
			}
			_ = c.SetWriteDeadline(time.Now().Add(15 * time.Second))
			if err = protocol.WriteFrame(c, p); err != nil {
				return err
			}
		}
	})
	run(func() error {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-t.C:
				if err := verify(); err != nil {
					return err
				}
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
	_ = c.SetDeadline(time.Now())
	for _, cleanup := range beforeClose {
		cleanup()
	}
	_ = d.Close()
	_ = c.SetDeadline(time.Now())
	wg.Wait()
	_ = c.SetDeadline(time.Time{})
	return err
}

// RunHelper runs the privileged root helper on macOS and returns when it stops.
func RunHelper(ctx context.Context, endpoint, token, receiptPath string) error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("需要管理员授权")
	}
	c, err := net.Dial("unix", endpoint)
	if err != nil {
		writeReceipt(receiptPath, Receipt{Error: err.Error(), Clean: true})
		return err
	}
	defer c.Close()
	if _, err = fmt.Fprintln(c, token); err != nil {
		writeReceipt(receiptPath, Receipt{Error: err.Error(), Clean: true})
		return err
	}
	err = runHelper(ctx, c, receiptPath, "utun")
	if err == io.EOF {
		return nil
	}
	return err
}

func runHelper(ctx context.Context, c net.Conn, receiptPath, ifname string) (resultErr error) {
	_ = c.SetDeadline(time.Now().Add(15 * time.Second))
	r := bufio.NewReader(c)
	line, err := ReadLine(r, 65536)
	if err != nil {
		return err
	}
	var cfg NetworkConfig
	if err = json.Unmarshal(line, &cfg); err != nil {
		return err
	}
	_ = c.SetDeadline(time.Time{})
	device, err := CreateUTUN(ifname, protocol.MTU)
	if err != nil {
		writeReceipt(receiptPath, Receipt{Error: err.Error(), Clean: true})
		_ = json.NewEncoder(c).Encode(Receipt{Error: err.Error(), Clean: true})
		return err
	}
	defer device.Close()
	name := device.Name()
	network := Network{Run: SystemRun, Config: cfg}
	defer func() {
		failures := network.Cleanup()
		receipt := Receipt{Clean: len(failures) == 0, Failures: failures}
		if resultErr != nil {
			receipt.Error = resultErr.Error()
		}
		writeReceipt(receiptPath, receipt)
	}()
	if err = network.Configure(name); err != nil {
		_ = json.NewEncoder(c).Encode(Receipt{Error: err.Error()})
		return err
	}
	if err = json.NewEncoder(c).Encode(Receipt{Ready: true, Interface: name}); err != nil {
		return err
	}
	err = helperPump(ctx, c, r, device, network.Verify, func() {
		// Remove owned routes while their utun interface still exists.
		network.Routes.Rollback()
	})
	if err == io.EOF || err == context.Canceled {
		return nil
	}
	return err
}

func writeReceipt(path string, receipt Receipt) {
	if path == "" {
		return
	}
	data, _ := json.Marshal(receipt)
	_ = os.WriteFile(path, data, 0o644)
}
