// SPDX-License-Identifier: AGPL-3.0-only

package platform

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
)

// systemdFirstFD is the first file descriptor that systemd passes (SD_LISTEN_FDS_START).
const systemdFirstFD = 3

// TakeSystemdSockets sets Listener and HTTPListener to the sockets that systemd passes to this
// process (socket activation, sd_listen_fds(3)), which stay open while the service restarts, so
// that no connection is refused meanwhile. listen and httpListen are the addresses that the
// process would listen on, httpListen "" when it opens no plain HTTP port next to HTTPS; each
// socket is the one whose port it has. A process that is passed no socket keeps opts as it is.
func (opts *ServeOptions) TakeSystemdSockets(listen, httpListen string) error {
	pid, fds := os.Getenv("LISTEN_PID"), os.Getenv("LISTEN_FDS")
	// Not for the processes that this one starts.
	for _, name := range []string{"LISTEN_PID", "LISTEN_FDS", "LISTEN_FDNAMES"} {
		_ = os.Unsetenv(name)
	}
	if pid != strconv.Itoa(os.Getpid()) {
		return nil
	}
	n, err := strconv.Atoi(fds)
	if err != nil || n < 0 {
		return fmt.Errorf("systemd sockets: LISTEN_FDS is %q", fds)
	}
	files := make([]*os.File, n)
	for i := range files {
		files[i] = os.NewFile(uintptr(systemdFirstFD+i), "systemd socket "+strconv.Itoa(i))
	}
	return opts.takeSockets(files, listen, httpListen)
}

// takeSockets is TakeSystemdSockets for files, which it closes.
func (opts *ServeOptions) takeSockets(files []*os.File, listen, httpListen string) (err error) {
	var taken []net.Listener
	defer func() {
		for _, f := range files {
			_ = f.Close() // a listener has its own copy
		}
		if err != nil {
			for _, ln := range taken {
				_ = ln.Close()
			}
		}
	}()
	var ln, httpLn net.Listener
	for _, f := range files {
		l, err := net.FileListener(f)
		if err != nil {
			return fmt.Errorf("systemd sockets: %w", err)
		}
		taken = append(taken, l)
		switch addr := l.Addr().String(); {
		case ln == nil && samePort(addr, listen):
			ln = l
		case httpLn == nil && samePort(addr, httpListen):
			httpLn = l
		default:
			return fmt.Errorf("systemd sockets: %s is not the port of listen (%q) or tls_http_listen (%q), or is passed twice", addr, listen, httpListen)
		}
	}
	if ln == nil && httpLn != nil {
		return errors.New("systemd sockets: tls_http_listen is passed without listen")
	}
	if ln != nil {
		opts.Listener = ln
	}
	if httpLn != nil {
		opts.HTTPListener = httpLn
	}
	return nil
}

// samePort reports whether the addresses a and b name the same port.
func samePort(a, b string) bool {
	_, pa, errA := net.SplitHostPort(a)
	_, pb, errB := net.SplitHostPort(b)
	return errA == nil && errB == nil && pa == pb
}
