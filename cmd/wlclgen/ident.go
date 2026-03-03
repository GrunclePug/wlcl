package main

import (
	"go/token"
	"strings"
	"unicode"
	"unicode/utf8"
)

var forbiddenIdents = map[string]struct{}{
	// Packages
	"context": {},
	"fmt":     {},
	"wlcl":    {},
	"raw":     {},

	// Function variables
	"o":        {},
	"op":       {},
	"args":     {},
	"fds":      {},
	"err":      {},
	"conn":     {},
	"ctx":      {},
	"userData": {},

	// Package variables
	"paddedSize": {},
}

func initMessage(msg *Message) {
	msg.ident = toUpperIdent(msg.Name)
	for _, arg := range msg.Args {
		arg.ident = toLowerIdent(arg.Name)
		arg.ifaceIdent = toUpperIdent(arg.Interface)
	}
}

func initEnum(enum *Enum) {
	enum.ident = toUpperIdent(enum.Name)
	for _, entry := range enum.Entries {
		entry.ident = toUpperIdent(entry.Name)
	}
}

func initInterface(iface *Interface) {
	iface.ident = toUpperIdent(iface.Name)

	for _, request := range iface.Requests {
		initMessage(request)
	}
	for _, event := range iface.Events {
		initMessage(event)
	}
	for _, enum := range iface.Enums {
		initEnum(enum)
	}
}

func initProtocol(proto *Protocol, path string) {
	for _, iface := range proto.Interfaces {
		initInterface(iface)
	}
	proto.path = path
}

func toUpperIdent(name string) string {
	return toIndent(name, false)
}

func toLowerIdent(name string) string {
	return toIndent(name, true)
}

func toIndent(name string, lower bool) string {
	var sb strings.Builder
	for word := range strings.SplitSeq(name, "_") {
		if word == "" {
			continue
		}

		if lower && sb.Len() == 0 {
			sb.WriteString(word)
		} else {
			r, sz := utf8.DecodeRuneInString(word)
			sb.WriteRune(unicode.ToUpper(r))
			sb.WriteString(word[sz:])
		}
	}

	ident := sb.String()
	if _, ok := forbiddenIdents[ident]; ok || token.Lookup(ident).IsKeyword() {
		ident += "_"
	}
	return ident
}
