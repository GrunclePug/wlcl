package raw

import "context"

type DispatchFunc = func(ctx context.Context)

type ProcessEventFunc = func(o *Object, op uint16, args []byte, fds []int) (DispatchFunc, error)

type Interface struct {
	Name           string
	Requests       []string
	Events         []string
	EventsFDs      []int
	ProcessEventFn ProcessEventFunc
}

type Interfaces func(name string) *Interface
