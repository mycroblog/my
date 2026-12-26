// SPDX-License-Identifier: AGPL-3.0-only

package platform

import (
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// socket returns a listener on a free port of the loopback and the file that systemd would pass
// for it.
func socket(t *testing.T) (*net.TCPListener, *os.File) {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	tcp, ok := ln.(*net.TCPListener)
	if !ok {
		t.Fatalf("listener is a %T", ln)
	}
	f, err := tcp.File()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return tcp, f
}

// port is the address ":<port>" of ln, as listen has it.
func port(t *testing.T, ln net.Listener) string {
	t.Helper()
	_, p, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	return ":" + p
}

func TestTakeSockets(t *testing.T) {
	t.Parallel()
	a, fileA := socket(t)
	b, fileB := socket(t)
	var opts ServeOptions
	// In the other order than the settings: the port tells them apart.
	if err := opts.takeSockets([]*os.File{fileB, fileA}, port(t, a), port(t, b)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = opts.Listener.Close(), opts.HTTPListener.Close() })
	if got, want := opts.Listener.Addr().String(), a.Addr().String(); got != want {
		t.Errorf("Listener = %s, want %s", got, want)
	}
	if got, want := opts.HTTPListener.Addr().String(), b.Addr().String(); got != want {
		t.Errorf("HTTPListener = %s, want %s", got, want)
	}
}

func TestTakeSocketsRefuses(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		listen, http func(own string) string
		want         string
	}{
		"another port":            {func(string) string { return ":1" }, func(string) string { return "" }, "is not the port of listen"},
		"the redirect port alone": {func(string) string { return ":1" }, func(own string) string { return own }, "without listen"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ln, f := socket(t)
			own := port(t, ln)
			var opts ServeOptions
			err := opts.takeSockets([]*os.File{f}, tc.listen(own), tc.http(own))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want one with %q", err, tc.want)
			}
			if opts.Listener != nil || opts.HTTPListener != nil {
				t.Error("a refused socket is kept")
			}
		})
	}
}

// TestTakeSystemdSockets checks the environment of sd_listen_fds(3) in a process of its own, to
// which the test passes a socket as systemd does.
func TestTakeSystemdSockets(t *testing.T) {
	if listen := os.Getenv("TEST_SYSTEMD_LISTEN"); listen != "" {
		var opts ServeOptions
		if err := opts.TakeSystemdSockets(listen, ""); err != nil {
			t.Fatal(err)
		}
		if _, ok := os.LookupEnv("LISTEN_FDS"); ok {
			t.Error("LISTEN_FDS is left for the processes that this one starts")
		}
		if got, want := opts.Listener != nil, os.Getenv("TEST_SYSTEMD_TAKEN") == "yes"; got != want {
			t.Errorf("socket taken = %v, want %v", got, want)
		}
		return
	}
	t.Parallel()
	for name, tc := range map[string]struct{ pid, taken string }{
		"for this process":    {"", "yes"},
		"for another process": {"1", "no"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ln, f := socket(t)
			// LISTEN_PID is the ID of the process itself, which exec keeps.
			cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c",
				`LISTEN_PID=${TEST_SYSTEMD_PID:-$$} LISTEN_FDS=1 exec "$TEST_SYSTEMD_BINARY" -test.run='^TestTakeSystemdSockets$'`)
			cmd.Env = append(os.Environ(), "TEST_SYSTEMD_BINARY="+os.Args[0], "TEST_SYSTEMD_PID="+tc.pid,
				"TEST_SYSTEMD_LISTEN="+port(t, ln), "TEST_SYSTEMD_TAKEN="+tc.taken)
			cmd.ExtraFiles = []*os.File{f}
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("%v:\n%s", err, out)
			}
		})
	}
}
