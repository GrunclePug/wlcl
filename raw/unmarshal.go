package raw

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

var (
	errTooShort       = errors.New("message is too short")
	errTooLong        = errors.New("message is too long")
	errNotEnoughFDs   = errors.New("not enough file descriptors")
	errUnexpectedNull = errors.New("unexpected null")
)

// UnmarshalInt unmarshals an int32 argument.
func (c *Connection) UnmarshalInt(args []byte) (int32, []byte, error) {
	if len(args) < 4 {
		return 0, nil, errTooShort
	}

	v := int32(binary.NativeEndian.Uint32(args))
	c.debugLogArgf("%d", v)

	return v, args[4:], nil
}

// UnmarshalUint unmarshals a uint32 argument.
func (c *Connection) UnmarshalUint(args []byte) (uint32, []byte, error) {
	v, args, err := c.unmarshalUint(args)
	if err != nil {
		return 0, nil, err
	}

	c.debugLogArgf("%d", v)
	return v, args, nil
}

// UnmarshalFixed unmarshals a fixed argument.
func (c *Connection) UnmarshalFixed(args []byte) (float32, []byte, error) {
	if len(args) < 4 {
		return 0, nil, errTooShort
	}

	v := float32(float64(int32(binary.NativeEndian.Uint32(args))) / 256)
	c.debugLogArgf("%f", v)

	return v, args[4:], nil
}

// UnmarshalArray unmarshals an array argument. The array is a copy: args is
// part of the read buffer, which the next read overwrites.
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

	v := bytes.Clone(args[:size])
	c.debugLogArgf("array%v", v)

	return v, args[aligned:], nil
}

// UnmarshalString unmarshals a string argument.
func (c *Connection) UnmarshalString(args []byte) (string, []byte, error) {
	v, args, err := c.unmarshalNullString(args)
	if err != nil {
		return "", nil, err
	} else if !v.Valid {
		return "", nil, errUnexpectedNull
	}

	c.debugLogArgf("%q", v.String)
	return v.String, args, nil
}

// UnmarshalNullString unmarshals a nullable (allow-null="true") string argument.
func (c *Connection) UnmarshalNullString(args []byte) (NullString, []byte, error) {
	v, args, err := c.unmarshalNullString(args)
	if err != nil {
		return NullString{}, nil, err
	}

	if v.Valid {
		c.debugLogArgf("%q", v.String)
	} else {
		c.debugLogArgf("nil")
	}
	return v, args, nil
}

// UnmarshalObject unmarshals an object argument.
func (c *Connection) UnmarshalObject(args []byte) (*Object, []byte, error) {
	o, args, err := c.unmarshalObject(args)
	if err != nil {
		return nil, nil, err
	} else if o == nil {
		return nil, nil, errUnexpectedNull
	}

	c.debugLogArgf("%s#%d", o.iface.Name, o.id)
	return o, args, nil
}

// UnmarshalNullObject unmarshals a nullable (allow-null="true") object argument.
func (c *Connection) UnmarshalNullObject(args []byte) (*Object, []byte, error) {
	o, args, err := c.unmarshalObject(args)
	if err != nil {
		return nil, nil, err
	} else if o == nil {
		c.debugLogArgf("nil")
		return nil, args, nil
	}

	c.debugLogArgf("%s#%d", o.iface.Name, o.id)
	return o, args, nil
}

// UnmarshalNewID unmarshals a new_id argument. iface can be nil, in which case
// version is ignored and the relevant information is read from args.
func (c *Connection) UnmarshalNewID(iface *Interface, version uint32, args []byte) (*Object, []byte, error) {
	if len(args) < 4 {
		return nil, nil, errTooShort
	}

	var id uint32
	id, args = binary.NativeEndian.Uint32(args), args[4:]

	if iface == nil {
		var name NullString
		var err error

		name, args, err = c.unmarshalNullString(args)
		if err != nil {
			return nil, nil, err
		} else if !name.Valid {
			return nil, nil, errUnexpectedNull
		}

		if iface = c.ifaces(name.String); iface == nil {
			return nil, nil, fmt.Errorf("unknown interface %s", name.String)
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

// UnmarshalFD unmarshals a fd argument.
func (c *Connection) UnmarshalFD(fds []int) (int, []int, error) {
	if len(fds) < 1 {
		return 0, nil, errNotEnoughFDs
	}

	fd := fds[0]
	c.debugLogArgf("fd %d", fd)

	return fds[0], fds[1:], nil
}

// UnmarshalEnd ensures there is no extra data left.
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

func (c *Connection) unmarshalNullString(args []byte) (NullString, []byte, error) {
	if len(args) < 4 {
		return NullString{}, nil, errTooShort
	}
	var size int
	size, args = int(binary.NativeEndian.Uint32(args)), args[4:]

	if size == 0 {
		return NullString{}, args, nil
	}

	var v string
	if size > 0 {
		aligned := size + (-size)&3
		if len(args) < aligned {
			return NullString{}, nil, errTooShort
		}
		v = string(args[:size-1]) // Drop null terminator
		args = args[aligned:]
	}

	return NullString{
		String: v,
		Valid:  true,
	}, args, nil
}

func (c *Connection) unmarshalObject(args []byte) (*Object, []byte, error) {
	if len(args) < 4 {
		return nil, nil, errTooShort
	}

	var id uint32
	id, args = binary.NativeEndian.Uint32(args), args[4:]

	if id == 0 {
		return nil, args, nil
	}

	o := c.getObject(id)
	if o == nil {
		return nil, nil, fmt.Errorf("unknown object ID %d", id)
	}

	return o, args, nil
}
