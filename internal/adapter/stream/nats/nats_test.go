// SPDX-License-Identifier: AGPL-3.0-only

package nats_test

import (
	"bytes"
	"context"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	streamnats "github.com/mycroblog/my/internal/adapter/stream/nats"
	"github.com/mycroblog/my/internal/app/stream"
	"github.com/mycroblog/my/pkg/testkit/streamtest"
)

// timeout bounds each wait of these tests for a payload, for Broken, or for the server.
const timeout = 10 * time.Second

// The contract on a NATS server in the test's process (server_test.go) needs neither Docker nor
// a server.
// Break drops the connections that subscribe to the Buses' subject: the listeners' own, and
// not the publishing connection.
func TestStreamBusContract(t *testing.T) {
	streamtest.StreamBusContract(t, func(t *testing.T) streamtest.StreamBus {
		s := startServer(t)
		subject := streamnats.Subject("my.")
		return streamtest.StreamBus{
			NewBus:      func(t *testing.T) stream.Bus { return newBus(t, s.url(), "my.", 0) },
			Unreachable: unreachable,
			Break:       func(t *testing.T) { s.dropSubscribers(t, subject) },
			Resources:   func(t *testing.T) int { return s.subscribers(t, subject) },
		}
	})
}

// The contract with a Break that shuts the server down and starts it again on its port: every
// connection drops, the publishing one included, which reconnects.
func TestStreamBusContractServerRestart(t *testing.T) {
	streamtest.StreamBusContract(t, func(t *testing.T) streamtest.StreamBus {
		s := startServer(t)
		return streamtest.StreamBus{
			NewBus: func(t *testing.T) stream.Bus { return newBus(t, s.url(), "my.", 0) },
			Break: func(t *testing.T) {
				s.stop()
				s.start(t)
			},
		}
	})
}

// Relays on Buses of one server carry each other's signals.
func TestStreamBrokerContractRelay(t *testing.T) {
	streamtest.StreamBrokerContract(t, func(t *testing.T, o stream.HubOptions) streamtest.StreamBroker {
		s := startServer(t)
		local := stream.NewRelay(newBus(t, s.url(), "my.", 0), stream.RelayOptions{Hub: o})
		remote := stream.NewRelay(newBus(t, s.url(), "my.", 0), stream.RelayOptions{})
		for _, r := range []*stream.Relay{local, remote} {
			t.Cleanup(func() {
				if err := r.Close(context.Background()); err != nil {
					t.Errorf("Close: %v", err)
				}
			})
		}
		return streamtest.StreamBroker{
			Publisher: local, Subscriber: local, Remote: remote,
			Break: func(t *testing.T) { s.dropSubscribers(t, streamnats.Subject("my.")) },
		}
	})
}

// Buses with different subject prefixes on one server do not receive each other's payloads.
func TestBusesAreSeparate(t *testing.T) {
	s := startServer(t)
	a, b := newBus(t, s.url(), "a.", 0), newBus(t, s.url(), "b.", 0)
	gotA, gotB := make(chan []byte, 4), make(chan []byte, 4)
	listen(t, a, func(p []byte) { gotA <- p })
	listen(t, b, func(p []byte) { gotB <- p })
	send(t, a, []byte("for a"))
	send(t, b, []byte("for b"))
	// The payloads of one sender arrive in order, so each listener's first is its own, if the
	// other's reached it at all; the second payload of each sender shows the first was not lost.
	send(t, a, []byte("a again"))
	send(t, b, []byte("b again"))
	for name, c := range map[string]struct {
		got  chan []byte
		want []string
	}{"a": {gotA, []string{"for a", "a again"}}, "b": {gotB, []string{"for b", "b again"}}} {
		for _, want := range c.want {
			select {
			case p := <-c.got:
				if string(p) != want {
					t.Errorf("%s's listener received %q; want %q, only %s's payloads", name, p, want, name)
				}
			case <-time.After(timeout):
				t.Fatalf("%s's listener did not receive %q", name, want)
			}
		}
	}
}

// A listener whose own connection drops, or whose server goes down, closes Broken, and the next
// Listen of its Bus receives again.
func TestListenerBreaks(t *testing.T) {
	subject := streamnats.Subject("my.")
	for _, tc := range []struct {
		name string
		// cut breaks the listener; it returns what restores the server, if anything.
		cut func(t *testing.T, s *server) func()
	}{
		{"its connection dropped", func(t *testing.T, s *server) func() {
			// Only the listener's connection subscribes: the publishing one stays open.
			if n := s.subscribers(t, subject); n != 1 {
				t.Fatalf("subscribed connections = %d, want 1", n)
			}
			s.dropSubscribers(t, subject)
			return func() {}
		}},
		{"the server down", func(t *testing.T, s *server) func() {
			s.stop()
			return func() { s.start(t) }
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := startServer(t)
			listening, sending := newBus(t, s.url(), "my.", 0), newBus(t, s.url(), "my.", 0)
			send(t, sending, []byte("before")) // the publishing connection is open before the break
			l := listen(t, listening, func([]byte) {})
			select {
			case <-l.Broken():
				t.Fatal("Broken is closed before the listener broke")
			default:
			}
			restore := tc.cut(t, s)
			select {
			case <-l.Broken():
			case <-time.After(timeout):
				t.Fatal("Broken was not closed after the listener was cut")
			}
			restore()
			closeListener(t, l) // what is left may be gone already: an error is fine

			after := []byte("after the break")
			arrived := make(chan struct{}, 1)
			listen(t, listening, func(p []byte) {
				if bytes.Equal(p, after) {
					select {
					case arrived <- struct{}{}:
					default:
					}
				}
			})
			send(t, sending, after)
			select {
			case <-arrived:
			case <-time.After(timeout):
				t.Fatal("the next Listen after the break did not receive the payload")
			}
		})
	}
}

// A listener that falls behind its pending limit closes Broken, receives nothing after it, and
// the next Listen of its Bus receives again. receive is slow, not stuck: it holds the first
// payload until the server has routed the whole burst, and the stream.Bus port lets Broken wait
// for a receive in progress.
func TestSlowConsumerBreaks(t *testing.T) {
	s := startServer(t)
	listening, sending, probing := newBus(t, s.url(), "my.", 1), newBus(t, s.url(), "my.", 0), newBus(t, s.url(), "my.", 0)

	release := make(chan struct{})
	var unblock sync.Once
	var broken atomic.Bool
	var calls, late atomic.Int32
	l := listen(t, listening, func([]byte) {
		calls.Add(1)
		if broken.Load() {
			late.Add(1)
		}
		<-release
	})
	t.Cleanup(func() { unblock.Do(func() { close(release) }) }) // before the listener's Close

	// The probe, on a connection of its own, receives the burst's last payload once the server
	// has sent the whole burst to the slow listener's connection too.
	last := []byte("the burst's last")
	routed := make(chan struct{}, 1)
	probe := listen(t, probing, func(p []byte) {
		if bytes.Equal(p, last) {
			select {
			case routed <- struct{}{}:
			default:
			}
		}
	})

	// The first payload holds receive; the second fills the pending limit of one; the client
	// drops the rest, as a slow consumer.
	for i := range 64 {
		send(t, sending, []byte("burst "+strings.Repeat("x", i)))
	}
	send(t, sending, last)
	select {
	case <-routed:
	case <-time.After(timeout):
		t.Fatal("the probe did not receive the burst")
	}
	unblock.Do(func() { close(release) })
	select {
	case <-l.Broken():
	case <-time.After(timeout):
		t.Fatalf("Broken was not closed for a slow consumer (receive called %d times)", calls.Load())
	}
	broken.Store(true)
	select {
	case <-probe.Broken():
		t.Error("the probe, which kept up, broke too")
	default:
	}
	closeListener(t, l)

	// A new listener receives the next payload; by then the broken one would have received it too.
	after := []byte("after the slow consumer")
	arrived := make(chan struct{}, 1)
	listen(t, listening, func(p []byte) {
		if bytes.Equal(p, after) {
			select {
			case arrived <- struct{}{}:
			default:
			}
		}
	})
	send(t, sending, after)
	select {
	case <-arrived:
	case <-time.After(timeout):
		t.Fatal("the next Listen after a slow consumer did not receive the payload")
	}
	if n := late.Load(); n > 0 {
		t.Errorf("the slow listener received %d payloads after Broken closed", n)
	}
}

// New checks its options without connecting: a Bus of an unreachable server is created.
func TestNew(t *testing.T) {
	const password = "s3cret-pw"
	for _, tc := range []struct {
		name string
		opts streamnats.Options
		ok   bool
	}{
		{"an unreachable server", streamnats.Options{URL: "nats://127.0.0.1:1", SubjectPrefix: "my."}, true},
		{"the default prefix and pending limit", streamnats.Options{URL: "nats://nats.invalid:4222"}, true},
		{"no URL", streamnats.Options{SubjectPrefix: "my."}, false},
		{"a URL of another scheme", streamnats.Options{URL: "http://user:" + password + "@nats:4222", SubjectPrefix: "my."}, false},
		{"a wildcard prefix", streamnats.Options{URL: "nats://user:" + password + "@nats:4222", SubjectPrefix: "my.*."}, false},
		{"a missing CA file", streamnats.Options{URL: "tls://user:" + password + "@nats:4222", TLSCAFile: t.TempDir() + "/missing.pem"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, err := streamnats.New(tc.opts)
			if tc.ok {
				if err != nil {
					t.Fatalf("New: %v", err)
				}
				if err := b.Close(); err != nil {
					t.Errorf("Close of a Bus that never connected: %v", err)
				}
				return
			}
			if err == nil {
				_ = b.Close()
				t.Fatal("New succeeded")
			}
			if strings.Contains(err.Error(), password) {
				t.Errorf("the error %q quotes the password of the URL", err)
			}
		})
	}
}

func TestSubject(t *testing.T) {
	for prefix, want := range map[string]string{"my.": "my.stream", "": "stream", "tenant-a.my.": "tenant-a.my.stream"} {
		if got := streamnats.Subject(prefix); got != want {
			t.Errorf("Subject(%q) = %q, want %q", prefix, got, want)
		}
	}
}

// A prefix passes when it makes Subject a literal subject.
func TestCheckSubjectPrefix(t *testing.T) {
	for _, prefix := range []string{"my.", "x", "", "tenant-a.my.", "my_1-a."} {
		if err := streamnats.CheckSubjectPrefix(prefix); err != nil {
			t.Errorf("CheckSubjectPrefix(%q) = %v, want nil", prefix, err)
		}
	}
	for _, prefix := range []string{
		".", ".my.", "my..", "..", // empty tokens
		"*.", "my.*.", ">.", "my.>.", // wildcard tokens
		"my .", " my.", "my\t.", "my\n.", "my\x00.", "my\x7f.", // white space and control characters
	} {
		if err := streamnats.CheckSubjectPrefix(prefix); err == nil {
			t.Errorf("CheckSubjectPrefix(%q) = nil, want an error", prefix)
		}
	}
}

// A URL passes when it is nats or tls, with a host and no path, query or fragment; an error
// never quotes the URL, which may carry a password.
func TestCheckURL(t *testing.T) {
	const password = "s3cret-pw"
	for _, raw := range []string{
		"nats://127.0.0.1:4222",
		"nats://nats",
		"tls://nats.example.org:4222",
		"nats://user:" + password + "@nats:4222",
		"nats://" + password + "@nats:4222",
		"nats://nats:4222/",
		"nats://nats-1:4222,nats://nats-2:4222,tls://nats-3:4222",
	} {
		if err := streamnats.CheckURL(raw); err != nil {
			t.Errorf("CheckURL(%q) = %v, want nil", raw, err)
		}
	}
	for _, raw := range []string{
		"",
		"nats-1:4222",
		"http://user:" + password + "@nats:4222",
		"ws://user:" + password + "@nats:4222",
		"nats://user:" + password + "@",
		"nats://user:" + password + "@:4222",
		"nats:///" + password,
		"nats://user:" + password + "@nats:4222/my",
		"nats://user:" + password + "@nats:4222?name=my",
		"nats://user:" + password + "@nats:4222#my",
		"nats://nats-1:4222,http://user:" + password + "@nats-2:4222",
	} {
		err := streamnats.CheckURL(raw)
		if err == nil {
			t.Errorf("CheckURL(%q) = nil, want an error", raw)
			continue
		}
		if strings.Contains(err.Error(), password) {
			t.Errorf("CheckURL(%q) = %q, which quotes the URL", raw, err)
		}
	}
}

// newBus returns a Bus of the server at url and closes it when t ends; pending zero is the default.
func newBus(t *testing.T, url, prefix string, pending int) *streamnats.Bus {
	t.Helper()
	b, err := streamnats.New(streamnats.Options{URL: url, SubjectPrefix: prefix, Name: t.Name(), PendingMessages: pending})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := b.Close(); err != nil {
			t.Errorf("Close of the Bus: %v", err)
		}
	})
	return b
}

// unreachable returns a Bus of a local port that nothing listens on.
func unreachable(t *testing.T) stream.Bus {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	return newBus(t, "nats://"+addr, "my.", 0)
}

// listen opens a listener of b and closes it when t ends.
func listen(t *testing.T, b stream.Bus, receive func([]byte)) stream.Listener {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	defer cancel()
	l, err := b.Listen(ctx, receive)
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		_ = l.Close(ctx)
	})
	return l
}

// closeListener closes l, and fails the test if Close does not return by its deadline; an
// error is fine, as what is left of a broken listener may be gone already.
func closeListener(t *testing.T, l stream.Listener) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	defer cancel()
	_ = l.Close(ctx)
	if ctx.Err() != nil {
		t.Fatal("Close of a broken listener did not return by its deadline")
	}
}

func send(t *testing.T, b stream.Bus, p []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	defer cancel()
	if err := b.Send(ctx, p); err != nil {
		t.Fatalf("Send: %v", err)
	}
}
