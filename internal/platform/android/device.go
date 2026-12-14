package android

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"sync"

	"golang.org/x/sys/unix"
)

// FDDevice wraps an Android VpnService TUN file descriptor owned exclusively by Go.
type FDDevice struct {
	file      *os.File
	name      string
	mtu       int
	closeOnce sync.Once
}

// NewFDDevice adopts fd (closing it on failure) and configures non-blocking I/O
// so Go's runtime poller can unblock ReadPacket immediately on Close.
func NewFDDevice(fd int, name string, mtu int) (*FDDevice, error) {
	if fd < 0 {
		return nil, fmt.Errorf("android tun: invalid file descriptor %d", fd)
	}
	if name == "" {
		name = "tun0"
	}
	if mtu <= 0 {
		mtu = 1280
	}
	unix.CloseOnExec(fd)
	if err := unix.SetNonblock(fd, true); err != nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("android tun nonblock: %w", err)
	}
	file := os.NewFile(uintptr(fd), name)
	if file == nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("android tun os.NewFile failed")
	}
	return &FDDevice{file: file, name: name, mtu: mtu}, nil
}

// Name returns the Android tunnel interface label.
func (d *FDDevice) Name() string { return d.name }

// ReadPacket reads a single raw IPv4 packet from the Android TUN fd, ignoring IPv6 frames.
func (d *FDDevice) ReadPacket() ([]byte, error) {
	buf := make([]byte, max(65536, d.mtu+1024))
	for {
		n, err := d.file.Read(buf)
		if err != nil {
			return nil, err
		}
		if n < 20 {
			continue
		}
		version := buf[0] >> 4
		if version == 6 {
			continue
		}
		if version != 4 {
			continue
		}
		ihl := int(buf[0]&0x0f) * 4
		totalLen := int(binary.BigEndian.Uint16(buf[2:4]))
		if ihl < 20 || totalLen < ihl || totalLen > n {
			continue
		}
		pkt := make([]byte, totalLen)
		copy(pkt, buf[:totalLen])
		return pkt, nil
	}
}

// WritePacket writes a single raw IPv4 packet to the Android TUN fd.
func (d *FDDevice) WritePacket(pkt []byte) error {
	if len(pkt) == 0 {
		return nil
	}
	for len(pkt) > 0 {
		n, err := d.file.Write(pkt)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		pkt = pkt[n:]
	}
	return nil
}

// Close closes the owned Android TUN file descriptor once.
func (d *FDDevice) Close() error {
	var err error
	d.closeOnce.Do(func() {
		err = d.file.Close()
	})
	return err
}
