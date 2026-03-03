package main

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"unicode"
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

func writeText(w *bytes.Buffer, text string) {
	if text == "" {
		return
	}
	lines := strings.Split(text, "\n")

	// Trim empty lines
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return
	}

	// Detect indentation
	indent := max(0, strings.IndexFunc(lines[0], func(r rune) bool {
		return !unicode.IsSpace(r)
	}))

	for _, line := range lines {
		if len(line) > indent {
			line = line[indent:]
		}
		writeLnf(w, "// %s", line)
	}
}
