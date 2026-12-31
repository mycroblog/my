// SPDX-License-Identifier: AGPL-3.0-only

package federation

import (
	"sync"
	"time"

	"github.com/mycroblog/my/internal/domain/federation"
)

// CircuitBreaker is the short-term, in-process circuit breaker of inbox hosts (ADR-0006
// §3), by the rules of federation.BreakerState. Each process has its own; the long-term state
// that every process shares is instance_health. The zero value is not usable; use
// NewCircuitBreaker. It is safe for concurrent use.
type CircuitBreaker struct {
	mu    sync.Mutex
	hosts map[string]federation.BreakerState
}

// NewCircuitBreaker returns a breaker with every host closed.
func NewCircuitBreaker() *CircuitBreaker {
	return &CircuitBreaker{hosts: map[string]federation.BreakerState{}}
}

// Admit returns whether a request to host may be sent at now. The caller sends one that may, and
// reports its outcome with Record.
func (b *CircuitBreaker) Admit(host string, now time.Time) federation.BreakerAdmission {
	b.mu.Lock()
	defer b.mu.Unlock()
	s, ok := b.hosts[host]
	if !ok {
		return federation.BreakerSends
	}
	s, admission := s.Admit(now)
	b.hosts[host] = s
	return admission
}

// Remaining returns how long the breaker of host stays open after now, 0 when it is not open.
func (b *CircuitBreaker) Remaining(host string, now time.Time) time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()
	return max(b.hosts[host].OpenUntil.Sub(now), 0)
}

// Record updates host with the outcome of a request sent at now. A retryable failure counts; any
// answer from the server (a success or a permanent failure) closes the breaker and forgets the
// host.
func (b *CircuitBreaker) Record(host string, outcome federation.DeliveryOutcome, now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch outcome {
	case federation.DeliveryRetryableFailure:
		b.hosts[host] = b.hosts[host].Failed(now)
	case federation.DeliverySucceeded, federation.DeliveryPermanentFailure:
		delete(b.hosts, host)
	}
}
