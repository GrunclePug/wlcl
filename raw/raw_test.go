package raw

import (
	"bytes"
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

// TestUnmarshalCopies checks that arrays and strings don't change when the
// buffer they were read from is overwritten.
func TestUnmarshalCopies(t *testing.T) {
	c := &Connection{}
	for _, want := range []string{"", "a", "four", "seven b"} {
		buf := c.MarshalArray(nil, []byte(want))
		buf = c.MarshalString(buf, want)
		buf = c.MarshalNullString(buf, NullString{String: want, Valid: true})

		array, rest, err := c.UnmarshalArray(buf)
		if err != nil {
			t.Fatal(err)
		}
		str, rest, err := c.UnmarshalString(rest)
		if err != nil {
			t.Fatal(err)
		}
		null, rest, err := c.UnmarshalNullString(rest)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.UnmarshalEnd(rest); err != nil {
			t.Fatal(err)
		}

		for i := range buf {
			buf[i] = 0xff
		}
		if !bytes.Equal(array, []byte(want)) {
			t.Errorf("array is %q after the buffer changed, want %q", array, want)
		}
		if str != want {
			t.Errorf("string is %q after the buffer changed, want %q", str, want)
		}
		if null.String != want {
			t.Errorf("nullable string is %q after the buffer changed, want %q", null.String, want)
		}
	}
}

// pair returns a Connection on one end of a socket pair, its wl_display
// object, and the other end.
func pair(t *testing.T) (*Connection, *Object, *net.UnixConn) {
	t.Helper()
	return pairWith(t, func(*Object, uint16, []byte, []int) (HandleEventFunc, error) {
		return nil, nil
	})
}

// pairWith is pair with unmarshal as the display's event unmarshaller.
func pairWith(t *testing.T, unmarshal UnmarshalEventFunc) (*Connection, *Object, *net.UnixConn) {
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
		Name:           "wl_display",
		Requests:       []string{"req"},
		Events:         []string{"ev"},
		EventsFDs:      []int{0},
		UnmarshalEvent: unmarshal,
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

// pipeFDs returns n pipe write ends as raw fds for a request, and their read
// ends.
func pipeFDs(t *testing.T, n int) ([]int, []*os.File) {
	t.Helper()
	var fds []int
	var readers []*os.File
	for range n {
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
		fds = append(fds, fd)
		readers = append(readers, r)
	}
	return fds, readers
}

// expectClosed checks that every write end of the pipes is closed: a read
// gives EOF rather than blocking.
func expectClosed(t *testing.T, readers []*os.File) {
	t.Helper()
	var buf [1]byte
	for i, r := range readers {
		r.SetReadDeadline(time.Now().Add(time.Second))
		if _, err := r.Read(buf[:]); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
			t.Errorf("pipe %d: read error %v, want EOF (write end leaked)", i, err)
		}
	}
}

// TestSendRequestFailureClosesFDs checks the error paths: a request that is
// too big, an fd that can't be duplicated, and a flush that fails.
func TestSendRequestFailureClosesFDs(t *testing.T) {
	t.Run("too big", func(t *testing.T) {
		c, dpy, _ := pair(t)
		fds, readers := pipeFDs(t, 2)
		func() {
			defer func() {
				if recover() == nil {
					t.Error("no panic for a request over the buffer size")
				}
			}()
			c.SendRequest(dpy, 0, func() ([]byte, []int) {
				return make([]byte, nMaxBytes), fds
			})
		}()
		expectClosed(t, readers)
	})

	t.Run("dup fails", func(t *testing.T) {
		c, dpy, _ := pair(t)
		fds, readers := pipeFDs(t, 1)
		// The first fd is duplicated into the write buffer; the second is not
		// open, so its dup fails and the connection closes.
		c.SendRequest(dpy, 0, func() ([]byte, []int) {
			return make([]byte, 4), append(fds, 1<<20)
		})
		if c.Err() == nil {
			t.Fatal("connection still open after a failed dup")
		}
		expectClosed(t, readers)
	})

	t.Run("flush fails", func(t *testing.T) {
		c, dpy, peer := pair(t)
		first, readers := pipeFDs(t, 1)
		c.SendRequest(dpy, 0, func() ([]byte, []int) { return make([]byte, 4), first })
		peer.Close()
		select {
		case <-c.done:
		case <-time.After(2 * time.Second):
			t.Fatal("connection still open after the peer closed")
		}
		// This one doesn't fit behind the first, so it flushes, which fails.
		second, more := pipeFDs(t, 1)
		c.SendRequest(dpy, 0, func() ([]byte, []int) { return make([]byte, nMaxBytes-16), second })
		expectClosed(t, append(readers, more...))
	})

	t.Run("same fd twice", func(t *testing.T) {
		c, dpy, peer := pair(t)
		fds, readers := pipeFDs(t, 1)
		// A repeated fd goes out once per argument and is closed once.
		c.SendRequest(dpy, 0, func() ([]byte, []int) { return make([]byte, 4), []int{fds[0], fds[0]} })
		if err := c.Flush(); err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, 64)
		oob := make([]byte, unix.CmsgSpace(8))
		if _, oobn, _, _, err := peer.ReadMsgUnix(buf, oob); err != nil {
			t.Fatal(err)
		} else if msgs, err := unix.ParseSocketControlMessage(oob[:oobn]); err == nil && len(msgs) == 1 {
			if got, err := unix.ParseUnixRights(&msgs[0]); err == nil {
				if len(got) != 2 {
					t.Errorf("peer got %d fds, want 2", len(got))
				}
				for _, fd := range got {
					unix.Close(fd)
				}
			}
		}
		expectClosed(t, readers)
	})
}

// TestRunLargeEvent checks that an event bigger than one read, up to the
// largest size the header can hold, arrives whole when it comes in pieces.
func TestRunLargeEvent(t *testing.T) {
	for _, size := range []int{nMaxBytes + 8, 3*nMaxBytes + 100, nMaxMessage - 3} {
		got := make(chan int, 1)
		_, _, peer := pairWith(t, func(_ *Object, _ uint16, args []byte, _ []int) (HandleEventFunc, error) {
			got <- len(args)
			return nil, nil
		})
		msg := make([]byte, size)
		binary.NativeEndian.PutUint32(msg[0:4], 1)
		binary.NativeEndian.PutUint32(msg[4:8], uint32(size)<<16)
		for chunk := msg; len(chunk) > 0; {
			n := min(len(chunk), 1000)
			if _, err := peer.Write(chunk[:n]); err != nil {
				t.Fatal(err)
			}
			chunk = chunk[n:]
			time.Sleep(time.Millisecond)
		}
		select {
		case n := <-got:
			if n != size-8 {
				t.Errorf("size %d: event has %d bytes of arguments, want %d", size, n, size-8)
			}
		case <-time.After(2 * time.Second):
			t.Errorf("size %d: event never arrived", size)
		}
	}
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
// below the 8-byte header closes the connection instead of panicking or
// spinning.
func TestRunRejectsBadSize(t *testing.T) {
	for _, size := range []uint32{0, 4, 7} {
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
