package main

import (
	"bytes"
	"fmt"
	"io"
)

func write(w io.Writer, s string) {
	_, _ = fmt.Fprint(w, s)
}

func writef(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}

func writeLnf(w io.Writer, format string, args ...any) {
	writef(w, format, args...)
	_, _ = fmt.Fprintln(w)
}

func writeDescription(w *bytes.Buffer, desc string) {
	if desc == "" {
		return
	}
	writeLnf(w, `/*`)
	writeLnf(w, `%s`, desc)
	writeLnf(w, `*/`)
}
