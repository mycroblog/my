// SPDX-License-Identifier: AGPL-3.0-only

package nats_test

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// server is a core NATS server in the test's process: it speaks the client protocol (INFO,
// CONNECT, PING, PONG, SUB, UNSUB, PUB, HPUB, MSG, HMSG) on a local port, routes a message to the
// subscriptions whose subject is the message's, and keeps its port when it starts again. It
// knows no wildcards, queue groups, accounts, TLS, or authentication, none of which the Bus uses
// in these tests.
type server struct {
	mu     sync.Mutex
	ln     net.Listener
	port   int
	nextID uint64
	conns  map[*serverConn]struct{}
	wg     sync.WaitGroup
}

// serverConn is a client connection of the server.
type serverConn struct {
	id   uint64
	nc   net.Conn
	wmu  sync.Mutex // serializes the writes to nc
	subs map[string]string
}

// startServer starts a server on a free local port and stops it when t ends.
func startServer(t *testing.T) *server {
	t.Helper()
	s := &server{}
	s.start(t)
	t.Cleanup(s.stop)
	return s
}

// start starts the server, on the port of its previous start if any.
func (s *server) start(t *testing.T) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(s.port)))
	if err != nil {
		t.Fatal(err)
	}
	s.ln, s.port, s.conns = ln, ln.Addr().(*net.TCPAddr).Port, map[*serverConn]struct{}{}
	s.wg.Add(1)
	go s.accept(ln)
}

// stop closes the listener and every connection, as a server that goes down, and waits for
// the server's goroutines.
func (s *server) stop() {
	s.mu.Lock()
	if s.ln != nil {
		_ = s.ln.Close()
		s.ln = nil
	}
	for c := range s.conns {
		_ = c.nc.Close()
	}
	s.mu.Unlock()
	s.wg.Wait()
}

func (s *server) url() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fmt.Sprintf("nats://127.0.0.1:%d", s.port)
}

func (s *server) accept(ln net.Listener) {
	defer s.wg.Done()
	for {
		nc, err := ln.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		if s.ln != ln { // stopped meanwhile
			s.mu.Unlock()
			_ = nc.Close()
			return
		}
		s.nextID++
		c := &serverConn{id: s.nextID, nc: nc, subs: map[string]string{}}
		s.conns[c] = struct{}{}
		s.wg.Add(1)
		s.mu.Unlock()
		go s.serve(c)
	}
}

func (s *server) serve(c *serverConn) {
	defer s.wg.Done()
	defer func() {
		_ = c.nc.Close()
		s.mu.Lock()
		delete(s.conns, c)
		s.mu.Unlock()
	}()
	info := fmt.Sprintf(`INFO {"server_id":"TEST","server_name":"test","version":"2.10.0","proto":1,"go":"go","host":"127.0.0.1","port":%d,"headers":true,"max_payload":1048576,"client_id":%d}`+"\r\n", s.port, c.id)
	if !c.write([]byte(info)) {
		return
	}
	r := bufio.NewReader(c.nc)
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		switch strings.ToUpper(f[0]) {
		case "CONNECT", "PONG":
		case "PING":
			if !c.write([]byte("PONG\r\n")) {
				return
			}
		case "SUB": // SUB <subject> [queue] <sid>
			if len(f) < 3 {
				return
			}
			s.mu.Lock()
			c.subs[f[len(f)-1]] = f[1]
			s.mu.Unlock()
		case "UNSUB": // UNSUB <sid> [max]: a maximum is not supported, and keeps the subscription
			if len(f) == 2 {
				s.mu.Lock()
				delete(c.subs, f[1])
				s.mu.Unlock()
			}
		case "PUB": // PUB <subject> [reply] <size>
			size, err := strconv.Atoi(f[len(f)-1])
			if err != nil || len(f) < 3 {
				return
			}
			payload := make([]byte, size+2)
			if _, err := io.ReadFull(r, payload); err != nil {
				return
			}
			reply := ""
			if len(f) == 4 {
				reply = f[2] + " "
			}
			s.route(f[1], func(sid string) string {
				return fmt.Sprintf("MSG %s %s %s%d\r\n", f[1], sid, reply, size)
			}, payload)
		case "HPUB": // HPUB <subject> [reply] <header size> <total size>
			if len(f) < 4 {
				return
			}
			total, err := strconv.Atoi(f[len(f)-1])
			if err != nil {
				return
			}
			payload := make([]byte, total+2)
			if _, err := io.ReadFull(r, payload); err != nil {
				return
			}
			reply := ""
			if len(f) == 5 {
				reply = f[2] + " "
			}
			s.route(f[1], func(sid string) string {
				return fmt.Sprintf("HMSG %s %s %s%s %d\r\n", f[1], sid, reply, f[len(f)-2], total)
			}, payload)
		default:
			_ = c.write([]byte("-ERR 'Unknown Protocol Operation'\r\n"))
			return
		}
	}
}

// route sends payload, which ends with CRLF, to every subscription to subject, under the head
// that head returns for the subscription's sid.
func (s *server) route(subject string, head func(sid string) string, payload []byte) {
	type delivery struct {
		c   *serverConn
		sid string
	}
	var to []delivery
	s.mu.Lock()
	for c := range s.conns {
		for sid, sub := range c.subs {
			if sub == subject {
				to = append(to, delivery{c, sid})
			}
		}
	}
	s.mu.Unlock()
	for _, d := range to {
		d.c.write(append([]byte(head(d.sid)), payload...))
	}
}

// write writes b to the connection and reports whether it could.
func (c *serverConn) write(b []byte) bool {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_, err := c.nc.Write(b)
	return err == nil
}

// subscribed returns the open connections that subscribe to subject.
func (s *server) subscribed(subject string) []*serverConn {
	s.mu.Lock()
	defer s.mu.Unlock()
	var conns []*serverConn
	for c := range s.conns {
		for _, sub := range c.subs {
			if sub == subject {
				conns = append(conns, c)
				break
			}
		}
	}
	return conns
}

// subscribers returns the number of open connections that subscribe to subject.
func (s *server) subscribers(t *testing.T, subject string) int {
	t.Helper()
	return len(s.subscribed(subject))
}

// dropSubscribers drops the connections that subscribe to subject, and only those.
func (s *server) dropSubscribers(t *testing.T, subject string) {
	t.Helper()
	conns := s.subscribed(subject)
	if len(conns) == 0 {
		t.Fatal("no subscribed connection to drop")
	}
	for _, c := range conns {
		_ = c.nc.Close()
	}
}
