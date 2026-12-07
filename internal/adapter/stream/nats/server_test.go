// SPDX-License-Identifier: AGPL-3.0-only

package nats_test

import (
	"fmt"
	"net"
	"slices"
	"sync"
	"testing"
	"time"

	natsserver "github.com/nats-io/nats-server/v2/server"
)

// server is a real nats-server in the test's process, on a local port that it keeps when it
// starts again.
type server struct {
	mu   sync.Mutex
	srv  *natsserver.Server
	port int
}

// startServer starts a server on a free local port and stops it when t ends.
func startServer(t *testing.T) *server {
	t.Helper()
	s := &server{port: -1} // -1 picks a free port
	s.start(t)
	t.Cleanup(s.stop)
	return s
}

// start starts the server, on the port of its previous start if any.
func (s *server) start(t *testing.T) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	srv, err := natsserver.NewServer(&natsserver.Options{Host: "127.0.0.1", Port: s.port, NoLog: true, NoSigs: true})
	if err != nil {
		t.Fatal(err)
	}
	srv.Start()
	if !srv.ReadyForConnections(10 * time.Second) {
		srv.Shutdown()
		t.Fatal("nats-server did not start")
	}
	s.srv, s.port = srv, srv.Addr().(*net.TCPAddr).Port
}

// stop shuts the server down, as a server that goes down, closing every connection.
func (s *server) stop() {
	s.mu.Lock()
	srv := s.srv
	s.srv = nil
	s.mu.Unlock()
	if srv != nil {
		srv.Shutdown()
		srv.WaitForShutdown()
	}
}

func (s *server) url() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fmt.Sprintf("nats://127.0.0.1:%d", s.port)
}

// subscribed returns the IDs of the client connections that subscribe to subject.
func (s *server) subscribed(t *testing.T, subject string) []uint64 {
	t.Helper()
	s.mu.Lock()
	srv := s.srv
	s.mu.Unlock()
	if srv == nil {
		return nil
	}
	cz, err := srv.Connz(&natsserver.ConnzOptions{Subscriptions: true, Limit: 1 << 16})
	if err != nil {
		t.Fatal(err)
	}
	var ids []uint64
	for _, c := range cz.Conns {
		if slices.Contains(c.Subs, subject) {
			ids = append(ids, c.Cid)
		}
	}
	return ids
}

// subscribers returns the number of client connections that subscribe to subject.
func (s *server) subscribers(t *testing.T, subject string) int {
	t.Helper()
	return len(s.subscribed(t, subject))
}

// dropSubscribers closes the client connections that subscribe to subject.
func (s *server) dropSubscribers(t *testing.T, subject string) {
	t.Helper()
	s.mu.Lock()
	srv := s.srv
	s.mu.Unlock()
	for _, id := range s.subscribed(t, subject) {
		if err := srv.DisconnectClientByID(id); err != nil {
			t.Fatal(err)
		}
	}
}
