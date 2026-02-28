package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"

	"hazelnut.eclair.cafe/wlcl"
)

//go:generate go tool wlclgen -out gen.go *.xml

type Client struct {
	Registry                 WlRegistry
	Compositor               WlCompositor
	XdgWmBase                XdgWmBase
	Viewporter               WpViewporter
	SinglePixelBufferManager WpSinglePixelBufferManagerV1

	Surface     WlSurface
	Viewport    WpViewport
	XdgSurface  XdgSurface
	XdgToplevel XdgToplevel

	Configured bool
	Closed     bool

	NextWidth, NextHeight int32
}

type ClientRegistryData Client

func (c *ClientRegistryData) HandleGlobal(ctx context.Context, name uint32, iface string, version uint32) {
	switch iface {
	case "wl_compositor":
		c.Compositor = As[WlCompositor](c.Registry.Bind(name, iface, 1))
	case "xdg_wm_base":
		c.XdgWmBase = As[XdgWmBase](c.Registry.Bind(name, iface, 1))
	case "wp_viewporter":
		c.Viewporter = As[WpViewporter](c.Registry.Bind(name, iface, 1))
	case "wp_single_pixel_buffer_manager_v1":
		c.SinglePixelBufferManager = As[WpSinglePixelBufferManagerV1](c.Registry.Bind(name, iface, 1))
	}
}

func (c *ClientRegistryData) HandleGlobalRemove(ctx context.Context, name uint32) {
}

var _ WlRegistryData = &ClientRegistryData{}

type ClientXdgSurfaceData Client

func (c *ClientXdgSurfaceData) HandleConfigure(ctx context.Context, serial uint32) {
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

var _ XdgSurfaceData = &ClientXdgSurfaceData{}

type ClientXdgToplevelData Client

func (c *ClientXdgToplevelData) HandleClose(ctx context.Context) {
	c.Closed = true
}

func (c *ClientXdgToplevelData) HandleConfigure(ctx context.Context, width int32, height int32, states []byte) {
	if width != 0 {
		c.NextWidth = width
	}
	if height != 0 {
		c.NextHeight = height
	}
}

func (c *ClientXdgToplevelData) HandleConfigureBounds(ctx context.Context, width int32, height int32) {
}

func (c *ClientXdgToplevelData) HandleWmCapabilities(ctx context.Context, capabilities []byte) {
}

var _ XdgToplevelData = &ClientXdgToplevelData{}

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

	client := &Client{
		Registry:                 WlRegistry{},
		Compositor:               WlCompositor{},
		XdgWmBase:                XdgWmBase{},
		Viewporter:               WpViewporter{},
		SinglePixelBufferManager: WpSinglePixelBufferManagerV1{},
		Surface:                  WlSurface{},
		Viewport:                 WpViewport{},
		XdgSurface:               XdgSurface{},
		XdgToplevel:              XdgToplevel{},
		Configured:               false,
		Closed:                   false,
		NextWidth:                600,
		NextHeight:               400,
	}

	display := As[WlDisplay](conn.Init(Interfaces))
	client.Registry = display.GetRegistry()
	client.Registry.SetUserData((*ClientRegistryData)(client))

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
	client.XdgSurface.SetUserData((*ClientXdgSurfaceData)(client))
	client.XdgToplevel = client.XdgSurface.GetToplevel()
	client.XdgToplevel.SetUserData((*ClientXdgToplevelData)(client))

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
