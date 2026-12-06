package wlcl

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

// TestConnectByName checks that Connect dials the display it is given, not
// the one in WAYLAND_DISPLAY.
func TestConnectByName(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv("WAYLAND_DISPLAY", "wayland-missing")
	t.Setenv("WAYLAND_SOCKET", "") // restored after the test
	os.Unsetenv("WAYLAND_SOCKET")

	for _, name := range []string{"wayland-test", filepath.Join(dir, "abs-test")} {
		path := name
		if !filepath.IsAbs(name) {
			path = filepath.Join(dir, name)
		}
		l, err := net.Listen("unix", path)
		if err != nil {
			t.Fatal(err)
		}
		accepted := make(chan net.Conn, 1)
		go func() {
			c, err := l.Accept()
			if err == nil {
				accepted <- c
			}
			close(accepted)
		}()

		conn, err := Connect(t.Context(), name)
		if err != nil {
			t.Fatalf("Connect(%q): %v", name, err)
		}
		if c := <-accepted; c == nil {
			t.Errorf("Connect(%q) did not reach its socket", name)
		} else {
			c.Close()
		}
		conn.Close()
		l.Close()
	}
}
