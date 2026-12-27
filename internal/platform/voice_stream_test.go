// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/identity"
	"github.com/mycroblog/my/internal/app/stream"
	domcontent "github.com/mycroblog/my/internal/domain/content"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/interface/clientapi/apitest"
	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit"
)

// TestVoiceStreamsAcrossProcesses runs two web Apps on one database and one broker, as two
// processes (ADR-0101 §3, §4, §6): alice hosts a room through one and bob joins it through the
// other, each with a room stream of their own process. A hand raised, lowered, and raised again
// reaches the other process's stream as state, with its time while it is up, and a signal, batched and single candidates, a reaction, the
// microphone, and a mute, sent through one process, reach the stream of the other; every event
// matches the spec. On the in-memory Bus and on stream = postgres (pgmem in pull requests).
func TestVoiceStreamsAcrossProcesses(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		env  map[string]string
		bus  func() (a, b stream.Bus)
	}{
		{name: "memory", bus: func() (stream.Bus, stream.Bus) {
			b := stream.NewMemoryBroker()
			return b.Bus(), b.Bus()
		}},
		{name: "postgres", env: map[string]string{"MY_STREAM": "postgres"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			env := map[string]string{
				"MY_DATABASE": "postgres", "MY_DATABASE_URL": newPostgresDatabase(t), "MY_WEB_ORIGIN": webOrigin,
				"MY_VOICE": "p2p", "MY_VOICE_STUN_URLS": "stun:stun.example.org",
			}
			for k, v := range tt.env {
				env[k] = v
			}
			var busA, busB stream.Bus
			if tt.bus != nil {
				busA, busB = tt.bus()
			}
			checkVoiceStreamsAcrossProcesses(t, newRoleApp(t, env, "web", busA), newRoleApp(t, env, "web", busB))
		})
	}
}

// voiceStream is an open room stream of a test.
type voiceStream struct {
	t      *testing.T
	spec   *apitest.Spec
	events <-chan sseEvent
}

// openVoiceStream opens the room stream of session on the server srv of app.
func openVoiceStream(t *testing.T, app *platform.App, srv *httptest.Server, spec *apitest.Spec, token, room, session string) *voiceStream {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	before := app.Streams.Len()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+clientapi.BasePath+"/voice/rooms/"+room+"/stream?session="+url.QueryEscape(session), nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("GET the room stream: %v", err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("GET the room stream = %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	if !testkit.Eventually(t, 15*time.Second, func() bool { return app.Streams.Len() > before }) {
		t.Fatal("the room stream did not subscribe")
	}
	return &voiceStream{t: t, spec: spec, events: readEvents(bufio.NewReader(res.Body))}
}

// next decodes the next event name, skipping the events of other names, after validating its
// data against the schema of the spec.
func (s *voiceStream) next(name, schema string, v any) {
	s.t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case ev, ok := <-s.events:
			if !ok {
				s.t.Fatalf("the stream ended before a %s event", name)
			}
			if ev.name != name {
				continue
			}
			s.spec.ValidateSchema(s.t, schema, ev.data)
			if err := json.Unmarshal(ev.data, v); err != nil {
				s.t.Fatal(err)
			}
			return
		case <-timeout:
			s.t.Fatalf("no %s event within 10 seconds", name)
		}
	}
}

func checkVoiceStreamsAcrossProcesses(t *testing.T, a, b *platform.App) {
	spec := apitest.Load(t)
	ea := &accountsEnv{t: t, app: a, h: a.Handler(), spec: spec}
	eb := &accountsEnv{t: t, app: b, h: b.Handler(), spec: spec}
	alice := ea.user("alice")
	r, err := a.Identity.RegisterLocalUser(t.Context(), identity.RegisterInput{Username: "bob", Password: "correct horse battery staple"})
	if err != nil {
		t.Fatal(err)
	}
	bob := issueTokens(t, a, r.User.ID, "").AccessToken

	var opened, joined clientapi.VoiceRoomJoin
	ea.want(ea.do(http.MethodPost, "/voice/rooms", alice.token, map[string]any{"name": "Talk"}, &opened), http.StatusCreated, "open through a")
	room := opened.Room.Id
	path := "/voice/rooms/" + room
	eb.want(eb.do(http.MethodPost, path+"/participation", bob, nil, &joined), http.StatusOK, "join through b")

	srvA, srvB := httptest.NewServer(ea.h), httptest.NewServer(eb.h)
	t.Cleanup(srvA.Close)
	t.Cleanup(srvB.Close)
	streamA := openVoiceStream(t, a, srvA, spec, alice.token, room, opened.Session)
	streamB := openVoiceStream(t, b, srvB, spec, bob, room, joined.Session)

	var state clientapi.VoiceRoom
	streamB.next("state", "VoiceRoom", &state)
	sessions := map[string]string{}
	for _, p := range state.Participants {
		if p.Session != nil {
			sessions[p.Account.Id] = *p.Session
		}
	}
	if sessions[alice.id] != opened.Session || sessions[r.AccountID] != joined.Session {
		t.Errorf("the sessions of the first state = %v, want alice's %s and bob's %s", sessions, opened.Session, joined.Session)
	}
	streamA.next("state", "VoiceRoom", &state)

	// bob raises a hand through b, lowers it, and raises it again; alice's stream in a reads the
	// room again each time, with the time of the hand while it is up.
	var last time.Time
	for _, method := range []string{http.MethodPost, http.MethodDelete, http.MethodPost} {
		var answer json.RawMessage
		eb.want(eb.do(method, path+"/hand", bob, nil, &answer), http.StatusOK, method+" the hand through b")
		want := handTimes(t, method+" the hand through b", answer)
		if at, up := want[r.AccountID]; up != (method == http.MethodPost) || up && !at.After(last) {
			t.Fatalf("%s the hand through b = up since %v, want bob's after %v only while it is up", method, want, last)
		} else if up {
			last = at
		}
		deadline := time.Now().Add(10 * time.Second)
		for seen := false; !seen; {
			if time.Now().After(deadline) {
				t.Fatalf("alice's stream did not see the hands up since %v", want)
			}
			var raw json.RawMessage
			streamA.next("state", "VoiceRoom", &raw)
			seen = maps.EqualFunc(handTimes(t, "the state", raw), want, time.Time.Equal)
		}
	}

	// alice, the host, offers to bob through a; bob's stream in b receives the signal.
	offer := "v=0\r\no=- 1 2 IN IP4 127.0.0.1\r\ns=-\r\nt=0 0\r\nm=audio 9 UDP/TLS/RTP/SAVPF 111\r\na=sendrecv\r\n"
	ea.want(ea.do(http.MethodPost, path+"/signals", alice.token, map[string]any{
		"session": opened.Session, "to": joined.Session, "kind": "offer", "sdp": offer,
	}, nil), http.StatusNoContent, "signal through a")
	var sig clientapi.VoiceStreamSignal
	streamB.next("signal", "VoiceStreamSignal", &sig)
	if sig.From != opened.Session || sig.Kind != clientapi.VoiceSignalKindOffer || sig.Sdp == nil || *sig.Sdp != offer {
		t.Errorf("signal = %+v, want alice's offer", sig)
	}
	// bob, a listener, may answer only to receive.
	answer := strings.Replace(offer, "a=sendrecv", "a=recvonly", 1)
	ea.want(eb.do(http.MethodPost, path+"/signals", bob, map[string]any{
		"session": joined.Session, "to": opened.Session, "kind": "answer", "sdp": offer,
	}, nil), http.StatusUnprocessableEntity, "a sending answer of a listener")
	eb.want(eb.do(http.MethodPost, path+"/signals", bob, map[string]any{
		"session": joined.Session, "to": opened.Session, "kind": "answer", "sdp": answer,
	}, nil), http.StatusNoContent, "a receiving answer of a listener")
	streamA.next("signal", "VoiceStreamSignal", &sig)
	if sig.From != joined.Session || sig.Kind != clientapi.VoiceSignalKindAnswer {
		t.Errorf("signal = %+v, want bob's answer", sig)
	}
	checkVoiceCandidates(t, ea, streamB, path, alice.token, opened.Session, joined.Session)

	// bob reacts through b; alice's stream in a receives it.
	eb.want(eb.do(http.MethodPost, path+"/reactions", bob, map[string]any{"emoji": "👏"}, nil), http.StatusNoContent, "react through b")
	var reaction clientapi.VoiceStreamReaction
	streamA.next("reaction", "VoiceStreamReaction", &reaction)
	if reaction.Participant != r.AccountID || reaction.Emoji != "👏" {
		t.Errorf("reaction = %+v, want bob's 👏", reaction)
	}
	if reaction.CustomEmoji != nil {
		t.Errorf("the reaction with 👏 has a custom emoji: %+v", reaction.CustomEmoji)
	}
	// bob reacts with a custom emoji that the picker does not list; alice's stream has its images.
	hidden := hiddenCustomEmoji(t, a, alice.id, "secretcat")
	eb.want(eb.do(http.MethodPost, path+"/reactions", bob, map[string]any{"emoji": ":secretcat:"}, nil), http.StatusNoContent, "react with a hidden emoji")
	reaction = clientapi.VoiceStreamReaction{}
	streamA.next("reaction", "VoiceStreamReaction", &reaction)
	if c := reaction.CustomEmoji; reaction.Emoji != ":secretcat:" || c == nil || c.Shortcode != "secretcat" || c.Url != hidden.Url || c.StaticUrl != hidden.StaticUrl {
		t.Errorf("reaction = %+v (custom emoji %+v), want :secretcat: with its images %+v", reaction, c, hidden)
	}

	// alice turns her microphone off through a; bob's stream in b hears of it.
	ea.want(ea.do(http.MethodPost, path+"/mic", alice.token, map[string]any{"session": opened.Session, "on": false}, nil), http.StatusNoContent, "mic through a")
	var mic clientapi.VoiceStreamMic
	streamB.next("mic", "VoiceStreamMic", &mic)
	if mic.Participant != alice.id || mic.On {
		t.Errorf("mic = %+v, want alice's off", mic)
	}

	// bob's stream opens again after alice's microphone went on: its first state says so.
	ea.want(ea.do(http.MethodPost, path+"/mic", alice.token, map[string]any{"session": opened.Session, "on": true}, nil), http.StatusNoContent, "mic on through a")
	streamB = openVoiceStream(t, b, srvB, spec, bob, room, joined.Session)
	streamB.next("state", "VoiceRoom", &state)
	mics := map[string]bool{}
	for _, p := range state.Participants {
		mics[p.Account.Id] = p.MicrophoneOn != nil && *p.MicrophoneOn
	}
	if len(mics) != 2 || !mics[alice.id] || mics[r.AccountID] {
		t.Errorf("the microphones of the first state = %v, want alice's on and bob's off", mics)
	}

	// alice mutes bob through a, whose voice.apply tells bob's stream in b.
	ea.want(ea.do(http.MethodPost, path+"/participants/"+r.AccountID+"/mute", alice.token, nil, nil), http.StatusNoContent, "mute through a")
	if _, err := a.Runner.Drain(t.Context()); err != nil {
		t.Fatalf("Drain: %v", err)
	}
	var muted clientapi.VoiceStreamMuted
	streamB.next("muted", "VoiceStreamMuted", &muted)
	if muted.By != alice.id {
		t.Errorf("muted = %+v, want by alice", muted)
	}

	// bob leaves through b; his stream ends with the reason.
	eb.want(eb.do(http.MethodDelete, path+"/participation", bob, nil, nil), http.StatusNoContent, "leave through b")
	var end clientapi.VoiceStreamEnd
	streamB.next("removed", "VoiceStreamEnd", &end)
	if end.Reason != "left" {
		t.Errorf("removed = %+v, want left", end)
	}
}

// hiddenCustomEmoji adds a local custom emoji that the picker does not list, with an image of
// ownerID, and returns its images as the picker would show them.
func hiddenCustomEmoji(t *testing.T, app *platform.App, ownerID, shortcode string) clientapi.CustomEmoji {
	t.Helper()
	ctx := t.Context()
	m, err := app.Media.Upload(ctx, appcontent.UploadInput{
		OwnerAccountID: ownerID, Content: bytes.NewReader(testkit.FixturePNG(32, 32, true)), Purpose: domcontent.PurposeEmoji,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res := app.Media.Process(ctx, m.File.ID, domcontent.PurposeEmoji); !res.IsDone() {
		t.Fatalf("Process = %+v", res)
	}
	e, err := app.CustomEmojis.Create(ctx, appcontent.CreateCustomEmojiInput{Shortcode: shortcode, MediaID: m.File.ID, OwnerAccountID: ownerID})
	if err != nil {
		t.Fatalf("Create the custom emoji: %v", err)
	}
	if e.View == nil {
		t.Fatalf("the custom emoji %s has no image", shortcode)
	}
	return clientapi.CustomEmoji{Shortcode: e.View.Shortcode, Url: e.View.URL, StaticUrl: e.View.StaticURL}
}

// checkVoiceCandidates has the session from of token send candidates to the session to, whose
// stream is peer (ADR-0101 §4): a batch arrives as candidates in order, a single candidate as
// candidate, and a candidates field the relay refuses is a 422 that names it.
func checkVoiceCandidates(t *testing.T, e *accountsEnv, peer *voiceStream, path, token, from, to string) {
	t.Helper()
	candidate := func(i int) string {
		return `{"candidate":"candidate:` + strconv.Itoa(i) + ` 1 udp 2122260223 192.0.2.1 54321 typ host","sdpMid":"0","sdpMLineIndex":0}`
	}
	batch := []string{candidate(2), candidate(1), candidate(3)}
	e.want(e.do(http.MethodPost, path+"/signals", token, map[string]any{
		"session": from, "to": to, "kind": "candidate", "candidates": batch,
	}, nil), http.StatusNoContent, "a batched candidate signal")
	var sig clientapi.VoiceStreamSignal
	peer.next("signal", "VoiceStreamSignal", &sig)
	if sig.From != from || sig.Kind != clientapi.VoiceSignalKindCandidate || sig.Candidate != nil || sig.Candidates == nil || !slices.Equal(*sig.Candidates, batch) {
		t.Errorf("signal = %+v, want the batch of candidates in order", sig)
	}
	e.want(e.do(http.MethodPost, path+"/signals", token, map[string]any{
		"session": from, "to": to, "kind": "candidate", "candidate": candidate(4),
	}, nil), http.StatusNoContent, "a single candidate signal")
	sig = clientapi.VoiceStreamSignal{}
	peer.next("signal", "VoiceStreamSignal", &sig)
	if sig.Kind != clientapi.VoiceSignalKindCandidate || sig.Candidate == nil || *sig.Candidate != candidate(4) || sig.Candidates != nil {
		t.Errorf("signal = %+v, want the single candidate as candidate", sig)
	}

	many := make([]string, 33)
	for i := range many {
		many[i] = candidate(i)
	}
	// 32 candidates of 520 bytes each, over the 16 KiB of a signal together.
	large := make([]string, 32)
	for i := range large {
		c := candidate(i)
		large[i] = strings.Replace(c, " typ host", " typ host ufrag "+strings.Repeat("a", 520-len(c)-len(" ufrag ")), 1)
	}
	offer := "v=0\r\no=- 1 2 IN IP4 127.0.0.1\r\ns=-\r\nt=0 0\r\nm=audio 9 UDP/TLS/RTP/SAVPF 111\r\na=sendrecv\r\n"
	for _, tc := range []struct {
		what string
		body map[string]any
	}{
		{"an offer with candidates", map[string]any{"kind": "offer", "sdp": offer, "candidates": batch}},
		{"a restart with candidates", map[string]any{"kind": "restart", "candidates": batch}},
		{"both candidate and candidates", map[string]any{"kind": "candidate", "candidate": candidate(1), "candidates": batch}},
		{"empty candidates", map[string]any{"kind": "candidate", "candidates": []string{}}},
		{"33 candidates", map[string]any{"kind": "candidate", "candidates": many}},
		{"candidates over 16 KiB", map[string]any{"kind": "candidate", "candidates": large}},
		{"a malformed entry", map[string]any{"kind": "candidate", "candidates": []string{candidate(1), "c"}}},
	} {
		tc.body["session"], tc.body["to"] = from, to
		res := e.do(http.MethodPost, path+"/signals", token, tc.body, nil)
		var p clientapi.Problem
		if res.StatusCode == http.StatusUnprocessableEntity {
			if err := json.NewDecoder(res.Body).Decode(&p); err != nil {
				t.Fatal(err)
			}
		}
		if res.StatusCode != http.StatusUnprocessableEntity || p.Field == nil || *p.Field != "candidates" {
			t.Errorf("%s = %d %+v, want 422 of candidates", tc.what, res.StatusCode, p)
		}
	}
}
