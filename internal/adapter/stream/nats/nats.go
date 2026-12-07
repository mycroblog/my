// SPDX-License-Identifier: AGPL-3.0-only

// Package nats implements the stream.Bus port on core NATS (stream = "nats"; ADR-0050 §2). Every
// process publishes to one subject, <prefix>stream, and a listening process subscribes to it on
// a connection of its own, so that every listening process receives every payload. A NATS
// cluster routes a message only to the nodes that have a subscriber, so the fan-out spreads over
// the nodes. JetStream is not used.
//
// Core NATS is at most once: a payload published while a listener is disconnected is lost. The
// client reconnects and subscribes again by itself, which would hide that gap, so the listener's
// connection never reconnects: a lost connection closes Broken, and the next Listen subscribes on
// a new connection. The client also drops payloads when the listener falls behind its pending
// limit (a slow consumer); that too closes Broken. The connection is the listener's only resource
// on the server, so the adapter needs no stream.Sweeper.
//
// The client is nats.go (Apache-2.0), which is pure Go.
package nats

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	natsgo "github.com/nats-io/nats.go"

	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/stream"
)

// DefaultPendingMessages is the pending limit of a listener's subscription when
// Options.PendingMessages is zero: about 64 MiB of payloads of 1 KiB.
const DefaultPendingMessages = 65536

// pendingBytes bounds the bytes a listener's subscription holds whatever its message limit.
const pendingBytes = 64 << 20

// sendRetryInterval is how often Send tries again while the publishing connection reconnects.
const sendRetryInterval = 50 * time.Millisecond

// closeTimeout bounds the Close of a listener that Listen does not return, and the round trip
// that Listen and Close make when their context has no deadline.
const closeTimeout = 10 * time.Second

// Options say how to reach the server and which subject to use.
type Options struct {
	// URL is one server URL, or several separated by commas for a cluster: nats://host[:port],
	// or tls://host[:port] for TLS. A user and password (nats://user:password@host) or a token
	// (nats://token@host) go in the userinfo. Required.
	URL string
	// TLSCAFile is a PEM file of the certificate authorities that the server's TLS certificate
	// chains to; setting it requires TLS whatever the scheme. Empty uses the system roots.
	TLSCAFile string
	// CredsFile is a NATS credentials file (.creds: a user JWT and its NKey seed); empty sends
	// none.
	CredsFile string
	// SubjectPrefix starts the subject, Subject(SubjectPrefix). Buses with different prefixes on
	// one server do not receive each other's payloads.
	SubjectPrefix string
	// Name names the connections on the server (its connz monitoring), such as the process ID;
	// the adapter appends " send" or " listen".
	Name string
	// PendingMessages is the number of received payloads that a listener's subscription holds
	// before the client drops them as a slow consumer, which breaks the listener; zero or less
	// means DefaultPendingMessages.
	PendingMessages int
	// Reporter receives the panics of the Bus's goroutines (kernel.Go); nil only panics again.
	Reporter kernel.ErrorReporter
	// Logger receives the losses and recoveries of the connections; nil logs nothing.
	Logger *slog.Logger
}

// Subject returns the subject of the Buses whose subject prefix is prefix.
func Subject(prefix string) string { return prefix + "stream" }

// CheckSubjectPrefix reports whether Subject(prefix) is a literal subject: tokens separated by
// dots, none of them empty, a wildcard (* or >), or holding white space or control characters.
func CheckSubjectPrefix(prefix string) error {
	for tok := range strings.SplitSeq(Subject(prefix), ".") {
		switch {
		case tok == "":
			return errors.New("stream/nats: the subject prefix must not make an empty token (a leading dot or two dots in a row)")
		case tok == "*" || tok == ">":
			return errors.New("stream/nats: the subject prefix must not hold a wildcard token (* or >)")
		case strings.ContainsFunc(tok, func(r rune) bool { return r <= ' ' || r == 0x7f }):
			return errors.New("stream/nats: the subject prefix must not hold white space or control characters")
		}
	}
	return nil
}

// CheckURL reports whether raw is a server URL, or a comma-separated list of them, that New
// accepts. It does not connect. Its errors never quote the URL, which may carry a password.
func CheckURL(raw string) error {
	for part := range strings.SplitSeq(raw, ",") {
		u, err := url.Parse(strings.TrimSpace(part))
		if err != nil {
			if ue, ok := errors.AsType[*url.Error](err); ok {
				err = ue.Err
			}
			return fmt.Errorf("stream/nats: invalid URL: %w", err)
		}
		switch {
		case u.Scheme != "nats" && u.Scheme != "tls":
			return errors.New("stream/nats: a URL must start with nats:// or tls://")
		case u.Hostname() == "":
			return errors.New("stream/nats: a URL has no host")
		case u.Path != "" && u.Path != "/", u.RawQuery != "", u.Fragment != "":
			return errors.New("stream/nats: a URL takes no path, query, or fragment")
		}
	}
	return nil
}

// Bus is the core NATS bus. It is safe for concurrent use; Close releases its publishing
// connection.
type Bus struct {
	url      string
	subject  string
	name     string
	pending  int
	common   []natsgo.Option
	reporter kernel.ErrorReporter
	logger   *slog.Logger

	mu      sync.Mutex
	pub     *natsgo.Conn // nil until the first Send connects
	dialing *dial        // the connection of pub under way, or nil
	closed  bool
}

// dial is one connection of the publisher under way; done is closed when it ends.
type dial struct {
	done chan struct{}
	err  error
}

var _ stream.Bus = (*Bus)(nil)

// New returns the bus of opts. It checks the URL and the subject prefix and reads the TLS CA
// file, but connects only on the first Send or Listen.
func New(opts Options) (*Bus, error) {
	if opts.URL == "" {
		return nil, errors.New("stream/nats: no server URL")
	}
	if err := CheckURL(opts.URL); err != nil {
		return nil, err
	}
	if err := CheckSubjectPrefix(opts.SubjectPrefix); err != nil {
		return nil, err
	}
	var common []natsgo.Option
	if opts.TLSCAFile != "" {
		pem, err := os.ReadFile(opts.TLSCAFile)
		if err != nil {
			return nil, fmt.Errorf("stream/nats: TLS CA file: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("stream/nats: TLS CA file %s holds no PEM certificate", opts.TLSCAFile)
		}
		common = append(common, natsgo.Secure(&tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}))
	}
	if opts.CredsFile != "" {
		if _, err := os.Stat(opts.CredsFile); err != nil {
			return nil, fmt.Errorf("stream/nats: credentials file: %w", err)
		}
		// The client reads the file at each connection, so a rotated file takes effect.
		common = append(common, natsgo.UserCredentials(opts.CredsFile))
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Bus{
		url: opts.URL, subject: Subject(opts.SubjectPrefix), name: opts.Name,
		pending: positiveOr(opts.PendingMessages, DefaultPendingMessages), common: common,
		reporter: opts.Reporter, logger: logger,
	}, nil
}

// positiveOr returns v when it is positive, and def otherwise.
func positiveOr(v, def int) int {
	if v > 0 {
		return v
	}
	return def
}

// Send implements stream.Bus with a publish on the Bus's shared connection, which the first Send
// opens. The connection reconnects by itself but buffers nothing meanwhile, so that a payload is
// never held for a later moment: Send tries again until the connection is back or ctx ends. A
// publish goes to the client's write buffer, which its flusher sends at once; Send does not wait
// for the server (a round trip per payload), so a payload in the buffer when the connection drops
// is lost, which the at-most-once stream.Bus allows.
func (b *Bus) Send(ctx context.Context, payload []byte) error {
	conn, err := b.publisher(ctx)
	if err != nil {
		return err
	}
	for {
		err := conn.Publish(b.subject, payload)
		if err == nil {
			return nil
		}
		if !errors.Is(err, natsgo.ErrReconnectBufExceeded) { // the connection is not reconnecting
			return fmt.Errorf("stream/nats: publish: %w", err)
		}
		t := time.NewTimer(sendRetryInterval)
		select {
		case <-t.C:
		case <-ctx.Done():
			t.Stop()
			return fmt.Errorf("stream/nats: publish while reconnecting: %w", ctx.Err())
		}
	}
}

// publisher returns the publishing connection, opening it when there is none. The connection
// runs aside so that Send returns by ctx's deadline; one that ends late is kept for the next
// Send, or closed when the Bus closed meanwhile.
func (b *Bus) publisher(ctx context.Context) (*natsgo.Conn, error) {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil, errors.New("stream/nats: the bus is closed")
	}
	if b.pub != nil {
		conn := b.pub
		b.mu.Unlock()
		return conn, nil
	}
	d := b.dialing
	if d == nil {
		d = &dial{done: make(chan struct{})}
		b.dialing = d
		kernel.Go(context.WithoutCancel(ctx), "stream.nats.connect", b.reporter, func(context.Context) { b.connectPublisher(d) })
	}
	b.mu.Unlock()
	select {
	case <-d.done:
	case <-ctx.Done():
		return nil, fmt.Errorf("stream/nats: connect: %w", ctx.Err())
	}
	if d.err != nil {
		return nil, d.err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.pub == nil {
		return nil, errors.New("stream/nats: the bus is closed")
	}
	return b.pub, nil
}

// connectPublisher opens the publishing connection of d.
func (b *Bus) connectPublisher(d *dial) {
	opts := append(b.options(" send"),
		natsgo.MaxReconnects(-1),
		natsgo.ReconnectBufSize(-1),
		natsgo.DisconnectErrHandler(func(c *natsgo.Conn, err error) {
			if c.IsClosed() { // Close, not a loss
				return
			}
			b.logger.Warn("the NATS connection of the stream bus is lost; reconnecting", slog.Any("error", err))
		}),
		natsgo.ReconnectHandler(func(*natsgo.Conn) {
			b.logger.Info("the NATS connection of the stream bus is back")
		}),
	)
	conn, err := natsgo.Connect(b.url, opts...)
	b.mu.Lock()
	defer b.mu.Unlock()
	b.dialing = nil
	switch {
	case err != nil:
		d.err = fmt.Errorf("stream/nats: connect: %w", err)
	case b.closed:
		conn.Close()
	default:
		b.pub = conn
	}
	close(d.done)
}

// options returns the options of a new connection named with suffix.
func (b *Bus) options(suffix string) []natsgo.Option {
	opts := append([]natsgo.Option{}, b.common...)
	if b.name != "" {
		opts = append(opts, natsgo.Name(b.name+suffix))
	}
	return opts
}

// Close closes the publishing connection; the Bus sends nothing after it. Close the listeners
// first: they have connections of their own.
func (b *Bus) Close() error {
	b.mu.Lock()
	b.closed = true
	conn := b.pub
	b.pub = nil
	b.mu.Unlock()
	if conn != nil {
		conn.Close()
	}
	return nil
}

// Listen implements stream.Bus: it opens a connection of the listener's own that never
// reconnects, subscribes, and returns once the server has the subscription (a round trip after
// it).
func (b *Bus) Listen(ctx context.Context, receive func(payload []byte)) (stream.Listener, error) {
	type result struct {
		l   *listener
		err error
	}
	// The client connects without ctx; the start runs aside so that Listen returns by ctx's
	// deadline, and a start that ends late closes what it opened.
	done := make(chan result, 1)
	kernel.Go(ctx, "stream.nats.subscribe", b.reporter, func(ctx context.Context) {
		l, err := b.listen(ctx, receive)
		done <- result{l, err}
	})
	select {
	case r := <-done:
		if r.err != nil {
			return nil, r.err
		}
		return r.l, nil
	case <-ctx.Done():
		base := context.WithoutCancel(ctx)
		kernel.Go(base, "stream.nats.close_late", b.reporter, func(context.Context) {
			if r := <-done; r.l != nil {
				r.l.closeAside(base)
			}
		})
		return nil, fmt.Errorf("stream/nats: subscribe %s: %w", b.subject, ctx.Err())
	}
}

func (b *Bus) listen(ctx context.Context, receive func(payload []byte)) (*listener, error) {
	l := &listener{broken: make(chan struct{})}
	opts := append(b.options(" listen"),
		natsgo.NoReconnect(),
		natsgo.ClosedHandler(func(*natsgo.Conn) {
			l.stop()
			close(l.broken)
		}),
		// The connection has one subscription, so every asynchronous error is the listener's: a
		// slow consumer (the client dropped payloads), or a subscription that the server
		// refused (a permission) or ended.
		natsgo.ErrorHandler(func(conn *natsgo.Conn, _ *natsgo.Subscription, err error) {
			l.stop()
			b.logger.Warn("the NATS listener of the stream bus breaks", slog.Any("error", err))
			conn.Close()
		}),
	)
	conn, err := natsgo.Connect(b.url, opts...)
	if err != nil {
		return nil, fmt.Errorf("stream/nats: connect: %w", err)
	}
	l.conn = conn
	fail := func(err error) (*listener, error) {
		l.closeAside(context.WithoutCancel(ctx))
		return nil, fmt.Errorf("stream/nats: subscribe %s: %w", b.subject, err)
	}
	sub, err := conn.Subscribe(b.subject, func(m *natsgo.Msg) { l.deliver(receive, m.Data) })
	if err != nil {
		return fail(err)
	}
	l.sub = sub
	if err := sub.SetPendingLimits(b.pending, pendingBytes); err != nil {
		return fail(err)
	}
	fctx, cancel := withDeadline(ctx)
	defer cancel()
	if err := conn.FlushWithContext(fctx); err != nil {
		return fail(err)
	}
	// The server answers a refused SUB with an error before the PONG of the flush.
	if err := conn.LastError(); err != nil {
		return fail(err)
	}
	return l, nil
}

// withDeadline returns ctx, or ctx bounded by closeTimeout when it has no deadline: the client's
// round trips need one.
func withDeadline(ctx context.Context) (context.Context, context.CancelFunc) {
	if _, ok := ctx.Deadline(); ok {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, closeTimeout)
}

// listener is one subscription on a connection of its own.
type listener struct {
	conn *natsgo.Conn
	sub  *natsgo.Subscription
	// broken is closed once the connection closed and receive is not called again.
	broken chan struct{}
	once   sync.Once
	// mu orders deliver with stop, so that no payload is delivered after stop returns.
	mu      sync.Mutex
	stopped bool
}

// deliver passes payload to receive unless the listener stopped. The client calls it from the
// subscription's goroutine, in order.
func (l *listener) deliver(receive func([]byte), payload []byte) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.stopped {
		receive(payload)
	}
}

// stop makes the listener deliver nothing more; it returns once a delivery under way ended.
func (l *listener) stop() {
	l.mu.Lock()
	l.stopped = true
	l.mu.Unlock()
}

// closeAside closes a listener that Listen does not return, within closeTimeout.
func (l *listener) closeAside(base context.Context) {
	ctx, cancel := context.WithTimeout(base, closeTimeout)
	defer cancel()
	_ = l.Close(ctx)
}

// Broken implements stream.Listener.
func (l *listener) Broken() <-chan struct{} { return l.broken }

// Close implements stream.Listener: it unsubscribes and waits for the server to have it, so that
// the server has ended the subscription when Close returns, closes the connection, and waits
// until receive is not called again.
func (l *listener) Close(ctx context.Context) error {
	l.once.Do(func() {
		select {
		case <-l.broken: // the connection is gone, and its subscription with it
		default:
			if l.sub != nil && l.sub.Unsubscribe() == nil {
				fctx, cancel := withDeadline(ctx)
				_ = l.conn.FlushWithContext(fctx)
				cancel()
			}
		}
		l.conn.Close()
	})
	select {
	case <-l.broken:
		return nil
	case <-ctx.Done():
		return errors.Join(errors.New("stream/nats: close the listener"), ctx.Err())
	}
}
