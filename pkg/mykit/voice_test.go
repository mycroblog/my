// SPDX-License-Identifier: MIT

package mykit

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

// status is the status code of a generated operation's result, or its error.
func status[T interface{ StatusCode() int }](r T, err error) (int, error) {
	if err != nil {
		return 0, err
	}
	return r.StatusCode(), nil
}

// TestVoiceOperations calls every voice operation of the REST API (the stream and the signals belong to the WebRTC
// connection, which mykit does not have) and checks the method, the path, the query, and the body that reach the server.
func TestVoiceOperations(t *testing.T) {
	type received struct{ method, uri, body string }
	var got received
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = received{r.Method, r.URL.RequestURI(), strings.TrimSpace(string(b))}
		if r.Header.Get("Authorization") != "Bearer at" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	api, _ := newTestAPI(t, srv, Config{TokenSource: StaticToken("at")})
	ctx := context.Background()

	name, tag, cursor, id, who, session, icon := "Late night", "go", "c1", "r1", "a1", "s1", "blob"
	end := true
	cases := []struct {
		name string
		do   func() (int, error)
		want received
	}{
		{"list", func() (int, error) {
			return status(api.ListVoiceRoomsWithResponse(ctx, &ListVoiceRoomsParams{Tag: &tag, Cursor: &cursor}))
		}, received{"GET", "/api/v1/voice/rooms?tag=go&cursor=c1", ""}},
		{"open", func() (int, error) {
			return status(api.OpenVoiceRoomWithResponse(ctx, OpenVoiceRoomJSONRequestBody{Name: name, Icon: &icon}))
		}, received{"POST", "/api/v1/voice/rooms", `{"icon":"blob","name":"Late night"}`}},
		{"get", func() (int, error) { return status(api.GetVoiceRoomWithResponse(ctx, id)) },
			received{"GET", "/api/v1/voice/rooms/r1", ""}},
		{"update", func() (int, error) {
			return status(api.UpdateVoiceRoomWithResponse(ctx, id, UpdateVoiceRoomJSONRequestBody{Name: &name}))
		}, received{"PATCH", "/api/v1/voice/rooms/r1", `{"name":"Late night"}`}},
		{"end", func() (int, error) { return status(api.EndVoiceRoomWithResponse(ctx, id)) },
			received{"DELETE", "/api/v1/voice/rooms/r1", ""}},
		{"summary", func() (int, error) { return status(api.GetVoiceRoomSummaryWithResponse(ctx, id)) },
			received{"GET", "/api/v1/voice/rooms/r1/summary", ""}},
		{"history", func() (int, error) {
			return status(api.ListVoiceHistoryWithResponse(ctx, &ListVoiceHistoryParams{}))
		}, received{"GET", "/api/v1/voice/history", ""}},
		{"join", func() (int, error) { return status(api.JoinVoiceRoomWithResponse(ctx, id)) },
			received{"POST", "/api/v1/voice/rooms/r1/participation", ""}},
		{"leave", func() (int, error) {
			return status(api.LeaveVoiceRoomWithResponse(ctx, id, &LeaveVoiceRoomParams{NextHostId: &who, End: &end}))
		}, received{"DELETE", "/api/v1/voice/rooms/r1/participation?next_host_id=a1&end=true", ""}},
		{"heartbeat", func() (int, error) {
			return status(api.SendVoiceHeartbeatWithResponse(ctx, id, VoiceSession{Session: session}))
		}, received{"POST", "/api/v1/voice/rooms/r1/heartbeat", `{"session":"s1"}`}},
		{"hand over", func() (int, error) {
			return status(api.HandOverVoiceRoomWithResponse(ctx, id, VoiceHostChoice{AccountId: who}))
		}, received{"POST", "/api/v1/voice/rooms/r1/host", `{"account_id":"a1"}`}},
		{"become speaker", func() (int, error) { return status(api.BecomeVoiceSpeakerWithResponse(ctx, id)) },
			received{"POST", "/api/v1/voice/rooms/r1/speaker", ""}},
		{"become listener", func() (int, error) { return status(api.BecomeVoiceListenerWithResponse(ctx, id)) },
			received{"DELETE", "/api/v1/voice/rooms/r1/speaker", ""}},
		{"raise hand", func() (int, error) { return status(api.RaiseVoiceHandWithResponse(ctx, id)) },
			received{"POST", "/api/v1/voice/rooms/r1/hand", ""}},
		{"lower hand", func() (int, error) { return status(api.LowerVoiceHandWithResponse(ctx, id)) },
			received{"DELETE", "/api/v1/voice/rooms/r1/hand", ""}},
		{"grant speaking", func() (int, error) { return status(api.GrantVoiceSpeakingWithResponse(ctx, id, who)) },
			received{"POST", "/api/v1/voice/rooms/r1/participants/a1/speaking_permission", ""}},
		{"revoke speaking", func() (int, error) { return status(api.RevokeVoiceSpeakingWithResponse(ctx, id, who)) },
			received{"DELETE", "/api/v1/voice/rooms/r1/participants/a1/speaking_permission", ""}},
		{"dismiss hand", func() (int, error) { return status(api.DismissVoiceHandWithResponse(ctx, id, who)) },
			received{"DELETE", "/api/v1/voice/rooms/r1/participants/a1/hand", ""}},
		{"mute", func() (int, error) { return status(api.MuteVoiceParticipantWithResponse(ctx, id, who)) },
			received{"POST", "/api/v1/voice/rooms/r1/participants/a1/mute", ""}},
		{"remove participant", func() (int, error) { return status(api.RemoveVoiceParticipantWithResponse(ctx, id, who)) },
			received{"DELETE", "/api/v1/voice/rooms/r1/participants/a1", ""}},
		{"assign cohost", func() (int, error) { return status(api.AssignVoiceCohostWithResponse(ctx, id, who)) },
			received{"POST", "/api/v1/voice/rooms/r1/participants/a1/cohost", ""}},
		{"remove cohost", func() (int, error) { return status(api.RemoveVoiceCohostWithResponse(ctx, id, who)) },
			received{"DELETE", "/api/v1/voice/rooms/r1/participants/a1/cohost", ""}},
		{"list invitations", func() (int, error) {
			return status(api.ListVoiceInvitationsWithResponse(ctx, id, &ListVoiceInvitationsParams{}))
		}, received{"GET", "/api/v1/voice/rooms/r1/invitations", ""}},
		{"invite", func() (int, error) {
			return status(api.InviteToVoiceRoomWithResponse(ctx, id, VoiceRoomInvitationCreate{AccountId: who}))
		}, received{"POST", "/api/v1/voice/rooms/r1/invitations", `{"account_id":"a1"}`}},
		{"revoke invitation", func() (int, error) { return status(api.RevokeVoiceInvitationWithResponse(ctx, id, who)) },
			received{"DELETE", "/api/v1/voice/rooms/r1/invitations/a1", ""}},
		{"react", func() (int, error) {
			return status(api.ReactInVoiceRoomWithResponse(ctx, id, VoiceReaction{Emoji: "🎉"}))
		}, received{"POST", "/api/v1/voice/rooms/r1/reactions", `{"emoji":"🎉"}`}},
		{"mic", func() (int, error) {
			return status(api.SetVoiceMicWithResponse(ctx, id, VoiceMic{On: true, Session: session}))
		}, received{"POST", "/api/v1/voice/rooms/r1/mic", `{"on":true,"session":"s1"}`}},
		{"refresh grant", func() (int, error) {
			return status(api.RefreshVoiceGrantWithResponse(ctx, id, VoiceSession{Session: session}))
		}, received{"POST", "/api/v1/voice/rooms/r1/grant", `{"session":"s1"}`}},
		{"end as moderator", func() (int, error) {
			return status(api.EndVoiceRoomAsModeratorWithResponse(ctx, id, AdminVoiceRoomEnd{}))
		}, received{"POST", "/api/v1/admin/voice_rooms/r1/end", `{}`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got = received{}
			code, err := tc.do()
			if err != nil {
				t.Fatal(err)
			}
			if code != http.StatusNoContent {
				t.Errorf("status = %d", code)
			}
			if got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestVoiceRoomMarks checks that a room tells whether the user blocks and mutes anyone in it, and
// keeps apart the answer without the scope, which is no answer.
func TestVoiceRoomMarks(t *testing.T) {
	body := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()
	api, _ := newTestAPI(t, srv, Config{TokenSource: StaticToken("at")})
	yes, no := true, false
	for _, tc := range []struct {
		body          string
		blocks, mutes *bool
	}{
		{`{"blocks_participant":true,"mutes_participant":false}`, &yes, &no},
		{`{"mutes_participant":true}`, nil, &yes},
		{`{}`, nil, nil},
	} {
		body = tc.body
		res, err := api.GetVoiceRoomWithResponse(context.Background(), "r1")
		if err != nil {
			t.Fatal(err)
		}
		if res.JSON200 == nil {
			t.Fatalf("%s: no room in the answer %s", tc.body, res.Status())
		}
		if got := res.JSON200; !reflect.DeepEqual(got.BlocksParticipant, tc.blocks) || !reflect.DeepEqual(got.MutesParticipant, tc.mutes) {
			t.Errorf("%s: BlocksParticipant, MutesParticipant = %v, %v", tc.body, got.BlocksParticipant, got.MutesParticipant)
		}
	}
}

// TestVoiceHandRaisedAt checks that a participant tells when the hand that is up was raised, and
// has no time without one.
func TestVoiceHandRaisedAt(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"participants":[{"hand_raised":true,"hand_raised_at":"2026-12-27T09:00:01Z"},{"hand_raised":false}]}`)
	}))
	defer srv.Close()
	api, _ := newTestAPI(t, srv, Config{TokenSource: StaticToken("at")})
	res, err := api.GetVoiceRoomWithResponse(context.Background(), "r1")
	if err != nil {
		t.Fatal(err)
	}
	if res.JSON200 == nil || len(res.JSON200.Participants) != 2 {
		t.Fatalf("the answer %s = %+v, want two participants", res.Status(), res.JSON200)
	}
	up, down := res.JSON200.Participants[0], res.JSON200.Participants[1]
	if want := time.Date(2026, 12, 27, 9, 0, 1, 0, time.UTC); up.HandRaisedAt == nil || !up.HandRaisedAt.Equal(want) {
		t.Errorf("HandRaisedAt of a raised hand = %v, want %v", up.HandRaisedAt, want)
	}
	if down.HandRaisedAt != nil {
		t.Errorf("HandRaisedAt without a raised hand = %v, want nil", down.HandRaisedAt)
	}
}

// TestVoiceStreamAndSignalsAreNotGenerated keeps the WebRTC operations out of the Go client.
func TestVoiceStreamAndSignalsAreNotGenerated(t *testing.T) {
	typ := reflect.TypeOf(&ClientWithResponses{})
	for _, name := range []string{"StreamVoiceRoomWithResponse", "SendVoiceSignalWithResponse", "SendVoiceSignalWithBodyWithResponse"} {
		if _, ok := typ.MethodByName(name); ok {
			t.Errorf("%s is generated", name)
		}
	}
}
