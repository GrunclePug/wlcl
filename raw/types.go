package raw

// Marker is a zero-sized type that is used to differentiate typed Wayland
// objects. It also helps gopls to provide better suggestions.
type Marker[T any] struct{}

// NullString is a string that can be null.
type NullString struct {
	String string
	Valid  bool
}

// Size returns the size of [NullString] in bytes, including the null terminator,
// or 0 if it's null.
func (n NullString) Size() int {
	if n.Valid {
		return len(n.String) + 1
	}
	return 0
}
