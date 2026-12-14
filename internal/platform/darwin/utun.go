//go:build darwin

package darwin

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"

	"golang.org/x/sys/unix"
)

const (
	sysProtoControl = 2
	utunOptIfname   = 2
	utunControlName = "com.apple.net.utun_control"
	utunHeaderSize  = 4
)

// UTUNDevice wraps a macOS kernel utun socket opened directly via x/sys/unix,
// eliminating any dependency on WireGuard or Wintun.
type UTUNDevice struct {
	file   *os.File
	name   string
	mtu    int
	once   sync.Once
	closed chan struct{}
}

// CreateUTUN allocates a new kernel utun device (e.g., "utun" picks the next
// available unit) with the requested MTU.
func CreateUTUN(ifname string, mtu int) (*UTUNDevice, error) {
	if ifname != "" && ifname != "utun" {
		return nil, fmt.Errorf("darwin utun: unsupported interface name %q", ifname)
	}
	if mtu <= 0 {
		mtu = 1280
	}
	fd, err := unix.Socket(unix.AF_SYSTEM, unix.SOCK_DGRAM, sysProtoControl)
	if err != nil {
		return nil, fmt.Errorf("utun socket: %w", err)
	}
	unix.CloseOnExec(fd)

	var info unix.CtlInfo
	copy(info.Name[:], utunControlName)
	if err := unix.IoctlCtlInfo(fd, &info); err != nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("utun ctl_info: %w", err)
	}
	if err := unix.Connect(fd, &unix.SockaddrCtl{ID: info.Id, Unit: 0}); err != nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("utun connect: %w", err)
	}
	rawName, err := unix.GetsockoptString(fd, sysProtoControl, utunOptIfname)
	if err != nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("utun ifname: %w", err)
	}
	name := strings.TrimRight(rawName, "\x00")
	if err := unix.SetNonblock(fd, true); err != nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("utun nonblock: %w", err)
	}
	file := os.NewFile(uintptr(fd), name)
	if file == nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("utun os.NewFile failed")
	}
	return &UTUNDevice{
		file:   file,
		name:   name,
		mtu:    mtu,
		closed: make(chan struct{}),
	}, nil
}

// Name returns the kernel-assigned utun interface name (e.g., "utun4").
func (d *UTUNDevice) Name() string { return d.name }

// MTU returns the configured interface MTU.
func (d *UTUNDevice) MTU() int { return d.mtu }

// ReadPacket reads a single IP packet, stripping the 4-byte Darwin AF header.
func (d *UTUNDevice) ReadPacket() ([]byte, error) {
	return readUTUNPacket(d.file, d.mtu)
}

// WritePacket writes a single IP packet, prepending the 4-byte Darwin AF header.
func (d *UTUNDevice) WritePacket(pkt []byte) error {
	return writeUTUNPacket(d.file, pkt)
}

// Close closes the underlying utun file descriptor.
func (d *UTUNDevice) Close() error {
	var err error
	d.once.Do(func() {
		close(d.closed)
		err = d.file.Close()
	})
	return err
}

func readUTUNPacket(r io.Reader, mtu int) ([]byte, error) {
	bufSize := max(65540, utunHeaderSize+mtu+1024)
	buf := make([]byte, bufSize)
	for {
		n, err := r.Read(buf)
		if err != nil {
			return nil, err
		}
		if n <= utunHeaderSize {
			continue
		}
		af := binary.BigEndian.Uint32(buf[:utunHeaderSize])
		if af != unix.AF_INET && af != unix.AF_INET6 {
			continue
		}
		pkt := make([]byte, n-utunHeaderSize)
		copy(pkt, buf[utunHeaderSize:n])
		return pkt, nil
	}
}

func writeUTUNPacket(w io.Writer, pkt []byte) error {
	if len(pkt) == 0 {
		return nil
	}
	var af uint32
	switch pkt[0] >> 4 {
	case 4:
		af = unix.AF_INET
	case 6:
		af = unix.AF_INET6
	default:
		return fmt.Errorf("unknown IP version %d", pkt[0]>>4)
	}
	frame := make([]byte, utunHeaderSize+len(pkt))
	binary.BigEndian.PutUint32(frame[:utunHeaderSize], af)
	copy(frame[utunHeaderSize:], pkt)
	_, err := w.Write(frame)
	return err
}
