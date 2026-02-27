package raw

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

var (
	errTooShort     = errors.New("message is too short")
	errTooLong      = errors.New("message is too long")
	errNotEnoughFDs = errors.New("not enough file descriptors")
)

func (c *Connection) UnmarshalInt(args []byte) (int32, []byte, error) {
	if len(args) < 4 {
		return 0, nil, errTooShort
	}

	v := int32(binary.NativeEndian.Uint32(args))
	c.debugLogArgf("%d", v)

	return v, args[4:], nil
}

func (c *Connection) UnmarshalUint(args []byte) (uint32, []byte, error) {
	v, args, err := c.unmarshalUint(args)
	if err != nil {
		return 0, nil, err
	}

	c.debugLogArgf("%d", v)
	return v, args, nil
}

func (c *Connection) UnmarshalFixed(args []byte) (float32, []byte, error) {
	if len(args) < 4 {
		return 0, nil, errTooShort
	}

	v := math.Float32frombits(binary.NativeEndian.Uint32(args))
	c.debugLogArgf("%f", v)

	return v, args[4:], nil
}

func (c *Connection) UnmarshalArray(args []byte) ([]byte, []byte, error) {
	if len(args) < 4 {
		return nil, nil, errTooShort
	}

	var size int
	size, args = int(binary.NativeEndian.Uint32(args)), args[4:]
	aligned := size + (-size)&3
	if len(args) < aligned {
		return nil, nil, errTooShort
	}

	v := args[:size]
	c.debugLogArgf("%v", v)

	return args[:size], args[aligned:], nil
}

func (c *Connection) UnmarshalString(args []byte) (string, []byte, error) {
	v, args, err := c.unmarshalString(args)
	if err != nil {
		return "", nil, err
	}

	c.debugLogArgf("%q", v)
	return v, args, nil
}

func (c *Connection) UnmarshalObject(args []byte) (*Object, []byte, error) {
	if len(args) < 4 {
		return nil, nil, errTooShort
	}

	var id uint32
	id, args = binary.NativeEndian.Uint32(args), args[4:]

	if id == 0 {
		c.debugLogArgf("nil")
		return nil, args, nil
	}

	o := c.getObject(id)
	if o == nil {
		return nil, nil, fmt.Errorf("unknown object ID %d", id)
	}

	c.debugLogArgf("%s#%d", o.iface.Name, id)
	return o, args, nil
}

func (c *Connection) UnmarshalNewID(
	iface *Interface, version uint32, args []byte,
) (*Object, []byte, error) {
	if len(args) < 4 {
		return nil, nil, errTooShort
	}

	var id uint32
	id, args = binary.NativeEndian.Uint32(args), args[4:]

	if iface == nil {
		var name string
		var err error

		name, args, err = c.unmarshalString(args)
		if err != nil {
			return nil, nil, err
		}
		if iface = c.ifaces(name); iface == nil {
			return nil, nil, fmt.Errorf("unknown interface %s", name)
		}

		version, args, err = c.unmarshalUint(args)
		if err != nil {
			return nil, nil, err
		}
	}

	o := c.insertServerObject(id, iface, version)
	c.debugLogArgf("new id %s#%d", iface.Name, id)

	return o, args, nil
}

func (c *Connection) UnmarshalFD(fds []int) (int, []int, error) {
	if len(fds) < 1 {
		return 0, nil, errNotEnoughFDs
	}

	fd := fds[0]
	c.debugLogArgf("fd %d", fd)

	return fds[0], fds[1:], nil
}

func (c *Connection) UnmarshalEnd(args []byte) error {
	if len(args) > 0 {
		return errTooLong
	}
	return nil
}

func (c *Connection) unmarshalUint(args []byte) (uint32, []byte, error) {
	if len(args) < 4 {
		return 0, nil, errTooShort
	}

	v := binary.NativeEndian.Uint32(args)
	return v, args[4:], nil
}

func (c *Connection) unmarshalString(args []byte) (string, []byte, error) {
	if len(args) < 4 {
		return "", nil, errTooShort
	}
	var size int
	size, args = int(binary.NativeEndian.Uint32(args)), args[4:]

	var v string
	if size > 0 {
		aligned := size + (-size)&3
		if len(args) < aligned {
			return "", nil, errTooShort
		}
		v = string(args[:size-1]) // Drop null terminator
		args = args[aligned:]
	}

	return v, args, nil
}
