package raw

import (
	"encoding/binary"
	"errors"
	"math"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestFixedRoundTrip(t *testing.T) {
	tests := []struct {
		in   float32
		bits uint32
	}{
		{0, 0},
		{1, 0x100},
		{1.5, 0x180},
		{-1, 0xffffff00},
		{-0.5, 0xffffff80},
		{-12.25, uint32(0xffffff00 - 12*256 + 0xc0)},
		{-8388608, 0x80000000}, // most negative wl_fixed
	}
	c := &Connection{}
	for _, tt := range tests {
		b := c.MarshalFixed(nil, tt.in)
		if got := binary.NativeEndian.Uint32(b); got != tt.bits {
			t.Errorf("MarshalFixed(%v) = %#x, want %#x", tt.in, got, tt.bits)
		}
		v, rest, err := c.UnmarshalFixed(b)
		if err != nil || len(rest) != 0 {
			t.Fatalf("UnmarshalFixed(%#x): rest %v, err %v", tt.bits, rest, err)
		}
		if v != tt.in {
			t.Errorf("UnmarshalFixed(%#x) = %v, want %v", tt.bits, v, tt.in)
		}
	}
}

func TestMarshalFixedClamps(t *testing.T) {
	tests := []struct {
		in   float32
		want uint32
	}{
		{1e12, math.MaxInt32},
		{-1e12, 0x80000000},
		{float32(math.Inf(1)), math.MaxInt32},
		{float32(math.Inf(-1)), 0x80000000},
		{float32(math.NaN()), 0},
	}
	c := &Connection{}
	for _, tt := range tests {
		if got := binary.NativeEndian.Uint32(c.MarshalFixed(nil, tt.in)); got != tt.want {
			t.Errorf("MarshalFixed(%v) = %#x, want %#x", tt.in, got, tt.want)
		}
	}
}

// pair returns a Connection on one end of a socket pair, its wl_display
// object, and the other end.
func pair(t *testing.T) (*Connection, *Object, *net.UnixConn) {
	t.Helper()
	sp, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	conns := make([]*net.UnixConn, 2)
	for i, fd := range sp {
		f := os.NewFile(uintptr(fd), "socket")
		nc, err := net.FileConn(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		conns[i] = nc.(*net.UnixConn)
	}
	c, err := NewConnection(conns[0])
	if err != nil {
		t.Fatal(err)
	}
	iface := &Interface{
		Name:      "wl_display",
		Requests:  []string{"req"},
		Events:    []string{"ev"},
		EventsFDs: []int{0},
		UnmarshalEvent: func(*Object, uint16, []byte, []int) (HandleEventFunc, error) {
			return nil, nil
		},
	}
	dpy := c.Init(func(name string) *Interface {
		if name == iface.Name {
			return iface
		}
		return nil
	})
	t.Cleanup(func() {
		c.Close()
		conns[1].Close()
	})
	return c, dpy, conns[1]
}

// TestSendRequestClosesFDs checks that every fd handed to SendRequest is
// closed once the request is buffered, and that the peer receives them.
func TestSendRequestClosesFDs(t *testing.T) {
	c, dpy, peer := pair(t)

	var readers []*os.File
	var passed []int
	for range 3 {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { r.Close() })
		fd, err := unix.Dup(int(w.Fd()))
		w.Close()
		if err != nil {
			t.Fatal(err)
		}
		readers = append(readers, r)
		passed = append(passed, fd)
	}

	c.SendRequest(dpy, 0, func() ([]byte, []int) {
		return make([]byte, 4), passed
	})
	if err := c.Flush(); err != nil {
		t.Fatal(err)
	}

	buf := make([]byte, 64)
	oob := make([]byte, unix.CmsgSpace(4*len(passed)))
	n, oobn, _, _, err := peer.ReadMsgUnix(buf, oob)
	if err != nil {
		t.Fatal(err)
	}
	if n != 12 {
		t.Errorf("peer read %d bytes, want 12", n)
	}
	msgs, err := unix.ParseSocketControlMessage(oob[:oobn])
	if err != nil || len(msgs) != 1 {
		t.Fatalf("control messages %v, err %v", msgs, err)
	}
	got, err := unix.ParseUnixRights(&msgs[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(passed) {
		t.Fatalf("peer got %d fds, want %d", len(got), len(passed))
	}
	for _, fd := range got {
		unix.Close(fd)
	}

	// With the peer's copies closed, each pipe reads EOF only if wlcl closed
	// both the passed fd and its duplicate.
	for i, r := range readers {
		r.SetReadDeadline(time.Now().Add(time.Second))
		if _, err := r.Read(buf); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
			t.Errorf("pipe %d: read error %v, want EOF (write end leaked)", i, err)
		}
	}
}

// TestRunRejectsBadSize checks that a message whose header claims a size
// below the 8-byte header, or beyond the read window, closes the connection
// instead of panicking or spinning.
func TestRunRejectsBadSize(t *testing.T) {
	for _, size := range []uint32{0, 4, 7, nMaxBytes + 4} {
		c, _, peer := pair(t)
		msg := make([]byte, 8)
		binary.NativeEndian.PutUint32(msg[0:4], 1)
		binary.NativeEndian.PutUint32(msg[4:8], size<<16)
		if _, err := peer.Write(msg); err != nil {
			t.Fatal(err)
		}
		select {
		case <-c.done:
		case <-time.After(2 * time.Second):
			t.Fatalf("size %d: connection still open", size)
		}
		if err := c.Err(); err == nil || !strings.Contains(err.Error(), "invalid message size") {
			t.Errorf("size %d: Err() = %v, want invalid message size", size, err)
		}
	}
}
