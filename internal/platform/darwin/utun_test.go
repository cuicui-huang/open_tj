//go:build darwin

package darwin

import (
	"bytes"
	"encoding/binary"
	"testing"

	"golang.org/x/sys/unix"
)

func TestUTUNPacketFraming(t *testing.T) {
	pkt := make([]byte, 20)
	pkt[0] = 0x45
	pkt[9] = 6
	binary.BigEndian.PutUint16(pkt[2:], 20)

	var buf bytes.Buffer
	if err := writeUTUNPacket(&buf, pkt); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	if len(raw) != 24 || binary.BigEndian.Uint32(raw[:4]) != unix.AF_INET {
		t.Fatalf("unexpected utun frame: %x", raw)
	}
	got, err := readUTUNPacket(&buf, 1280)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, pkt) {
		t.Fatalf("roundtrip mismatch")
	}
}

func TestUTUNWriteRejectsInvalidIPVersion(t *testing.T) {
	var buf bytes.Buffer
	if err := writeUTUNPacket(&buf, []byte{0x30, 0x00}); err == nil {
		t.Fatal("expected error for invalid IP version")
	}
}
