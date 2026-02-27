package raw

import (
	"sync"
)

const serverIDStart = 0xff000000

type Object struct {
	conn      *Connection
	id        uint32
	iface     *Interface
	version   uint32
	user      any
	userMu    sync.RWMutex
	destroyed bool
}

func (o *Object) Conn() *Connection {
	return o.conn
}

func (o *Object) ID() uint32 {
	return o.id
}

func (o *Object) Interface() *Interface {
	return o.iface
}

func (o *Object) Version() uint32 {
	return o.version
}

func (o *Object) UserData() any {
	o.userMu.RLock()
	defer o.userMu.RUnlock()
	return o.user
}

func (o *Object) SetUserData(v any) {
	o.userMu.Lock()
	defer o.userMu.Unlock()
	o.user = v
}

func (o *Object) Destroy() {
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
	idx := -1

	for i, o := range c.clientObjects {
		if o == nil {
			c.clientObjects[i] = obj
			idx = i
			break
		}
	}

	if idx == -1 {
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
