package wlcl

import (
	"hazelnut.eclair.cafe/wlcl/raw"
)

type Object = *raw.Object

type NullString = raw.NullString

func NewNullString(v string) NullString {
	return NullString{
		String: v,
		Valid:  true,
	}
}
