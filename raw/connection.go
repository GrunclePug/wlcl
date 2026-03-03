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

	"golang.org/x/sys/unix"
)

const waylandDebugEnv = "WAYLAND_DEBUG"

var ErrClosed = errors.New("connection closed")

type DebugLoggerFunc = func(msg string)

type Connection struct {
	unix   *net.UnixConn
	ifaces Interfaces

	dispatchFuncs     chan DispatchFunc
	dispatchSemaphore chan struct{}

	writeBuf writeBuf

	// Protects objects and debug data
	mu sync.Mutex

	clientObjects []*Object
	serverObjects []*Object

	debugLoggerFn DebugLoggerFunc
	debug         bool
	debugSb       strings.Builder
	debugCont     bool

	err   error
	errMu sync.RWMutex
}

func NewConnection(netConn net.Conn) (*Connection, error) {
	unix, ok := netConn.(*net.UnixConn)
	if !ok {
		return nil, fmt.Errorf("expected *net.UnixConn, got %T", unix)
	}

	debug := os.Getenv(waylandDebugEnv)

	c := &Connection{
		unix:              unix,
		ifaces:            nil,
		dispatchFuncs:     make(chan DispatchFunc),
		dispatchSemaphore: make(chan struct{}),
		writeBuf:          writeBuf{},
		mu:                sync.Mutex{},
		clientObjects:     nil,
		serverObjects:     nil,
		err:               nil,
		errMu:             sync.RWMutex{},
		debugLoggerFn:     defaultDebugLoggerFn,
		debug:             debug == "1" || debug == "client",
		debugSb:           strings.Builder{},
		debugCont:         false,
	}

	go c.run()

	return c, nil
}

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

func (c *Connection) Dispatch(ctx context.Context) error {
	if err := c.Err(); err != nil {
		return err
	} else if !c.flushWriteBuf() {
		return c.Err()
	}

	select {
	case <-ctx.Done():
		//nolint:wrapcheck // It's fine
		return ctx.Err()
	case fn, ok := <-c.dispatchFuncs:
		if ok {
			defer func() {
				c.dispatchSemaphore <- struct{}{}
			}()

			fn(ctx)
		}
		return c.Err()
	}
}

func (c *Connection) Flush(ctx context.Context) error {
	if err := c.Err(); err != nil {
		return err
	} else if !c.flushWriteBuf() {
		return c.Err()
	}

	return nil
}

func (c *Connection) Err() error {
	c.errMu.RLock()
	defer c.errMu.RUnlock()
	return c.err
}

func (c *Connection) Close() error {
	c.errMu.Lock()
	defer c.errMu.Unlock()

	if c.err != nil {
		return c.err
	}

	if err := c.unix.Close(); err != nil {
		if c.err == nil {
			c.err = err
		}
		return c.err
	}

	c.err = ErrClosed
	return nil
}

func (c *Connection) SetDebugLoggerFunc(fn DebugLoggerFunc) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if fn != nil {
		c.debugLoggerFn = fn
	} else {
		c.debugLoggerFn = defaultDebugLoggerFn
	}
}

func (c *Connection) SendRequest(o *Object, op uint16, fn func() (args []byte, fds []int)) {
	if o.destroyed {
		panic("wlcl: tried to send a request with a destroyed object")
	}

	iface := o.iface
	c.debugLogf("%s#%d.%s(", iface.Name, o.id, iface.Requests[op])

	c.mu.Lock()
	args, fds := fn()
	c.mu.Unlock()

	c.debugLogf(")")
	c.debugFlush()

	size := len(args) + 8

	b := &c.writeBuf

	if size > len(b.bytes) || len(fds) > len(b.fds) {
		panic(fmt.Sprintf("wlcl: tried to send a too big request (%d/%d bytes, %d/%d fds)",
			size, len(b.bytes), len(fds), len(b.fds)))
	} else if size+b.nBytes > len(b.bytes) || len(fds)+b.nFDs > len(b.fds) {
		if !c.flushWriteBuf() {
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
			c.setError(fmt.Errorf("dup: %v", err))
			return
		}

		b.fds[b.nFDs] = fd
		b.nFDs++
	}
}

func (c *Connection) run() {
	defer func() {
		close(c.dispatchFuncs)
		_ = c.unix.Close()

		c.writeBuf.clear()
	}()

	var header [8]byte
	var control [128]byte

	fds := make([]int, 0, 28)
	defer func() {
		for _, fd := range fds {
			_ = unix.Close(fd)
		}
	}()

	for {
		nBytes, nControl, _, _, err := c.unix.ReadMsgUnix(header[:], control[:])
		if err != nil {
			c.setError(fmt.Errorf("net.UnixConn.ReadMsgUnix: %w", err))
			return
		} else if nBytes != len(header) {
			c.setError(fmt.Errorf("short read of header: %v bytes", nBytes))
			return
		}

		id := binary.NativeEndian.Uint32(header[0:4])

		opAndSize := int(binary.NativeEndian.Uint32(header[4:8]))
		op, size := uint16(opAndSize&0xffff), opAndSize>>16

		if nControl > 0 {
			ctrl, err := unix.ParseSocketControlMessage(control[:nControl])
			if err != nil {
				c.setError(fmt.Errorf("unix.ParseSocketControlMessage: %w", err))
				return
			}
			for _, msg := range ctrl {
				rights, err := unix.ParseUnixRights(&msg)
				if err != nil {
					c.setError(fmt.Errorf("unix.ParseUnixRights: %w", err))
					return
				}
				fds = append(fds, rights...)
			}
		}

		argsSize := size - 8
		var args []byte
		if argsSize > 0 {
			args = make([]byte, argsSize)
			if _, err = c.unix.Read(args); err != nil {
				c.setError(fmt.Errorf("net.UnixConn.Read: %w", err))
				return
			}
		}

		dispatchFn, err := func() (DispatchFunc, error) {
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

				c.debugLogf("discarded [%s]#%d.[event %d] (%d fd, %d byte)", status, id, op, nFDs, size)
				c.debugFlush()

				//nolint:nilnil // nil is a valid function value
				return nil, nil
			}

			iface := o.iface
			nFDs := iface.EventsFDs[op]

			c.debugLogf("-> %s#%d.%s(", iface.Name, o.id, iface.Events[op])

			fn, err := iface.ProcessEventFn(o, op, args, fds)
			if err != nil {
				return nil, err
			}

			if fn == nil {
				for _, fd := range fds[:nFDs] {
					_ = unix.Close(fd)
				}
			}
			fds = fds[nFDs:]

			c.debugLogf(")")
			c.debugFlush()

			return fn, nil
		}()
		if err != nil {
			c.setError(err)
			return
		} else if dispatchFn == nil {
			continue
		}

		c.dispatchFuncs <- dispatchFn
		<-c.dispatchSemaphore

		// Might've got a protocol error
		if err := c.Err(); err != nil {
			return
		}
	}
}

func (c *Connection) flushWriteBuf() bool {
	b := &c.writeBuf
	if b.nBytes == 0 {
		return true
	}

	_, _, err := c.unix.WriteMsgUnix(b.bytes[:b.nBytes], unix.UnixRights(b.fds[:b.nFDs]...), nil)
	b.clear()

	if err != nil {
		if !errors.Is(err, unix.EPIPE) {
			c.setError(fmt.Errorf("net.UnixConn.WriteMsgUnix: %w", err))
		}

		return false
	}

	return true
}

func (c *Connection) setError(err error) {
	c.errMu.Lock()

	if c.err == nil {
		c.err = err
	}

	c.errMu.Unlock()
}

func defaultDebugLoggerFn(msg string) {
	log.Println(msg)
}
