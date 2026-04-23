package raw

import (
	"slices"
	"sync"
)

const serverIDStart = 0xff000000

// Object is a Wayland object.
type Object struct {
	conn    *Connection
	id      uint32
	iface   *Interface
	version uint32

	user   any
	userMu sync.RWMutex

	destroyed bool
}

// Conn returns the underlying [Connection].
func (o *Object) Conn() *Connection {
	return o.conn
}

// ID returns the object's ID.
func (o *Object) ID() uint32 {
	return o.id
}

// Interface returns the object's [Interface].
func (o *Object) Interface() *Interface {
	return o.iface
}

// Version returns the object's version.
func (o *Object) Version() uint32 {
	return o.version
}

// UserData returns the object's user data.
func (o *Object) UserData() any {
	o.userMu.RLock()
	defer o.userMu.RUnlock()
	return o.user
}

// SetUserData sets the object's user data.
func (o *Object) SetUserData(v any) {
	o.userMu.Lock()
	defer o.userMu.Unlock()
	o.user = v
}

// Destroy marks the object as destroyed. This must never be called manually.
func (o *Object) Destroy() {
	if mu := &o.conn.mu; mu.TryLock() {
		mu.Unlock()
		panic("wlcl: Object.Destroy has been called manually")
	}
	o.destroyed = true
}

func (c *Connection) getObject(id uint32) *Object {
	if id < serverIDStart {
		if i := int(id - 1); i < len(c.clientObjects) {
			return c.clientObjects[i]
		}
		return nil
	}

	if i := int(id - serverIDStart); i < len(c.serverObjects) {
		return c.serverObjects[i]
	}
	return nil
}

func (c *Connection) deleteObject(id uint32) {
	if id < serverIDStart {
		i := int(id - 1)
		c.clientObjects[i] = nil
	} else {
		i := int(id - serverIDStart)
		c.serverObjects[i] = nil
	}
}

func (c *Connection) createObject(iface *Interface, version uint32) *Object {
	obj := &Object{
		conn:      c,
		id:        0,
		iface:     iface,
		version:   version,
		user:      nil,
		userMu:    sync.RWMutex{},
		destroyed: false,
	}

	idx := slices.Index(c.clientObjects, nil)
	if idx != -1 {
		c.clientObjects[idx] = obj
	} else {
		idx = len(c.clientObjects)
		c.clientObjects = append(c.clientObjects, obj)
	}

	obj.id = uint32(idx + 1)
	return obj
}

func (c *Connection) insertServerObject(id uint32, iface *Interface, version uint32) *Object {
	idx := id - serverIDStart

	obj := &Object{
		conn:      c,
		id:        id,
		iface:     iface,
		version:   version,
		user:      nil,
		userMu:    sync.RWMutex{},
		destroyed: false,
	}

	switch {
	case int(idx) < len(c.serverObjects):
		c.serverObjects[id-serverIDStart] = obj
	case int(idx) == len(c.serverObjects):
		c.serverObjects = append(c.serverObjects, obj)
	default:
		panic("server sent a bad object ID?")
	}

	return obj
}
