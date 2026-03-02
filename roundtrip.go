package wlcl

import (
	"context"
)

type roundtripper bool

func (r *roundtripper) HandleWlCallbackDone(ctx context.Context, callbackData uint32) {
	*r = true
}

// Roundtrip blocks until all pending requests are processed by the server.
func Roundtrip[
	CallbackData interface {
		HandleWlCallbackDone(ctx context.Context, data uint32)
	},
	Callback interface {
		SetUserData(v CallbackData)
	},
	Display interface {
		Conn() *Connection
		Sync() Callback
	},
](ctx context.Context, display Display) error {
	r := roundtripper(false)

	cb := display.Sync()
	//nolint:errcheck // This is false positive actually
	cb.SetUserData(any(&r).(CallbackData))

	conn := display.Conn()
	for {
		if err := conn.Dispatch(ctx); err != nil {
			return err
		} else if r {
			return nil
		}
	}
}
