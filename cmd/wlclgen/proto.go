package main

import "fmt"

const (
	typeInt    = "int"
	typeUint   = "uint"
	typeFixed  = "fixed"
	typeArray  = "array"
	typeString = "string"
	typeObject = "object"
	typeNewID  = "new_id"
	typeFD     = "fd"
)

type Protocol struct {
	Copyright  string       `xml:"copyright"`
	Interfaces []*Interface `xml:"interface"`

	path string
}

type Interface struct {
	Name        string     `xml:"name,attr"`
	Description string     `xml:"description"`
	Requests    []*Message `xml:"request"`
	Events      []*Message `xml:"event"`
	Enums       []*Enum    `xml:"enum"`

	ident string
}

type Message struct {
	Name        string `xml:"name,attr"`
	Type        string `xml:"type,attr"`
	Description string `xml:"description"`
	Args        []*Arg `xml:"arg"`

	ident string
}

type Arg struct {
	Name      string `xml:"name,attr"`
	Type      string `xml:"type,attr"`
	Interface string `xml:"interface,attr"`
	AllowNull bool   `xml:"allow-null,attr"`

	ident      string
	ifaceIdent string
}

type Enum struct {
	Name        string   `xml:"name,attr"`
	Description string   `xml:"description"`
	Entries     []*Entry `xml:"entry"`

	ident string
}

type Entry struct {
	Name        string `xml:"name,attr"`
	Description string `xml:"description"`
	Value       string `xml:"value,attr"`

	ident string
}

func convertType(arg *Arg, forUnmarshalling bool) string {
	switch arg.Type {
	case typeInt:
		return "int32"
	case typeUint:
		return "uint32"
	case typeFixed:
		return "float32"
	case typeString:
		if arg.AllowNull {
			if forUnmarshalling {
				return "wlcl.NullString"
			}
			return "raw.NullString"
		}
		return "string"
	case typeObject, typeNewID:
		if forUnmarshalling && arg.Interface != "" {
			return arg.ifaceIdent
		}
		return "wlcl.Object"
	case typeArray:
		return "[]byte"
	case typeFD:
		return "int"
	default:
		panic(fmt.Sprintf("unknown argument type %q", arg.Type))
	}
}
