// SPDX-License-Identifier: AGPL-3.0-only

package voicetest

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/stream"
	appvoice "github.com/mycroblog/my/internal/app/voice"
)

// The cases of VoiceRoomsFlows for the batched candidates of a signal and the signals a session
// may send each second (ADR-0101 §4).

// candidateOf is the RTCIceCandidateInit JSON of a host candidate of foundation i.
func candidateOf(i int) string {
	return `{"candidate":"candidate:` + strconv.Itoa(i) + ` 1 udp 2122260223 192.0.2.1 54321 typ host","sdpMid":"0","sdpMLineIndex":0}`
}

// candidatesOfSize is n valid candidates whose lengths add up to size bytes.
func candidatesOfSize(t *testing.T, n, size int) []string {
	t.Helper()
	out := make([]string, n)
	used := 0
	for i := range n {
		base := `{"candidate":"candidate:` + strconv.Itoa(i) + ` 1 udp 2122260223 192.0.2.1 54321 typ host ufrag ","sdpMid":"0","sdpMLineIndex":0}`
		share := (size - used) / (n - i)
		if share < len(base)+1 {
			t.Fatalf("%d bytes do not hold %d candidates", size, n)
		}
		out[i] = strings.Replace(base, "ufrag ", "ufrag "+strings.Repeat("a", share-len(base)), 1)
		used += len(out[i])
	}
	return out
}

func roomsCandidates(t *testing.T, e *roomsEnv) {
	ctx := t.Context()
	host, bob := e.account(true), e.account(false)
	opened := e.open(t, host, appvoice.SettingsInput{})
	r := opened.Room.ID
	bobs := e.join(t, bob, r).Session
	sub := e.roomSignals(t, r, bobs)
	bst := e.openStream(t, bob, r, bobs)
	from := opened.Session
	send := func(in appvoice.SignalInput) error {
		in.Session, in.To = from, bobs
		return e.svc.Signal(ctx, host, r, in)
	}
	received := func(what string) appvoice.Signal {
		t.Helper()
		sig := nextSignal(t, sub, stream.KindVoiceSignal)
		m, ok, err := e.svc.Message(ctx, bst, sig.MessageID)
		if err != nil || !ok || m.Signal == nil {
			t.Fatalf("%s: the message for bob = %+v, %v, %v", what, m, ok, err)
		}
		return *m.Signal
	}

	// Several candidates gathered together go in one signal and reach the peer in order.
	batch := []string{candidateOf(3), candidateOf(1), candidateOf(2), `{"candidate":"","sdpMid":"0","sdpMLineIndex":0}`}
	if err := send(appvoice.SignalInput{Kind: appvoice.SignalCandidate, Candidates: batch}); err != nil {
		t.Fatalf("a batched candidate signal: %v", err)
	}
	if s := received("the batch"); s.From != from || s.Kind != appvoice.SignalCandidate || s.Candidate != "" || !slices.Equal(s.Candidates, batch) {
		t.Errorf("the batch received = %+v, want the candidates %v in order", s, batch)
	}

	// One candidate stays valid and arrives as one.
	if err := send(appvoice.SignalInput{Kind: appvoice.SignalCandidate, Candidate: candidateOf(7)}); err != nil {
		t.Fatalf("a single candidate signal: %v", err)
	}
	if s := received("the single candidate"); s.Kind != appvoice.SignalCandidate || s.Candidate != candidateOf(7) || len(s.Candidates) != 0 {
		t.Errorf("the single candidate received = %+v, want candidate %s and no candidates", s, candidateOf(7))
	}

	// MaxSignalCandidates candidates within MaxSignalSize bytes pass.
	full := candidatesOfSize(t, appvoice.MaxSignalCandidates, appvoice.MaxSignalSize)
	if err := send(appvoice.SignalInput{Kind: appvoice.SignalCandidate, Candidates: full}); err != nil {
		t.Errorf("%d candidates of %d bytes: %v", len(full), appvoice.MaxSignalSize, err)
	} else if s := received("the full batch"); !slices.Equal(s.Candidates, full) {
		t.Errorf("the full batch received %d candidates, want the %d sent in order", len(s.Candidates), len(full))
	}

	many := make([]string, appvoice.MaxSignalCandidates+1)
	for i := range many {
		many[i] = candidateOf(i)
	}
	for _, tc := range []struct {
		what string
		in   appvoice.SignalInput
	}{
		{"an offer with candidates", appvoice.SignalInput{Kind: appvoice.SignalOffer, SDP: sdpOf("sendrecv"), Candidates: batch}},
		{"an answer with candidates", appvoice.SignalInput{Kind: appvoice.SignalAnswer, SDP: sdpOf("sendrecv"), Candidates: batch}},
		{"a restart with candidates", appvoice.SignalInput{Kind: appvoice.SignalRestart, Candidates: batch}},
		{"both candidate and candidates", appvoice.SignalInput{Kind: appvoice.SignalCandidate, Candidate: candidateOf(9), Candidates: batch}},
		{"no candidates", appvoice.SignalInput{Kind: appvoice.SignalCandidate, Candidates: []string{}}},
		{"more than MaxSignalCandidates", appvoice.SignalInput{Kind: appvoice.SignalCandidate, Candidates: many}},
		{"candidates over MaxSignalSize", appvoice.SignalInput{Kind: appvoice.SignalCandidate, Candidates: candidatesOfSize(t, 4, appvoice.MaxSignalSize+1)}},
		{"a malformed entry", appvoice.SignalInput{Kind: appvoice.SignalCandidate, Candidates: []string{candidateOf(1), "c"}}},
		{"an entry of SDP", appvoice.SignalInput{Kind: appvoice.SignalCandidate, Candidates: []string{candidateOf(1), `{"candidate":"candidate:1 1 udp 1 192.0.2.1 1 typ host\r\nm=video 9 UDP 96","sdpMid":"0","sdpMLineIndex":0}`}}},
	} {
		var se *appvoice.SignalError
		if err := send(tc.in); !errors.As(err, &se) || se.Field != "candidates" {
			t.Errorf("%s: err = %v, want a signal error of candidates", tc.what, err)
		}
	}
}

func roomsSignalLimit(t *testing.T, e *roomsEnv) {
	ctx := t.Context()
	host, bob := e.account(true), e.account(false)
	opened := e.open(t, host, appvoice.SettingsInput{})
	r := opened.Room.ID
	bobs := e.join(t, bob, r).Session
	offer := sdpOf("sendrecv")
	send := func() error {
		return e.svc.Signal(ctx, host, r, appvoice.SignalInput{Session: opened.Session, To: bobs, Kind: appvoice.SignalOffer, SDP: offer})
	}
	if appvoice.SignalLimit.Max != 40 || appvoice.SignalLimit.Window != time.Second {
		t.Errorf("SignalLimit = %+v, want 40 a second (ADR-0101 §4)", appvoice.SignalLimit)
	}
	for i := range 40 {
		if err := send(); err != nil {
			t.Fatalf("signal %d within the second: %v", i+1, err)
		}
	}
	err := send()
	var rl *kernel.RateLimitedError
	if !errors.As(err, &rl) {
		t.Fatalf("the 41st signal within the second: err = %v, want a rate limit", err)
	}
	if rl.RetryAfter <= 0 {
		t.Errorf("RetryAfter = %v, want a wait", rl.RetryAfter)
	}
	// The limit is per session: bob's answer still passes.
	if err := e.svc.Signal(ctx, bob, r, appvoice.SignalInput{Session: bobs, To: opened.Session, Kind: appvoice.SignalAnswer, SDP: sdpOf("recvonly")}); err != nil {
		t.Errorf("bob's signal while the host's session is limited: %v", err)
	}
	// After Retry-After, which the client reads in whole seconds, the refused signal passes when
	// sent again.
	e.clock.Advance(rl.RetryAfter.Truncate(time.Second) + time.Second)
	if err := send(); err != nil {
		t.Errorf("the signal sent again after Retry-After: %v", err)
	}
}
