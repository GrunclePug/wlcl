package raw

type Marker[T any] struct{}

type NullString struct {
	String string
	Valid  bool
}

func (n NullString) Size() int {
	if n.Valid {
		return len(n.String) + 1
	}
	return 0
}
