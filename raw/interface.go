package raw

import "context"

// HandleEventFunc calls the user handler, if an object has user data, or just
// closes event file descriptors, if any, otherwise.
type HandleEventFunc = func(ctx context.Context)

// UnmarshalEventFunc unmarshals an event's arguments and returns a
// [HandleEventFunc] based on the opcode.
type UnmarshalEventFunc = func(o *Object, op uint16, args []byte, fds []int) (HandleEventFunc, error)

// Interface stores information about a Wayland interface.
type Interface struct {
	Name           string
	Requests       []string
	Events         []string
	EventsFDs      []int
	UnmarshalEvent UnmarshalEventFunc
}

// Interfaces returns an [Interface] by its name, or nil if the name is unknown.
type Interfaces func(name string) *Interface
