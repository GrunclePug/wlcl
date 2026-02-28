package wlcl

import (
	"hazelnut.eclair.cafe/wlcl/raw"
)

// Object represents a Wayland object without type information. Use As from
// generated code to get a typed object.
type Object = *raw.Object

// NullString is nullable string. Zero value represents null.
type NullString struct {
	String string
	Valid  bool
}

// NewNullString creates a non-null nullable string.
func NewNullString(v string) NullString {
	return NullString{
		String: v,
		Valid:  true,
	}
}
