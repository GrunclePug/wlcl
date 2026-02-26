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
	ErrNoWaylandDisplay = fmt.Errorf("%v is unset", waylandDisplayEnv)

	// ErrNoRuntimeDir indicates that the XDG_RUNTIME_DIR environment variable
	// is unset or invalid.
	ErrNoRuntimeDir = fmt.Errorf("%v is unset or invalid", runtimeDirEnv)

	ErrClosed = raw.ErrClosed
)

type Object = raw.Object

type Interface = raw.Interface

type Interfaces = raw.Interfaces

type Connection raw.Connection

func Connect(ctx context.Context, name string) (*Connection, error) {
	if socket, ok := os.LookupEnv(waylandSocketEnv); ok {
		fd, err := strconv.Atoi(socket)
		if err != nil {
			return nil, fmt.Errorf("invalid %s value: %w", waylandSocketEnv, err)
		}

		return ConnectToFD(fd)
	}

	remoteDisplay, ok := os.LookupEnv(waylandDisplayEnv)
	if !ok {
		remoteDisplay = "wayland-0"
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

func ConnectToFD(fd int) (*Connection, error) {
	file := os.NewFile(uintptr(fd), waylandSocketEnv)
	netConn, err := net.FileConn(file)
	if err != nil {
		return nil, fmt.Errorf("net.FileConn: %w", err)
	}

	return newConnection(netConn)
}

func newConnection(netConn net.Conn) (*Connection, error) {
	raw, err := raw.NewConnection(netConn)
	if err != nil {
		return nil, err
	}
	return (*Connection)(raw), nil
}

func (c *Connection) Init(ifaces Interfaces) *Object {
	return (*raw.Connection)(c).Init(ifaces)
}

func (c *Connection) Dispatch(ctx context.Context) error {
	return (*raw.Connection)(c).Dispatch(ctx)
}

func (c *Connection) Err() error {
	return (*raw.Connection)(c).Err()
}

func (c *Connection) Close() error {
	return (*raw.Connection)(c).Close()
}
