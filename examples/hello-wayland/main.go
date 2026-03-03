// Program hello-wayland is a reimplementation of
// https://gitlab.freedesktop.org/emersion/hello-wayland using wlcl.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"

	"golang.org/x/sys/unix"

	"hazelnut.eclair.cafe/wlcl"
	"hazelnut.eclair.cafe/wlcl/examples/hello-wayland/proto"
)

type Client struct {
	proto.WlRegistryStub
	proto.XdgWmBaseStub

	proto.XdgSurfaceStub
	proto.XdgToplevelStub

	Registry   proto.WlRegistry
	Compositor proto.WlCompositor
	XdgWmBase  proto.XdgWmBase
	WlShm      proto.WlShm

	Surface     proto.WlSurface
	XdgSurface  proto.XdgSurface
	XdgToplevel proto.XdgToplevel

	Configured bool
	Closed     bool
}

func (c *Client) HandleWlRegistryGlobal(ctx context.Context, name uint32, iface string, version uint32) {
	switch iface {
	case proto.WlCompositorName:
		c.Compositor = proto.As[proto.WlCompositor](c.Registry.Bind(name, iface, 1))
	case proto.XdgWmBaseName:
		c.XdgWmBase = proto.As[proto.XdgWmBase](c.Registry.Bind(name, iface, 1))
	case proto.WlShmName:
		c.WlShm = proto.As[proto.WlShm](c.Registry.Bind(name, iface, 1))
	}
}

func (c *Client) HandleXdgWmBasePing(ctx context.Context, serial uint32) {
	c.XdgWmBase.Pong(serial)
}

func (c *Client) HandleXdgSurfaceConfigure(ctx context.Context, serial uint32) {
	c.XdgSurface.AckConfigure(serial)

	if !c.Configured {
		c.Configured = true

		buffer := c.createBuffer()
		c.Surface.Attach(buffer, 0, 0)
	}

	c.Surface.Commit()
}

func (c *Client) HandleXdgToplevelClose(ctx context.Context) {
	c.Closed = true
}

func (c *Client) createBuffer() proto.WlBuffer {
	const (
		width  int32 = 128
		height int32 = 128
	)

	stride := width * 4
	size := stride * height

	fd, err := createSHMFile(int64(size))
	if err != nil {
		log.Fatalf("Failed to create a SHM file: %v", err)
	}

	data, err := unix.Mmap(fd, 0, int(size), unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		log.Fatalf("unix.Mmap: %v", err)
	}

	pool := c.WlShm.CreatePool(fd, size)
	buffer := pool.CreateBuffer(0, width, height, stride, proto.WlShmFormatArgb8888)
	pool.Destroy()

	_ = unix.Close(fd)
	copy(data, MagickImage)

	return buffer
}

func run(ctx context.Context) error {
	conn, err := wlcl.Connect(ctx, "")
	if err != nil {
		return fmt.Errorf("connect: %v", err)
	}
	defer func() {
		if cerr := conn.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("close: %v", err)
		}
	}()

	client := &Client{}

	display := proto.As[proto.WlDisplay](conn.Init(proto.Interfaces))

	client.Registry = display.GetRegistry()
	client.Registry.SetUserData(client)

	if err := wlcl.Roundtrip(ctx, display); err != nil {
		return fmt.Errorf("roundtrip: %v", err)
	}

	if !client.Compositor.IsSet() || !client.XdgWmBase.IsSet() || !client.WlShm.IsSet() {
		return errors.New("no required globals")
	}

	client.XdgWmBase.SetUserData(client)

	client.Surface = client.Compositor.CreateSurface()

	client.XdgSurface = client.XdgWmBase.GetXdgSurface(client.Surface)
	client.XdgSurface.SetUserData(client)

	client.XdgToplevel = client.XdgSurface.GetToplevel()
	client.XdgToplevel.SetUserData(client)

	client.Surface.Commit()

	for !client.Closed {
		if err := conn.Dispatch(ctx); err != nil {
			return fmt.Errorf("dispatch: %v", err)
		}
	}

	return nil
}

func main() {
	ctx := context.Background()
	if err := run(ctx); err != nil {
		log.Fatal(err)
	}
}
