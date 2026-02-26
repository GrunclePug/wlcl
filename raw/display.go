package raw

import (
	"context"
	"fmt"
)

type displayData Connection

func (d *displayData) HandleError(ctx context.Context, object *Object, code uint32, message string) {
	c := (*Connection)(d)
	c.setError(fmt.Errorf("%s", message))
}

//nolint:revive // This is to implement a generated interface
func (d *displayData) HandleDeleteId(ctx context.Context, id uint32) {
	c := (*Connection)(d)

	c.mu.Lock()
	c.deleteObject(id)
	c.mu.Unlock()
}
