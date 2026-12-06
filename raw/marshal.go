package raw

import (
	"encoding/binary"
	"fmt"
	"math"
)

var padding [4]byte

// MarshalInt marshals an int32 argument.
func (c *Connection) MarshalInt(args []byte, v int32) []byte {
	c.debugLogArgf("%d", v)
	return binary.NativeEndian.AppendUint32(args, uint32(v))
}

// MarshalUint marshals a uint32 argument.
func (c *Connection) MarshalUint(args []byte, v uint32) []byte {
	c.debugLogArgf("%d", v)
	return binary.NativeEndian.AppendUint32(args, v)
}

// MarshalFixed marshals a fixed argument.
func (c *Connection) MarshalFixed(args []byte, v float32) []byte {
	c.debugLogArgf("%f", v)
	return binary.NativeEndian.AppendUint32(args, fixedBits(v))
}

// fixedBits converts v to the bits of a signed 24.8 wl_fixed. Converting a
// negative float straight to uint32 is implementation-defined in Go (it gives
// 0 on arm64), so it goes through int32, clamped to the int32 range. NaN
// becomes 0.
func fixedBits(v float32) uint32 {
	f := math.Round(float64(v) * 256)
	switch {
	case math.IsNaN(f):
		return 0
	case f >= math.MaxInt32:
		f = math.MaxInt32
	case f <= math.MinInt32:
		f = math.MinInt32
	}
	return uint32(int32(f))
}

// MarshalArray marshals an array argument.
func (c *Connection) MarshalArray(args []byte, v []byte) []byte {
	c.debugLogArgf("array%v", v)

	args = binary.NativeEndian.AppendUint32(args, uint32(len(v)))
	args = append(args, v...)
	args = append(args, padding[:-len(v)&3]...)
	return args
}

// MarshalString marshals a string argument.
func (c *Connection) MarshalString(args []byte, v string) []byte {
	c.debugLogArgf("%q", v)
	return c.marshalString(args, v)
}

// MarshalNullString marshals a nullable (allow-null="true") string argument.
func (c *Connection) MarshalNullString(args []byte, v NullString) []byte {
	if !v.Valid {
		c.debugLogArgf("nil")
		return binary.NativeEndian.AppendUint32(args, 0)
	}

	return c.MarshalString(args, v.String)
}

// MarshalObject marshals an object argument.
func (c *Connection) MarshalObject(args []byte, o *Object) []byte {
	if o == nil {
		panic("wlcl: tried to send a request with an unexpected null object")
	} else if o.destroyed {
		panic("wlcl: tried to send a request with a destroyed object")
	}

	c.debugLogArgf("%s#%d", o.iface.Name, o.id)
	return binary.NativeEndian.AppendUint32(args, o.id)
}

// MarshalNullObject marshals a nullable (allow-null="true") object argument.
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

// MarshalNewID marshals a new_id argument.
func (c *Connection) MarshalNewID(args []byte, iface *Interface, version uint32) (*Object, []byte) {
	o := c.createObject(iface, version)
	c.debugLogArgf("new id %s#%d", o.iface.Name, o.id)
	return o, binary.NativeEndian.AppendUint32(args, o.id)
}

// MarshalNewIDUnknown marshals a new_id argument with an unspecified type.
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

// MarshalFD marshals a fd argument.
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
