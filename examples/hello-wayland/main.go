package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"

	"hazelnut.eclair.cafe/wlcl"
	"hazelnut.eclair.cafe/wlcl/examples/hello-wayland/proto"
)

type Client struct {
	Registry                 proto.WlRegistry
	Compositor               proto.WlCompositor
	XdgWmBase                proto.XdgWmBase
	Viewporter               proto.WpViewporter
	SinglePixelBufferManager proto.WpSinglePixelBufferManagerV1

	Surface     proto.WlSurface
	Viewport    proto.WpViewport
	XdgSurface  proto.XdgSurface
	XdgToplevel proto.XdgToplevel

	Configured bool
	Closed     bool

	NextWidth, NextHeight int32
}

type ClientRegistryData struct {
	*Client
	proto.WlRegistryStub
}

func (c ClientRegistryData) HandleGlobal(ctx context.Context, name uint32, iface string, version uint32) {
	switch iface {
	case proto.WlCompositorName:
		c.Compositor = proto.As[proto.WlCompositor](c.Registry.Bind(name, iface, 1))
	case proto.XdgWmBaseName:
		c.XdgWmBase = proto.As[proto.XdgWmBase](c.Registry.Bind(name, iface, 1))
	case proto.WpViewporterName:
		c.Viewporter = proto.As[proto.WpViewporter](c.Registry.Bind(name, iface, 1))
	case proto.WpSinglePixelBufferManagerV1Name:
		c.SinglePixelBufferManager = proto.As[proto.WpSinglePixelBufferManagerV1](c.Registry.Bind(name, iface, 1))
	}
}

type ClientXdgSurfaceData struct {
	*Client
	proto.XdgSurfaceStub
}

func (c ClientXdgSurfaceData) HandleConfigure(ctx context.Context, serial uint32) {
	c.XdgSurface.AckConfigure(serial)

	if !c.Configured {
		c.Configured = true

		buffer := c.SinglePixelBufferManager.CreateU32RgbaBuffer(
			math.MaxUint32, 0, math.MaxUint32, math.MaxUint32)
		c.Surface.Attach(buffer, 0, 0)
	}

	c.Viewport.SetDestination(c.NextWidth, c.NextHeight)
	c.Surface.Commit()
}

type ClientXdgToplevelData struct {
	*Client
	proto.XdgToplevelStub
}

func (c ClientXdgToplevelData) HandleClose(ctx context.Context) {
	c.Closed = true
}

func (c ClientXdgToplevelData) HandleConfigure(ctx context.Context, width int32, height int32, states []byte) {
	if width != 0 {
		c.NextWidth = width
	}
	if height != 0 {
		c.NextHeight = height
	}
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
	client.NextWidth, client.NextHeight = 600, 400

	display := proto.As[proto.WlDisplay](conn.Init(proto.Interfaces))

	client.Registry = display.GetRegistry()
	client.Registry.SetUserData(ClientRegistryData{Client: client})

	if err := wlcl.Roundtrip(ctx, display); err != nil {
		return fmt.Errorf("roundtrip: %v", err)
	}

	if !client.Compositor.IsSet() || !client.XdgWmBase.IsSet() || !client.Viewporter.IsSet() ||
		!client.SinglePixelBufferManager.IsSet() {
		return errors.New("no required globals")
	}

	client.Surface = client.Compositor.CreateSurface()
	client.Viewport = client.Viewporter.GetViewport(client.Surface)

	client.XdgSurface = client.XdgWmBase.GetXdgSurface(client.Surface)
	client.XdgSurface.SetUserData(ClientXdgSurfaceData{Client: client})
	client.XdgToplevel = client.XdgSurface.GetToplevel()
	client.XdgToplevel.SetUserData(ClientXdgToplevelData{Client: client})

	client.XdgToplevel.SetTitle("Hello, world!")
	client.Surface.Commit()

	for {
		if err := conn.Dispatch(ctx); err != nil {
			return fmt.Errorf("dispatch: %v", err)
		}

		if client.Closed {
			break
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
