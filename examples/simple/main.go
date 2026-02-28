package main

import (
	"context"
	"fmt"
	"log"

	"hazelnut.eclair.cafe/wlcl"
)

//go:generate go tool wlclgen -out gen.go *.xml

type registryData struct{}

func (r registryData) HandleGlobal(ctx context.Context, name uint32, iface string, version uint32) {
	fmt.Printf("name %d: %s, version %d\n", name, iface, version)
}

func (r registryData) HandleGlobalRemove(ctx context.Context, name uint32) {
}

func run(ctx context.Context) (err error) {
	conn, err := wlcl.Connect(ctx, "")
	if err != nil {
		return fmt.Errorf("connect: %v", err)
	}
	defer func() {
		if cerr := conn.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("close: %v", err)
		}
	}()

	display := As[WlDisplay](conn.Init(Interfaces))

	registry := display.GetRegistry()
	registry.SetUserData(&registryData{})

	if err := wlcl.Roundtrip(ctx, display); err != nil {
		return fmt.Errorf("roundtrip: %v", err)
	}

	return nil
}

func main() {
	ctx := context.Background()
	if err := run(ctx); err != nil {
		log.Fatal(err)
	}
}
