package main

import (
	"bytes"
	"encoding/xml"
	"go/format"
	"strings"
	"testing"
)

const fdProto = `<protocol name="test">
  <interface name="test_iface" version="1">
    <event name="none">
      <arg name="x" type="int"/>
    </event>
    <event name="one">
      <arg name="mime" type="string"/>
      <arg name="fd" type="fd"/>
    </event>
    <event name="two">
      <arg name="a" type="fd"/>
      <arg name="size" type="uint"/>
      <arg name="b" type="fd"/>
    </event>
  </interface>
</protocol>`

// TestUnmarshalFDLastAssignment checks that the generated event unmarshaller
// only stores the remaining fds when a later fd argument reads them, so the
// output has no dead assignments (staticcheck SA4006).
func TestUnmarshalFDLastAssignment(t *testing.T) {
	var p Protocol
	if err := xml.Unmarshal([]byte(fdProto), &p); err != nil {
		t.Fatal(err)
	}
	initProtocol(&p, "test.xml")

	var b bytes.Buffer
	writeHeader(&b, "proto")
	writeProtocol(&b, &p)
	writeInterfaces(&b, []Protocol{p})
	src, err := format.Source(b.Bytes())
	if err != nil {
		t.Fatalf("generated code does not format: %v", err)
	}
	out := string(src)

	for _, want := range []string{
		"if fd, _, err = conn.UnmarshalFD(fds)",
		"if a, fds, err = conn.UnmarshalFD(fds)",
		"if b, _, err = conn.UnmarshalFD(fds)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated code lacks %q", want)
		}
	}
	if n := strings.Count(out, "fds, err = conn.UnmarshalFD"); n != 1 {
		t.Errorf("%d assignments to fds from UnmarshalFD, want 1", n)
	}
}
