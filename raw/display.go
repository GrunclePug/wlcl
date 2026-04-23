package raw

import (
	"context"
	"fmt"
)

type display struct {
	conn *Connection
}

func (d display) HandleWlDisplayError(ctx context.Context, object *Object, code uint32, message string) {
	d.conn.closeWithError(fmt.Errorf("%s", message))
}

//nolint:revive // This is to implement a generated interface
func (d display) HandleWlDisplayDeleteId(ctx context.Context, id uint32) {
	c := d.conn

	c.mu.Lock()
	defer c.mu.Unlock()

	c.deleteObject(id)
}
