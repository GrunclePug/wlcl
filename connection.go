package wlcl

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"

	"hazelnut.eclair.cafe/wlcl/raw"
)

const (
	waylandDisplayEnv = "WAYLAND_DISPLAY"
	waylandSocketEnv  = "WAYLAND_SOCKET"
	runtimeDirEnv     = "XDG_RUNTIME_DIR"
)

var (
	// ErrNoWaylandDisplay indicates that the WAYLAND_DISPLAY environment
	// variable is unset.
	ErrNoWaylandDisplay = fmt.Errorf("%s is unset", waylandDisplayEnv)

	// ErrNoRuntimeDir indicates that the XDG_RUNTIME_DIR environment variable
	// is unset or invalid.
	ErrNoRuntimeDir = fmt.Errorf("%s is unset or invalid", runtimeDirEnv)

	// ErrClosed indicates that a connection has been closed.
	ErrClosed = raw.ErrClosed
)

// Connection is a connection to the Wayland compositor.
type Connection raw.Connection

// Interfaces is a function that gets an interface by name. A user is only
// expected to pass it to [Connection.Init].
type Interfaces = func(name string) *raw.Interface

// DebugLoggerFunc is a debug Wayland message logging function that is used when
// the WAYLAND_DEBUG environment variable is set accordingly.
type DebugLoggerFunc = func(msg string)

// Connect connects to a Wayland compositor by display name: a socket name in
// XDG_RUNTIME_DIR, or an absolute path. If name is empty, WAYLAND_DISPLAY is
// used, or wayland-0 when that is unset. As in libwayland, WAYLAND_SOCKET takes
// precedence over both.
func Connect(ctx context.Context, name string) (*Connection, error) {
	if socket, ok := os.LookupEnv(waylandSocketEnv); ok {
		fd, err := strconv.Atoi(socket)
		if err != nil {
			return nil, fmt.Errorf("invalid %s value: %w", waylandSocketEnv, err)
		}

		return ConnectToFD(fd)
	}

	remoteDisplay := name
	if remoteDisplay == "" {
		var ok bool
		if remoteDisplay, ok = os.LookupEnv(waylandDisplayEnv); !ok {
			remoteDisplay = "wayland-0"
		}
	}

	var socketPath string
	if filepath.IsAbs(remoteDisplay) {
		socketPath = remoteDisplay
	} else if runtimeDir := os.Getenv(runtimeDirEnv); filepath.IsAbs(runtimeDir) {
		socketPath = filepath.Join(runtimeDir, remoteDisplay)
	} else {
		return nil, ErrNoRuntimeDir
	}

	dialer := net.Dialer{}
	netConn, err := dialer.DialContext(ctx, "unix", socketPath)
	if err != nil {
		return nil, fmt.Errorf("net.Dial: %w", err)
	}

	return newConnection(netConn)
}

// ConnectToFD connects to a Wayland compositor on an already open file
// descriptor. The file descriptor will be closed, even if this function fails.
func ConnectToFD(fd int) (*Connection, error) {
	file := os.NewFile(uintptr(fd), waylandSocketEnv)
	netConn, err := net.FileConn(file)
	_ = file.Close()

	if err != nil {
		return nil, fmt.Errorf("net.FileConn: %w", err)
	}

	return newConnection(netConn)
}

func newConnection(netConn net.Conn) (*Connection, error) {
	raw, err := raw.NewConnection(netConn)
	if err != nil {
		_ = netConn.Close()
		return nil, err
	}

	return (*Connection)(raw), nil
}

// Init initializes a connection. This must be done at most once.
//
// Returns the wl_display object.
func (c *Connection) Init(ifaces Interfaces) Object {
	return (*raw.Connection)(c).Init(ifaces)
}

// Dispatch dispatches a single event. If the context is cancelled before an
// event is received, the cancellation reason is returned.
func (c *Connection) Dispatch(ctx context.Context) error {
	return (*raw.Connection)(c).Dispatch(ctx)
}

// Flush flushes the outgoing message buffer.
func (c *Connection) Flush() error {
	return (*raw.Connection)(c).Flush()
}

// DoSync calls fn and guarantees that no event will be dispatched during its
// execution. This is useful, for example, when you want to create an object
// while another goroutine is dispatching events and not process the initial
// event burst immediately.
func (c *Connection) DoSync(fn func()) {
	(*raw.Connection)(c).DoSync(fn)
}

// Err returns the first connection error, if any.
func (c *Connection) Err() error {
	return (*raw.Connection)(c).Err()
}

// Close closes the connection and returns the first connection error, if any.
func (c *Connection) Close() error {
	return (*raw.Connection)(c).Close()
}

// SetDebugLoggerFunc sets the debug Wayland message logging function. If fn is
// nil, the default logging function is used instead.
func (c *Connection) SetDebugLoggerFunc(fn DebugLoggerFunc) {
	(*raw.Connection)(c).SetDebugLoggerFunc(fn)
}
