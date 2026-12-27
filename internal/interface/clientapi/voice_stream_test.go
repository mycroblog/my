// SPDX-License-Identifier: AGPL-3.0-only

package clientapi_test

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/kernel"
	appvoice "github.com/mycroblog/my/internal/app/voice"
	"github.com/mycroblog/my/internal/interface/clientapi"
)

// The connections of fakeVoiceRooms: the room stream is verified end to end by the platform
// tests (TestVoiceStreamsAcrossProcesses).

func (f *fakeVoiceRooms) Marks(_ context.Context, _ string, ids []string) (appvoice.Marks, error) {
	m := appvoice.Marks{Blocks: map[string]bool{}, Mutes: map[string]bool{}}
	for _, id := range ids {
		m.Blocks[id], m.Mutes[id] = f.marked[id], f.marked[id]
	}
	return m, nil
}

func (f *fakeVoiceRooms) CanSpeak(_ context.Context, accountID string, _ appvoice.RoomView) (bool, error) {
	f.canSpeakOf = append(f.canSpeakOf, accountID)
	return f.canSpeak, nil
}

func (f *fakeVoiceRooms) MaxParticipants() int { return 10 }

func (f *fakeVoiceRooms) OpenStream(context.Context, string, string, string) (appvoice.RoomStream, error) {
	return appvoice.RoomStream{}, f.err
}

func (f *fakeVoiceRooms) StreamCurrent(context.Context, appvoice.RoomStream) (bool, error) {
	return true, nil
}

func (f *fakeVoiceRooms) RenewStream(context.Context, appvoice.RoomStream) (bool, error) {
	return true, nil
}

func (f *fakeVoiceRooms) StreamState(context.Context, appvoice.RoomStream, time.Time) (appvoice.StreamState, error) {
	return appvoice.StreamState{Room: f.room()}, f.err
}

func (f *fakeVoiceRooms) Message(context.Context, appvoice.RoomStream, string) (appvoice.Message, bool, error) {
	return appvoice.Message{}, false, nil
}

func (f *fakeVoiceRooms) Blocked(context.Context, string, string) (bool, error) { return false, nil }

func (f *fakeVoiceRooms) Signal(_ context.Context, _, _ string, in appvoice.SignalInput) error {
	f.ops = append(f.ops, "signal:"+string(in.Kind)+":"+in.To)
	f.signals = append(f.signals, in)
	return f.err
}

func (f *fakeVoiceRooms) Mic(_ context.Context, _, _, session string, on bool) error {
	state := "off"
	if on {
		state = "on"
	}
	f.ops = append(f.ops, "mic:"+session+":"+state)
	return f.err
}

func (f *fakeVoiceRooms) React(_ context.Context, _, _, emoji string) error {
	f.ops = append(f.ops, "react:"+emoji)
	return f.err
}

func (f *fakeVoiceRooms) RefreshGrant(_ context.Context, _, _, session string) (appvoice.Grant, error) {
	f.ops = append(f.ops, "grant:"+session)
	return f.joined().Grant, f.err
}

func TestVoiceConnections(t *testing.T) {
	f := &fakeVoiceRooms{}
	e := newVoiceEnv(t, f)
	room := "/voice/rooms/" + voiceRoomID
	if res := e.sendJSON(t, http.MethodPost, room+"/signals", "voice", `{"session":"s1","to":"s2","kind":"offer","sdp":"v=0"}`); res.StatusCode != http.StatusNoContent {
		t.Errorf("signal = %d", res.StatusCode)
	}
	if res := e.sendJSON(t, http.MethodPost, room+"/mic", "voice", `{"session":"s1","on":true}`); res.StatusCode != http.StatusNoContent {
		t.Errorf("mic = %d", res.StatusCode)
	}
	if res := e.sendJSON(t, http.MethodPost, room+"/reactions", "voice", `{"emoji":"👏"}`); res.StatusCode != http.StatusNoContent {
		t.Errorf("react = %d", res.StatusCode)
	}
	res := e.sendJSON(t, http.MethodPost, room+"/grant", "voice", `{"session":"s1"}`)
	if res.StatusCode != http.StatusOK || res.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("grant = %d", res.StatusCode)
	}
	if g := decode[clientapi.VoiceGrant](t, res); g.Kind != "p2p" || len(g.IceServers) != 1 {
		t.Errorf("grant = %+v", g)
	}
	want := []string{"signal:offer:s2", "mic:s1:on", "react:👏", "grant:s1"}
	if len(f.ops) != len(want) {
		t.Fatalf("ops = %v, want %v", f.ops, want)
	}
	for i := range want {
		if f.ops[i] != want[i] {
			t.Errorf("ops = %v, want %v", f.ops, want)
		}
	}
	if res := e.sendJSON(t, http.MethodPost, room+"/mic", "read-voice", `{"session":"s1","on":false}`); res.StatusCode != http.StatusForbidden {
		t.Errorf("mic with read:voice = %d, want 403", res.StatusCode)
	}

	cases := []struct {
		err    error
		status int
	}{
		{&appvoice.SignalError{Field: "sdp"}, http.StatusUnprocessableEntity},
		{appvoice.ErrInvalidEmoji, http.StatusUnprocessableEntity},
		{&kernel.RateLimitedError{RetryAfter: time.Second}, http.StatusTooManyRequests},
		{appvoice.ErrNotFound, http.StatusNotFound},
		{appvoice.ErrCannotSpeak, http.StatusForbidden},
	}
	for _, tc := range cases {
		f.err = tc.err
		if res := e.sendJSON(t, http.MethodPost, room+"/signals", "voice", `{"session":"s1","to":"s2","kind":"restart"}`); res.StatusCode != tc.status {
			t.Errorf("signal with %v = %d, want %d", tc.err, res.StatusCode, tc.status)
		}
	}
	f.err = appvoice.ErrNotFound
	if res := e.send(t, http.MethodGet, room+"/stream?session=s1", "read-voice", ""); res.StatusCode != http.StatusNotFound {
		t.Errorf("stream of an unknown session = %d, want 404", res.StatusCode)
	}
}

func TestVoiceConnectionsOff(t *testing.T) {
	e := newVoiceEnv(t, nil)
	room := "/voice/rooms/" + voiceRoomID
	for _, req := range []struct{ method, path, body string }{
		{http.MethodGet, room + "/stream?session=s", ""},
		{http.MethodPost, room + "/signals", `{"session":"s","to":"t","kind":"restart"}`},
		{http.MethodPost, room + "/mic", `{"session":"s","on":true}`},
		{http.MethodPost, room + "/grant", `{"session":"s"}`},
		{http.MethodPost, room + "/reactions", `{"emoji":"👏"}`},
	} {
		for _, token := range []string{"voice", ""} {
			if res := e.send(t, req.method, req.path, token, req.body); res.StatusCode != http.StatusNotFound {
				t.Errorf("%s %s with the voice chat off and token %q = %d, want 404", req.method, req.path, token, res.StatusCode)
			}
		}
	}
}

func TestVoiceSignalCandidates(t *testing.T) {
	f := &fakeVoiceRooms{}
	e := newVoiceEnv(t, f)
	signals := "/voice/rooms/" + voiceRoomID + "/signals"
	c1 := `{"candidate":"candidate:1 1 udp 2122260223 192.0.2.1 54321 typ host","sdpMid":"0","sdpMLineIndex":0}`
	c2 := `{"candidate":"candidate:2 1 udp 2122260223 192.0.2.2 54321 typ host","sdpMid":"0","sdpMLineIndex":0}`

	// A batched candidate signal reaches the service with its candidates in order; a single
	// candidate stays a single one.
	body := `{"session":"s1","to":"s2","kind":"candidate","candidates":[` + strconv.Quote(c2) + `,` + strconv.Quote(c1) + `]}`
	if res := e.sendJSON(t, http.MethodPost, signals, "voice", body); res.StatusCode != http.StatusNoContent {
		t.Fatalf("a batched candidate signal = %d, want 204", res.StatusCode)
	}
	body = `{"session":"s1","to":"s2","kind":"candidate","candidate":` + strconv.Quote(c1) + `}`
	if res := e.sendJSON(t, http.MethodPost, signals, "voice", body); res.StatusCode != http.StatusNoContent {
		t.Fatalf("a single candidate signal = %d, want 204", res.StatusCode)
	}
	if len(f.signals) != 2 {
		t.Fatalf("signals = %+v, want 2", f.signals)
	}
	if in := f.signals[0]; in.Kind != appvoice.SignalCandidate || in.Candidate != "" || !slices.Equal(in.Candidates, []string{c2, c1}) {
		t.Errorf("the batched signal = %+v, want the candidates in order", in)
	}
	if in := f.signals[1]; in.Candidate != c1 || len(in.Candidates) != 0 {
		t.Errorf("the single signal = %+v, want candidate only", in)
	}

	// A signal error of the candidates is a 422 that names the field.
	f.err = &appvoice.SignalError{Field: "candidates"}
	res := e.sendJSON(t, http.MethodPost, signals, "voice", `{"session":"s1","to":"s2","kind":"candidate","candidates":[`+strconv.Quote(c1)+`]}`)
	if p := decodeProblem(t, res); res.StatusCode != http.StatusUnprocessableEntity || p.Field == nil || *p.Field != "candidates" {
		t.Errorf("a signal error of candidates = %d %+v, want 422 of candidates", res.StatusCode, p)
	}

	// Past the limit, a 429 tells in Retry-After the whole seconds to wait.
	for _, tc := range []struct {
		after time.Duration
		want  string
	}{
		{time.Second, "1"},
		{1500 * time.Millisecond, "2"},
	} {
		f.err = &kernel.RateLimitedError{RetryAfter: tc.after}
		res := e.sendJSON(t, http.MethodPost, signals, "voice", `{"session":"s1","to":"s2","kind":"restart"}`)
		if res.StatusCode != http.StatusTooManyRequests || res.Header.Get("Retry-After") != tc.want {
			t.Errorf("a signal limited for %v = %d with Retry-After %q, want 429 with %s", tc.after, res.StatusCode, res.Header.Get("Retry-After"), tc.want)
		}
	}
}
