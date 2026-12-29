// SPDX-License-Identifier: AGPL-3.0-only

package kernel

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"sync"
	"time"
)

// ErrRateLimited matches a *RateLimitedError.
var ErrRateLimited = errors.New("rate limited")

// RateLimitedError reports that a rate limit refused an operation (ADR-0019 §5). Callers
// answer 429 Too Many Requests with a Retry-After of RetryAfter.
type RateLimitedError struct {
	RetryAfter time.Duration
}

func (e *RateLimitedError) Error() string {
	return fmt.Sprintf("rate limited: retry after %s", e.RetryAfter)
}

// Is makes errors.Is(err, ErrRateLimited) hold.
func (e *RateLimitedError) Is(target error) bool { return target == ErrRateLimited }

// Limit is a rate limit: at most Max events per Window for each key.
type Limit struct {
	// Name identifies the limit in the store, for example "login.ip". It must not contain ':'.
	Name   string
	Max    int64
	Window time.Duration
}

// WithMax returns l with n events per Window, or l itself when n is 0.
func (l Limit) WithMax(n int64) Limit {
	if n != 0 {
		l.Max = n
	}
	return l
}

// Decision is the outcome of a rate-limit check, with what RateLimit response headers need.
type Decision struct {
	Allowed bool
	// Remaining is how many more events the limit allows now; for Take, after the one it took.
	Remaining int64
	// RetryAfter is how long until the limit allows an event again; 0 when Allowed.
	RetryAfter time.Duration
	// Reset is how long until the current window ends.
	Reset time.Duration
}

// RateLimiter enforces Limits with a sliding window counter on a KeyValueStore: the estimate
// of the events in the last Window is the count of the current fixed window plus the count of
// the previous one weighted by how much of it the sliding window still covers. It needs one
// atomic IncrBy per event and at most two reads per check, so any KeyValueStore adapter serves
// it, including kv/db (ADR-0019 §5).
//
// A window that ended takes no more events, so the RateLimiter keeps the counts of the previous
// windows it read in its process until they stop being the previous window: a check then reads
// the store once, to add its event, instead of twice. An event that another process added to a
// window just as it ended may go uncounted, like those of concurrent checks.
//
// It is safe for concurrent use. Concurrent checks may let a few events beyond Max through,
// which is acceptable for abuse protection.
type RateLimiter struct {
	kv    KeyValueStore
	clock Clock
	ended endedCounts
}

// RateLimitNamespace is the KeyValueStore namespace of the RateLimiter's counters.
const RateLimitNamespace = "ratelimit"

// NewRateLimiter returns a RateLimiter that keeps its counters in kv.
func NewRateLimiter(kv KeyValueStore, clock Clock) *RateLimiter {
	return &RateLimiter{kv: kv, clock: clock}
}

// window locates now within the fixed windows of lim.
type window struct {
	index   int64
	elapsed time.Duration
}

func (l *RateLimiter) window(lim Limit) window {
	ms := l.clock.Now().UnixMilli()
	w := lim.Window.Milliseconds()
	return window{index: ms / w, elapsed: time.Duration(ms%w) * time.Millisecond}
}

func counterKey(lim Limit, index int64, key string) string {
	return lim.Name + ":" + strconv.FormatInt(index, 10) + ":" + key
}

func (l *RateLimiter) count(ctx context.Context, lim Limit, index int64, key string) (int64, error) {
	v, err := l.kv.Get(ctx, RateLimitNamespace, counterKey(lim, index, key))
	if errors.Is(err, ErrKeyNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseInt(string(v), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("kernel: rate limit counter %s: %w", lim.Name, err)
	}
	return n, nil
}

// previous returns the count of the window before w, which ended: from the process's copy when
// it has one, read from the store and kept until w ends otherwise.
func (l *RateLimiter) previous(ctx context.Context, lim Limit, w window, key string) (int64, error) {
	k := counterKey(lim, w.index-1, key)
	now := l.clock.Now()
	if n, ok := l.ended.get(k, now); ok {
		return n, nil
	}
	n, err := l.count(ctx, lim, w.index-1, key)
	if err != nil {
		return 0, err
	}
	l.ended.put(k, n, now, now.Add(lim.Window-w.elapsed))
	return n, nil
}

// endedCountsMax bounds the counts an endedCounts keeps: past it, the counts of the windows that
// stopped being the previous one are dropped, and when none has, nothing more is kept.
const endedCountsMax = 16384

// endedCounts holds the counts of windows that ended, by counter key, until when each is the
// previous window. It is safe for concurrent use; its zero value is empty.
type endedCounts struct {
	mu     sync.Mutex
	counts map[string]endedCount
}

type endedCount struct {
	n     int64
	until time.Time
}

func (c *endedCounts) get(key string, now time.Time) (int64, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.counts[key]
	if !ok || !now.Before(e.until) {
		return 0, false
	}
	return e.n, true
}

func (c *endedCounts) put(key string, n int64, now, until time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.counts == nil {
		c.counts = map[string]endedCount{}
	}
	if len(c.counts) >= endedCountsMax {
		for k, e := range c.counts {
			if !now.Before(e.until) {
				delete(c.counts, k)
			}
		}
		if len(c.counts) >= endedCountsMax {
			return
		}
	}
	c.counts[key] = endedCount{n: n, until: until}
}

// Check reports whether lim allows one more event for key, without recording one.
func (l *RateLimiter) Check(ctx context.Context, lim Limit, key string) (Decision, error) {
	w := l.window(lim)
	prev, err := l.previous(ctx, lim, w, key)
	if err != nil {
		return Decision{}, err
	}
	cur, err := l.count(ctx, lim, w.index, key)
	if err != nil {
		return Decision{}, err
	}
	return decide(lim, w, prev, cur, 1), nil
}

// Record records one event for key.
func (l *RateLimiter) Record(ctx context.Context, lim Limit, key string) error {
	_, err := l.incr(ctx, lim, l.window(lim), key)
	return err
}

// Take records one event for key and reports whether lim allows it, counting it.
func (l *RateLimiter) Take(ctx context.Context, lim Limit, key string) (Decision, error) {
	w := l.window(lim)
	prev, err := l.previous(ctx, lim, w, key)
	if err != nil {
		return Decision{}, err
	}
	cur, err := l.incr(ctx, lim, w, key)
	if err != nil {
		return Decision{}, err
	}
	return decide(lim, w, prev, cur, 0), nil
}

// incr adds one to the current window's counter, which must outlive the next window, where it
// is the previous one.
func (l *RateLimiter) incr(ctx context.Context, lim Limit, w window, key string) (int64, error) {
	return l.kv.IncrBy(ctx, RateLimitNamespace, counterKey(lim, w.index, key), 1, 2*lim.Window-w.elapsed)
}

// decide estimates the events in the sliding window from the previous and current window
// counts and allows the event when the estimate plus pending stays at most Max.
func decide(lim Limit, w window, prev, cur, pending int64) Decision {
	estimate := previousShare(lim, w.elapsed, prev) + cur
	d := Decision{Reset: lim.Window - w.elapsed}
	if estimate+pending <= lim.Max {
		d.Allowed = true
		d.Remaining = lim.Max - estimate
		return d
	}
	d.RetryAfter = retryAfter(lim, w, prev, cur)
	return d
}

// previousShare returns the previous window's count weighted by how much of that window the
// sliding window still covers at elapsed, rounded up: ceil(prev*(W-elapsed)/W). It computes in
// whole milliseconds, as window does, so that retryAfter can find exactly when it drops.
func previousShare(lim Limit, elapsed time.Duration, prev int64) int64 {
	w := lim.Window.Milliseconds()
	return (prev*(w-elapsed.Milliseconds()) + w - 1) / w
}

// retryAfter returns how long until one more Take is allowed: until the estimate plus that
// event stays at most Max. It is a whole number of milliseconds, since window truncates the
// clock to them, so a Take after waiting it falls in the millisecond it aims at or later.
func retryAfter(lim Limit, w window, prev, cur int64) time.Duration {
	if cur < lim.Max {
		// The previous window's share has to shrink: previousShare(t) <= Max-cur-1 for t in this window.
		t := shrinkTime(lim, prev, lim.Max-cur-1)
		return max(t-w.elapsed, time.Millisecond)
	}
	// Wait for the next window, where this one is the previous: previousShare(t) <= Max-1.
	return lim.Window - w.elapsed + max(shrinkTime(lim, cur, lim.Max-1), time.Millisecond)
}

// shrinkTime returns the earliest whole millisecond t of a window at which a previous window
// of count n weighs at most room: ceil(n*(W-t)/W) <= room, that is n*(W-t) <= room*W. A
// negative room is never reached within the window, which it returns whole.
func shrinkTime(lim Limit, n, room int64) time.Duration {
	w := lim.Window.Milliseconds()
	switch {
	case room < 0:
		return lim.Window
	case n == 0:
		return 0
	}
	return time.Duration(max(w-room*w/n, 0)) * time.Millisecond
}

// ClientKey returns the rate-limit key of a client IP address: the address itself for IPv4
// and its /64 prefix for IPv6, since one subscriber usually holds a whole /64 (ADR-0019 §5).
// It returns ip unchanged when it is not an IP address.
func ClientKey(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	addr = addr.Unmap().WithZone("")
	if addr.Is4() {
		return addr.String()
	}
	p, _ := addr.Prefix(64)
	return p.String()
}
