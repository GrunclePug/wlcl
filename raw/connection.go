package raw

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"strings"
	"sync"
	"sync/atomic"

	"golang.org/x/sys/unix"
)

const (
	nMaxBytes = 4096
	nMaxFDs   = 28

	// nMaxMessage is the largest message the wire format can describe: its
	// size is a 16-bit field.
	nMaxMessage = 1<<16 - 1
)

const waylandDebugEnv = "WAYLAND_DEBUG"

//nolint:revive // Documented in wlcl
var ErrClosed = errors.New("connection closed")

//nolint:revive // Documented in wlcl
type DebugLoggerFunc = func(msg string)

//nolint:revive // Documented in wlcl
type Connection struct {
	unix   *net.UnixConn
	ifaces Interfaces

	handleEventFuncs chan HandleEventFunc
	dispatchMu       sync.RWMutex

	done chan struct{}

	// Protects objects, writeBuf, and debug data
	mu sync.Mutex

	clientObjects []*Object
	serverObjects []*Object

	writeBuf writeBuf

	debugLoggerFn DebugLoggerFunc
	debug         bool
	debugSb       strings.Builder
	debugCont     bool

	err   error
	errMu sync.RWMutex

	userClosed atomic.Bool
}

// NewConnection creates a new Wayland connection.
func NewConnection(netConn net.Conn) (*Connection, error) {
	unix, ok := netConn.(*net.UnixConn)
	if !ok {
		return nil, fmt.Errorf("expected *net.UnixConn, got %T", unix)
	}

	debug := os.Getenv(waylandDebugEnv)

	c := &Connection{
		unix:             unix,
		ifaces:           nil,
		handleEventFuncs: make(chan HandleEventFunc),
		dispatchMu:       sync.RWMutex{},
		done:             make(chan struct{}),
		mu:               sync.Mutex{},
		clientObjects:    nil,
		serverObjects:    nil,
		writeBuf:         writeBuf{},
		debugLoggerFn:    defaultDebugLoggerFn,
		debug:            debug == "1" || debug == "client",
		debugSb:          strings.Builder{},
		debugCont:        false,
		err:              nil,
		errMu:            sync.RWMutex{},
		userClosed:       atomic.Bool{},
	}

	go c.run()

	return c, nil
}

//nolint:revive // Documented in wlcl
func (c *Connection) Init(ifaces Interfaces) *Object {
	c.mu.Lock()
	defer c.mu.Unlock()

	if len(c.clientObjects) > 0 {
		panic("wlcl: tried to init an already initialized connection")
	}

	iface := ifaces("wl_display")
	if iface == nil {
		panic("wlcl: tried to init a connection without wl_display interface")
	}

	c.ifaces = ifaces

	dpy := c.createObject(iface, 1)
	dpy.SetUserData(display{
		conn: c,
	})
	return dpy
}

//nolint:revive // Documented in wlcl
func (c *Connection) Dispatch(ctx context.Context) error {
	if err := c.Flush(); err != nil {
		return err
	}

	select {
	case <-ctx.Done():
		//nolint:wrapcheck // It's fine
		return ctx.Err()
	case <-c.done:
		return c.Err()
	case fn := <-c.handleEventFuncs:
		c.dispatchMu.RLock()
		defer c.dispatchMu.RUnlock()

		fn(ctx)
		return c.Err()
	}
}

//nolint:revive // Documented in wlcl
func (c *Connection) Flush() error {
	if err := c.Err(); err != nil {
		return err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.flushWriteBufLocked() {
		return c.Err()
	}

	return nil
}

//nolint:revive // Documented in wlcl
func (c *Connection) DoSync(fn func()) {
	c.dispatchMu.Lock()
	defer c.dispatchMu.Unlock()
	fn()
}

//nolint:revive // Documented in wlcl
func (c *Connection) Err() error {
	c.errMu.RLock()
	defer c.errMu.RUnlock()

	return c.err
}

//nolint:revive // Documented in wlcl
func (c *Connection) Close() error {
	c.mu.Lock()
	c.writeBuf.clear()
	c.mu.Unlock()

	if c.userClosed.CompareAndSwap(false, true) {
		return c.closeWithError(ErrClosed)
	}
	return ErrClosed
}

//nolint:revive // Documented in wlcl
func (c *Connection) SetDebugLoggerFunc(fn DebugLoggerFunc) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if fn != nil {
		c.debugLoggerFn = fn
	} else {
		c.debugLoggerFn = defaultDebugLoggerFn
	}
}

// SendRequest sends a request with marshalled arguments and file descriptors
// returned by fn.
func (c *Connection) SendRequest(o *Object, op uint16, fn func() (args []byte, fds []int)) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if o.destroyed {
		panic("wlcl: tried to send a request with a destroyed object")
	}

	iface := o.iface
	c.debugLogf("%s#%d.%s(", iface.Name, o.id, iface.Requests[op])

	args, fds := fn()

	// The request owns fds from here on: the write buffer holds duplicates, so
	// the originals are closed on every return path, including errors.
	defer closeDistinctFDs(fds)

	c.debugLogf(")")
	c.debugFlush()

	size := len(args) + 8

	b := &c.writeBuf

	if size > len(b.bytes) || len(fds) > len(b.fds) {
		// Not an error to make debugging easier
		panic(fmt.Sprintf("wlcl: tried to send a too big request (%d/%d bytes, %d/%d fds)",
			size, len(b.bytes), len(fds), len(b.fds)))
	} else if size+b.nBytes > len(b.bytes) || len(fds)+b.nFDs > len(b.fds) {
		if !c.flushWriteBufLocked() {
			return
		}
	}

	bufBytes := b.bytes[b.nBytes:]
	binary.NativeEndian.PutUint32(bufBytes[0:4], o.id)
	binary.NativeEndian.PutUint32(bufBytes[4:8], uint32((len(args)+8)<<16)|uint32(op))
	b.nBytes += 8 + copy(bufBytes[8:], args)

	for _, fd := range fds {
		fd, err := unix.FcntlInt(uintptr(fd), unix.F_DUPFD_CLOEXEC, 0)
		if err != nil {
			// The connection is done for; don't keep what is queued.
			b.clear()
			c.closeWithError(fmt.Errorf("dup: %v", err))
			return
		}

		b.fds[b.nFDs] = fd
		b.nFDs++
	}
}

func (c *Connection) run() {
	var (
		startBytes, endBytes int // Invariant: endBytes < nMaxMessage after a slide
		startFDs, endFDs     int // Invariant: endFDs - startFDs <= nMaxFDs

		// Avoid ring buffer misery by using sliding windows and a bit more
		// memory. After a slide the window holds at most one incomplete
		// message, so it has room for the largest one plus a full read.
		bytes [nMaxMessage + nMaxBytes]byte
		fds   [nMaxFDs * 2]int

		control [128]byte
	)

	defer func() {
		closeFDs(fds[startFDs:endFDs])
	}()

	for {
		nBytes, nControl, _, _, err := c.unix.ReadMsgUnix(bytes[endBytes:][:nMaxBytes], control[:])
		if err != nil {
			c.closeWithError(fmt.Errorf("net.UnixConn.ReadMsgUnix: %w", err))
			return
		}
		endBytes += nBytes

		if nControl > 0 {
			ctrl, err := unix.ParseSocketControlMessage(control[:nControl])
			if err != nil {
				c.closeWithError(fmt.Errorf("unix.ParseSocketControlMessage: %w", err))
				return
			}

			for _, msg := range ctrl {
				rights, err := unix.ParseUnixRights(&msg)
				if err != nil {
					c.closeWithError(fmt.Errorf("unix.ParseUnixRights: %w", err))
					return
				}

				if copy(fds[endFDs:], rights) < len(rights) {
					panic("wlcl: the compositor has sent way too many file descriptors?")
				}
				endFDs += len(rights)
			}
		}

		for endBytes-startBytes >= 8 {
			bytes, fds := bytes[startBytes:endBytes], fds[startFDs:endFDs]

			opAndSize := binary.NativeEndian.Uint32(bytes[4:8])
			op, size := uint16(opAndSize&0xffff), int(opAndSize>>16)

			// A message is at least its 8-byte header; a smaller size would
			// panic below, or never advance at 0.
			if size < 8 {
				c.closeWithError(fmt.Errorf("invalid message size %d", size))
				return
			}

			if len(bytes) < size {
				break
			}

			id := binary.NativeEndian.Uint32(bytes[0:4])

			handleEventFn, nFDs, err := c.processEvent(id, op, bytes[:size], fds)
			if err != nil {
				c.closeWithError(err)
				return
			}

			if handleEventFn != nil {
				select {
				case c.handleEventFuncs <- handleEventFn:
				case <-c.done:
					return
				}
			} else {
				// No user data; just close the consumed file descriptors
				closeFDs(fds[:nFDs])
			}

			startBytes += size
			startFDs += nFDs
		}

		// Move the sliding windows
		startBytes, endBytes = 0, copy(bytes[:], bytes[startBytes:endBytes])
		startFDs, endFDs = 0, copy(fds[:], fds[startFDs:endFDs])
	}
}

// processEvent returns a function that calls the user handler and the number of
// consumed file descriptors.
func (c *Connection) processEvent(id uint32, op uint16, data []byte, fds []int) (HandleEventFunc, int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	o := c.getObject(id)
	if o == nil || o.destroyed {
		status := "unknown"
		nFDs := 0

		if o != nil {
			status = "zombie"
			nFDs = o.iface.EventsFDs[op]
		}

		c.debugLogf("discarded [%s]#%d.[event %d] (%d fd, %d byte)", status, id, op, nFDs, len(data))
		c.debugFlush()

		return nil, nFDs, nil
	}

	iface := o.iface
	nFDs := iface.EventsFDs[op]

	c.debugLogf("-> %s#%d.%s(", iface.Name, o.id, iface.Events[op])

	fn, err := iface.UnmarshalEvent(o, op, data[8:], fds)
	if err != nil {
		return nil, 0, err
	}

	c.debugLogf(")")
	c.debugFlush()

	return fn, nFDs, nil
}

// flushWriteBufLocked flushes the write buffer. [Connection.mu] must be locked before
// calling this function!
func (c *Connection) flushWriteBufLocked() bool {
	b := &c.writeBuf
	if b.nBytes == 0 {
		return true
	}

	_, _, err := c.unix.WriteMsgUnix(b.bytes[:b.nBytes], unix.UnixRights(b.fds[:b.nFDs]...), nil)
	b.clear()

	if err != nil {
		if !errors.Is(err, unix.EPIPE) {
			c.closeWithError(fmt.Errorf("net.UnixConn.WriteMsgUnix: %w", err))
		}

		return false
	}

	return true
}

// closeWithError closes the connection and sets its error. If the connection
// is already closed, nil is returned.
func (c *Connection) closeWithError(err error) error {
	c.errMu.Lock()
	defer c.errMu.Unlock()

	if c.err != nil {
		return nil
	}

	c.err = err
	close(c.done)

	if err := c.unix.Close(); err != nil {
		return fmt.Errorf("net.UnixConn.Close: %w", err)
	}
	return nil
}

func defaultDebugLoggerFn(msg string) {
	log.Println(msg)
}
