package raw

import "context"

type HandleEventFunc = func(ctx context.Context)

type UnmarshalEventFunc = func(o *Object, op uint16, args []byte, fds []int) (HandleEventFunc, error)

type Interface struct {
	Name           string
	Requests       []string
	Events         []string
	EventsFDs      []int
	UnmarshalEvent UnmarshalEventFunc
}

type Interfaces func(name string) *Interface
