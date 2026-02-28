package raw

import (
	"encoding/binary"
	"fmt"
	"math"
)

var padding [4]byte

func (c *Connection) MarshalInt(args []byte, v int32) []byte {
	c.debugLogArgf("%d", v)
	return binary.NativeEndian.AppendUint32(args, uint32(v))
}

func (c *Connection) MarshalUint(args []byte, v uint32) []byte {
	c.debugLogArgf("%d", v)
	return binary.NativeEndian.AppendUint32(args, v)
}

func (c *Connection) MarshalFixed(args []byte, v float32) []byte {
	c.debugLogArgf("%f", v)
	return binary.NativeEndian.AppendUint32(args, math.Float32bits(v))
}

func (c *Connection) MarshalArray(args []byte, v []byte) []byte {
	c.debugLogArgf("array%v", v)

	args = binary.NativeEndian.AppendUint32(args, uint32(len(v)))
	args = append(args, v...)
	args = append(args, padding[:-len(v)&3]...)
	return args
}

func (c *Connection) MarshalString(args []byte, v string) []byte {
	c.debugLogArgf("%q", v)
	return c.marshalString(args, v)
}

func (c *Connection) MarshalNullString(args []byte, v NullString) []byte {
	if !v.Valid {
		c.debugLogArgf("nil")
		return binary.NativeEndian.AppendUint32(args, 0)
	}

	return c.MarshalString(args, v.String)
}

func (c *Connection) MarshalObject(args []byte, o *Object) []byte {
	if o == nil {
		panic("wlcl: tried to send a request with an unexpected null object")
	} else if o.destroyed {
		panic("wlcl: tried to send a request with a destroyed object")
	}

	c.debugLogArgf("%s#%d", o.iface.Name, o.id)
	return binary.NativeEndian.AppendUint32(args, o.id)
}

func (c *Connection) MarshalNullObject(args []byte, o *Object) []byte {
	if o == nil {
		c.debugLogArgf("nil")
		return binary.NativeEndian.AppendUint32(args, 0)
	} else if o.destroyed {
		panic("wlcl: tried to send a request with a destroyed object")
	}

	c.debugLogArgf("%s#%d", o.iface.Name, o.id)
	return binary.NativeEndian.AppendUint32(args, o.id)
}

func (c *Connection) MarshalNewID(args []byte, iface *Interface, version uint32) (*Object, []byte) {
	o := c.createObject(iface, version)
	c.debugLogArgf("new id %s#%d", o.iface.Name, o.id)
	return o, binary.NativeEndian.AppendUint32(args, o.id)
}

func (c *Connection) MarshalNewIDUnknown(args []byte, ifaceName string, version uint32) (*Object, []byte) {
	iface := c.ifaces(ifaceName)
	if iface == nil {
		panic(fmt.Sprintf("wlcl: unknown interface %q", ifaceName))
	}
	o := c.createObject(iface, version)

	c.debugLogArgf("new id %s#%d", o.iface.Name, o.id)

	args = c.marshalString(args, o.iface.Name)
	args = binary.NativeEndian.AppendUint32(args, o.version)
	args = binary.NativeEndian.AppendUint32(args, o.id)
	return o, args
}

func (c *Connection) MarshalFD(fds []int, fd int) []int {
	c.debugLogArgf("fd %d", fd)

	fds = append(fds, fd)
	return fds
}

func (c *Connection) marshalString(args []byte, v string) []byte {
	args = binary.NativeEndian.AppendUint32(args, uint32(len(v)+1))
	args = append(args, v...)
	args = append(args, padding[:4-len(v)&3]...)
	return args
}
