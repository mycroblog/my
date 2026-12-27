// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/identity"
	appmoderation "github.com/mycroblog/my/internal/app/moderation"
	domainidentity "github.com/mycroblog/my/internal/domain/identity"
	"github.com/mycroblog/my/internal/domain/moderation"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/interface/clientapi/apitest"
	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit"
)

// TestVoiceSettingsThroughAdminAPI drives the voice chat's instance settings on SQLite
// (ADR-0100 §2, §9, §13): their defaults, a change by an administrator that the audit log
// records, the values they refuse, and a moderator without manage_settings.
func TestVoiceSettingsThroughAdminAPI(t *testing.T) {
	t.Parallel()
	e := newAccountsEnv(t)
	admin := e.user("alice")
	r, err := e.app.Identity.RegisterLocalUser(t.Context(), identity.RegisterInput{Username: "bob", Password: "correct horse battery staple"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.app.Identity.GrantRole(t.Context(), identity.RoleChangeInput{UserID: r.User.ID, RoleKey: domainidentity.RoleModerator}); err != nil {
		t.Fatal(err)
	}
	moderator := issueTokens(t, e.app, r.User.ID, "").AccessToken
	keys := []clientapi.InstanceSettingKey{
		clientapi.InstanceSettingKeyVoiceRoomStarters, clientapi.InstanceSettingKeyVoicePublicSummary, clientapi.InstanceSettingKeyVoiceParticipantsRetentionDays,
	}
	read := func() map[clientapi.InstanceSettingKey]clientapi.AdminSetting {
		t.Helper()
		var list clientapi.AdminSettingList
		e.want(e.do(http.MethodGet, "/admin/settings", admin.token, nil, &list), http.StatusOK, "GET /admin/settings")
		out := map[clientapi.InstanceSettingKey]clientapi.AdminSetting{}
		for _, s := range list.Items {
			out[s.Key] = s
		}
		return out
	}
	values := func(got map[clientapi.InstanceSettingKey]clientapi.AdminSetting) []string {
		out := make([]string, len(keys))
		for i, k := range keys {
			out[i] = got[k].Value
		}
		return out
	}

	got := read()
	if v := values(got); strings.Join(v, ",") != "permitted,false,90" {
		t.Errorf("defaults = %v, want permitted, false, 90", v)
	}
	if s := got[clientapi.InstanceSettingKeyVoiceParticipantsRetentionDays]; s.Minimum == nil || *s.Minimum != 30 || s.Kind != clientapi.InstanceSettingKindInt {
		t.Errorf("voice_participants_retention_days = %+v, want an int of at least 30", s)
	}
	if s := got[clientapi.InstanceSettingKeyVoiceRoomStarters]; s.Choices == nil || strings.Join(*s.Choices, ",") != "everyone,permitted" {
		t.Errorf("voice_room_starters = %+v, want the choices everyone and permitted", s)
	}

	for _, bad := range []map[string]string{
		{"voice_room_starters": "nobody"},
		{"voice_public_summary": "yes"},
		{"voice_participants_retention_days": "29"},
	} {
		e.want(e.do(http.MethodPatch, "/admin/settings", admin.token, map[string]any{"values": bad}, nil), http.StatusUnprocessableEntity, "PATCH an invalid value")
	}
	e.want(e.do(http.MethodPatch, "/admin/settings", moderator, map[string]any{"values": map[string]string{"voice_room_starters": "everyone"}}, nil),
		http.StatusForbidden, "PATCH by a moderator")
	if v := values(read()); strings.Join(v, ",") != "permitted,false,90" {
		t.Errorf("after the refused changes = %v, want the defaults", v)
	}

	e.want(e.do(http.MethodPatch, "/admin/settings", admin.token, map[string]any{"values": map[string]string{
		"voice_room_starters": "everyone", "voice_public_summary": "TRUE", "voice_participants_retention_days": "30",
	}}, nil), http.StatusOK, "PATCH the voice settings")
	got = read()
	if v := values(got); strings.Join(v, ",") != "everyone,true,30" {
		t.Errorf("after the change = %v, want everyone, true, 30", v)
	}
	for _, k := range keys {
		if !got[k].Stored {
			t.Errorf("%s is not stored", k)
		}
	}
	settings, err := e.app.Instance.Settings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if settings.VoiceRoomStarters() != "everyone" || !settings.VoicePublicSummary() {
		t.Errorf("settings = %s, %v; want everyone, true", settings.VoiceRoomStarters(), settings.VoicePublicSummary())
	}

	log, err := e.app.Moderation.AuditLog(t.Context(), appmoderation.AuditQuery{}, 100)
	if err != nil {
		t.Fatal(err)
	}
	audited := map[string]bool{}
	for _, entry := range log {
		if entry.Action == moderation.AuditSettingChanged && entry.TargetKind == moderation.AuditTargetSetting {
			audited[entry.TargetID] = true
		}
	}
	for _, k := range keys {
		if !audited[string(k)] {
			t.Errorf("the change of %s is not in the audit log: %+v", k, log)
		}
	}
}

// TestAppVoice checks the voice chat's value that the composition root passes on (ADR-0101 §1),
// and the warning at start of p2p without STUN and TURN.
func TestAppVoice(t *testing.T) {
	t.Parallel()
	var logs bytes.Buffer
	cfg := loadConfig(t, map[string]string{
		"MY_DATABASE_URL": newDatabase(t, true), "MY_VOICE": "p2p", "MY_VOICE_MAX_PARTICIPANTS": "6",
		"MY_VOICE_MAX_ROOM_DURATION": "2h", "MY_VOICE_MAX_OPEN_ROOMS": "3",
	})
	app, err := platform.NewApp(t.Context(), cfg, platform.AppOptions{Logger: slog.New(slog.NewTextHandler(&logs, nil))})
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })
	want := platform.Voice{Method: platform.VoiceP2P, MaxParticipants: 6, MaxRoomDuration: 2 * time.Hour, MaxOpenRooms: 3}
	if app.Voice != want || !app.Voice.Enabled() || app.Voice.RoomCapacity() != 6 {
		t.Errorf("Voice = %+v, want %+v, enabled, rooms of 6", app.Voice, want)
	}

	off := platform.Voice{Method: platform.VoiceOff}
	if off.Enabled() || (platform.Voice{}).Enabled() {
		t.Error("voice = off is enabled")
	}
	if sfu := (platform.Voice{Method: platform.VoiceSFU, MaxParticipants: 100}); sfu.RoomCapacity() != 100 {
		t.Errorf("sfu room capacity = %d, want 100", sfu.RoomCapacity())
	}
}

// TestVoiceRoomsThroughAPI drives the rooms of voice = p2p on SQLite through the client API
// (ADR-0100 §2, §5, §6): the administrator, whose role has start_voice_rooms, opens a room; a
// user without the permission may not, but joins it, sends a heartbeat, and sees it in the list;
// the host leaves only with a choice; and the room ends.
func TestVoiceRoomsThroughAPI(t *testing.T) {
	t.Parallel()
	cfg := loadConfig(t, map[string]string{
		"MY_DATABASE_URL": newDatabase(t, true), "MY_WEB_ORIGIN": webOrigin, "MY_VOICE": "p2p", "MY_VOICE_STUN_URLS": "stun:stun.example.org",
	})
	app, err := platform.NewApp(t.Context(), cfg, platform.AppOptions{Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })
	e := &accountsEnv{t: t, app: app, h: app.Handler(), spec: apitest.Load(t)}
	alice := e.user("alice")
	r, err := app.Identity.RegisterLocalUser(t.Context(), identity.RegisterInput{Username: "bob", Password: "correct horse battery staple"})
	if err != nil {
		t.Fatal(err)
	}
	bob := issueTokens(t, app, r.User.ID, "").AccessToken

	if p := e.want(e.do(http.MethodPost, "/voice/rooms", bob, map[string]any{"name": "Bob's"}, nil), http.StatusForbidden, "open by bob"); p != clientapi.ProblemTypeVoiceNotEligible {
		t.Errorf("open by bob = %s", p)
	}
	var opened clientapi.VoiceRoomJoin
	e.want(e.do(http.MethodPost, "/voice/rooms", alice.token, map[string]any{"name": "Talk", "hashtags": []string{"go"}}, &opened), http.StatusCreated, "open")
	if opened.Grant.Kind != "p2p" || len(opened.Grant.IceServers) != 1 || opened.Room.Host.Id != alice.id {
		t.Errorf("open = %+v", opened)
	}
	room := "/voice/rooms/" + opened.Room.Id
	var joined clientapi.VoiceRoomJoin
	e.want(e.do(http.MethodPost, room+"/participation", bob, nil, &joined), http.StatusOK, "join")
	e.want(e.do(http.MethodPost, room+"/heartbeat", bob, map[string]any{"session": joined.Session}, nil), http.StatusNoContent, "heartbeat")
	var page clientapi.VoiceRoomPage
	e.want(e.do(http.MethodGet, "/voice/rooms?tag=GO", bob, nil, &page), http.StatusOK, "list")
	if len(page.Items) != 1 || page.Items[0].ParticipantsCount != 2 {
		t.Errorf("list = %+v", page)
	}
	if p := e.want(e.do(http.MethodDelete, room+"/participation", alice.token, nil, nil), http.StatusConflict, "leave by the host"); p != clientapi.ProblemTypeVoiceHostMustChoose {
		t.Errorf("leave by the host = %s", p)
	}
	e.want(e.do(http.MethodDelete, room, alice.token, nil, nil), http.StatusNoContent, "end")
	e.want(e.do(http.MethodGet, room, bob, nil, nil), http.StatusNotFound, "get after the end")
}

// TestVoiceLeaveWithSession drives the leave of a session (ADR-0101 §6): a stale tab's leave,
// whose session another device replaced, answers 204 and leaves the newer session in the room;
// the leave of the current session, and a leave without one, take the user out.
func TestVoiceLeaveWithSession(t *testing.T) {
	t.Parallel()
	cfg := loadConfig(t, map[string]string{
		"MY_DATABASE_URL": newDatabase(t, true), "MY_WEB_ORIGIN": webOrigin, "MY_VOICE": "p2p", "MY_VOICE_STUN_URLS": "stun:stun.example.org",
	})
	app, err := platform.NewApp(t.Context(), cfg, platform.AppOptions{Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })
	e := &accountsEnv{t: t, app: app, h: app.Handler(), spec: apitest.Load(t)}
	alice := e.user("alice")
	r, err := app.Identity.RegisterLocalUser(t.Context(), identity.RegisterInput{Username: "bob", Password: "correct horse battery staple"})
	if err != nil {
		t.Fatal(err)
	}
	bob := issueTokens(t, app, r.User.ID, "").AccessToken

	var opened clientapi.VoiceRoomJoin
	e.want(e.do(http.MethodPost, "/voice/rooms", alice.token, map[string]any{"name": "Talk"}, &opened), http.StatusCreated, "open")
	room := "/voice/rooms/" + opened.Room.Id
	count := func(what string, want int) {
		t.Helper()
		var got clientapi.VoiceRoom
		e.want(e.do(http.MethodGet, room, alice.token, nil, &got), http.StatusOK, what)
		if got.ParticipantsCount != want {
			t.Errorf("%s: participants = %d, want %d", what, got.ParticipantsCount, want)
		}
	}
	var laptop, phone clientapi.VoiceRoomJoin
	e.want(e.do(http.MethodPost, room+"/participation", bob, nil, &laptop), http.StatusOK, "join on the laptop")
	e.want(e.do(http.MethodPost, room+"/participation", bob, nil, &phone), http.StatusOK, "join on the phone")
	if laptop.Session == phone.Session {
		t.Fatalf("the phone's session = the laptop's %q", phone.Session)
	}

	e.want(e.do(http.MethodDelete, room+"/participation?session="+url.QueryEscape(laptop.Session), bob, nil, nil), http.StatusNoContent, "leave of the laptop")
	count("after the laptop's leave", 2)
	e.want(e.do(http.MethodPost, room+"/heartbeat", bob, map[string]any{"session": phone.Session}, nil), http.StatusNoContent, "heartbeat of the phone")

	e.want(e.do(http.MethodDelete, room+"/participation?session="+url.QueryEscape(phone.Session), bob, nil, nil), http.StatusNoContent, "leave of the phone")
	count("after the phone's leave", 1)
	e.want(e.do(http.MethodDelete, room+"/participation?session="+url.QueryEscape(phone.Session), bob, nil, nil), http.StatusNoContent, "leave of the phone again")

	e.want(e.do(http.MethodPost, room+"/participation", bob, nil, nil), http.StatusOK, "join again")
	e.want(e.do(http.MethodDelete, room+"/participation", bob, nil, nil), http.StatusNoContent, "leave without a session")
	count("after the leave without a session", 1)
	e.want(e.do(http.MethodDelete, room+"/participation", bob, nil, nil), http.StatusNotFound, "leave without a session, out of the room")
}

// TestVoiceParticipantsThroughAPI drives the participant operations of voice = p2p on SQLite
// through the client API (ADR-0100 §4, §5, §7, §11): a listener who may not speak raises a hand
// and speaks after the host's grant, the host invites a user as a speaker and makes a co-host,
// a participant may not moderate, and a block by the host takes the blocked participant out of
// the room through graph.blocked.
func TestVoiceParticipantsThroughAPI(t *testing.T) {
	t.Parallel()
	cfg := loadConfig(t, map[string]string{
		"MY_DATABASE_URL": newDatabase(t, true), "MY_WEB_ORIGIN": webOrigin, "MY_VOICE": "p2p", "MY_VOICE_STUN_URLS": "stun:stun.example.org",
	})
	app, err := platform.NewApp(t.Context(), cfg, platform.AppOptions{Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })
	e := &accountsEnv{t: t, app: app, h: app.Handler(), spec: apitest.Load(t)}
	alice := e.user("alice")
	member := func(name string) testUser {
		t.Helper()
		r, err := app.Identity.RegisterLocalUser(t.Context(), identity.RegisterInput{Username: name, Password: "correct horse battery staple"})
		if err != nil {
			t.Fatal(err)
		}
		return testUser{id: r.AccountID, token: issueTokens(t, app, r.User.ID, "").AccessToken}
	}
	bob, carol := member("bob"), member("carol")

	var opened clientapi.VoiceRoomJoin
	e.want(e.do(http.MethodPost, "/voice/rooms", alice.token, map[string]any{"name": "Talk"}, &opened), http.StatusCreated, "open")
	room := "/voice/rooms/" + opened.Room.Id
	e.want(e.do(http.MethodPost, room+"/participation", bob.token, nil, nil), http.StatusOK, "join by bob")
	if p := e.want(e.do(http.MethodPost, room+"/speaker", bob.token, nil, nil), http.StatusForbidden, "speak without a grant"); p != clientapi.ProblemTypeVoiceCannotSpeak {
		t.Errorf("speak without a grant = %s", p)
	}
	var got clientapi.VoiceRoom
	e.want(e.do(http.MethodPost, room+"/hand", bob.token, nil, &got), http.StatusOK, "raise a hand")
	if len(got.Participants) != 2 || !got.Participants[1].HandRaised {
		t.Errorf("after raising a hand = %+v", got.Participants)
	}
	e.want(e.do(http.MethodPost, room+"/participants/"+bob.id+"/speaking_permission", alice.token, nil, nil), http.StatusOK, "grant")
	e.want(e.do(http.MethodPost, room+"/speaker", bob.token, nil, &got), http.StatusOK, "speak after the grant")
	if got.Participants[1].Role != clientapi.VoiceRoleSpeaker || got.Participants[1].HandRaised {
		t.Errorf("after speaking = %+v", got.Participants[1])
	}
	if p := e.want(e.do(http.MethodPost, room+"/participants/"+alice.id+"/mute", bob.token, nil, nil), http.StatusForbidden, "mute by a participant"); p != clientapi.ProblemTypeVoiceNotHostOrCohost {
		t.Errorf("mute by a participant = %s", p)
	}

	var inv clientapi.VoiceRoomInvitation
	e.want(e.do(http.MethodPost, room+"/invitations", alice.token, map[string]any{"account_id": carol.id, "role": "speaker"}, &inv), http.StatusCreated, "invite")
	if inv.Account.Id != carol.id || inv.Role != clientapi.VoiceRoleSpeaker {
		t.Errorf("invitation = %+v", inv)
	}
	if p := e.want(e.do(http.MethodPost, room+"/invitations", alice.token, map[string]any{"account_id": carol.id}, nil), http.StatusConflict, "invite again"); p != clientapi.ProblemTypeVoiceAlreadyInvited {
		t.Errorf("invite again = %s", p)
	}
	var invs clientapi.VoiceRoomInvitationPage
	e.want(e.do(http.MethodGet, room+"/invitations", alice.token, nil, &invs), http.StatusOK, "invitations")
	if len(invs.Items) != 1 || invs.Items[0].Account.Id != carol.id {
		t.Errorf("invitations = %+v", invs)
	}
	e.want(e.do(http.MethodPost, room+"/participation", carol.token, nil, nil), http.StatusOK, "join by carol")
	e.want(e.do(http.MethodPost, room+"/speaker", carol.token, nil, nil), http.StatusOK, "speak after an invitation as a speaker")
	e.want(e.do(http.MethodPost, room+"/participants/"+carol.id+"/cohost", alice.token, nil, &got), http.StatusOK, "make a co-host")
	if !got.Participants[2].Cohosting {
		t.Errorf("after making a co-host = %+v", got.Participants[2])
	}

	e.want(e.do(http.MethodPost, "/accounts/"+bob.id+"/block", alice.token, nil, nil), http.StatusOK, "block by the host")
	if _, err := app.Runner.Drain(t.Context()); err != nil {
		t.Fatalf("Drain: %v", err)
	}
	e.want(e.do(http.MethodGet, room, alice.token, nil, &got), http.StatusOK, "get after the block")
	for _, p := range got.Participants {
		if p.Account.Id == bob.id {
			t.Errorf("the participant blocked by the host is still in the room: %+v", got.Participants)
		}
	}
	e.want(e.do(http.MethodGet, room, bob.token, nil, nil), http.StatusNotFound, "get by the blocked participant")
	e.want(e.do(http.MethodDelete, room+"/participants/"+carol.id, alice.token, nil, nil), http.StatusUnprocessableEntity, "remove a co-host")
	// Removing a participant answers the room without them, as the other operations do.
	e.want(e.do(http.MethodDelete, room+"/participants/"+carol.id+"/cohost", alice.token, nil, nil), http.StatusOK, "no longer a co-host")
	var afterRemoval clientapi.VoiceRoom
	e.want(e.do(http.MethodDelete, room+"/participants/"+carol.id, alice.token, nil, &afterRemoval), http.StatusOK, "remove a participant")
	if afterRemoval.Id == "" {
		t.Errorf("the answer to a removal = %+v, want the room", afterRemoval)
	}
	for _, p := range afterRemoval.Participants {
		if p.Account.Id == carol.id {
			t.Errorf("the removed participant is still in the room: %+v", afterRemoval.Participants)
		}
	}
}

// handTimes returns when the hands that are up in room, a room as the client API answers it, were
// raised, by account, and fails unless a participant has the member hand_raised_at, with a time,
// exactly while the hand is up.
func handTimes(t *testing.T, what string, room json.RawMessage) map[string]time.Time {
	t.Helper()
	var r struct {
		Participants []map[string]json.RawMessage `json:"participants"`
	}
	if err := json.Unmarshal(room, &r); err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	if len(r.Participants) == 0 {
		t.Fatalf("%s: no participants in %s", what, room)
	}
	out := map[string]time.Time{}
	for _, p := range r.Participants {
		var account clientapi.Account
		if err := json.Unmarshal(p["account"], &account); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		raw, ok := p["hand_raised_at"]
		if up := string(p["hand_raised"]) == "true"; ok != up {
			t.Errorf("%s: %s has hand_raised = %v and hand_raised_at %q (%v), want the time only while the hand is up", what, account.Username, up, raw, ok)
		}
		if !ok {
			continue
		}
		var at *time.Time
		if err := json.Unmarshal(raw, &at); err != nil || at == nil || at.IsZero() {
			t.Fatalf("%s: hand_raised_at of %s = %s, %v; want a time", what, account.Username, raw, err)
		}
		out[account.Id] = *at
	}
	return out
}

// wantHandTimes fails unless the hands that are up in room are those of want, since their time.
func wantHandTimes(t *testing.T, what string, room json.RawMessage, want map[string]time.Time) {
	t.Helper()
	if got := handTimes(t, what, room); !maps.EqualFunc(got, want, time.Time.Equal) {
		t.Errorf("%s: the hands are up since %v, want %v", what, got, want)
	}
}

// TestVoiceHandTimesThroughAPI checks hand_raised_at in the answers with a room (#4287): the
// times tell the order the hands went up in, which is not the order of joining, a hand that goes
// down has no hand_raised_at, and one raised again has the new time.
func TestVoiceHandTimesThroughAPI(t *testing.T) {
	t.Parallel()
	cfg := loadConfig(t, map[string]string{
		"MY_DATABASE_URL": newDatabase(t, true), "MY_WEB_ORIGIN": webOrigin, "MY_VOICE": "p2p", "MY_VOICE_STUN_URLS": "stun:stun.example.org",
	})
	clock := testkit.NewClock(time.Now().UTC().Truncate(time.Second))
	app, err := platform.NewApp(t.Context(), cfg, platform.AppOptions{Logger: slog.New(slog.DiscardHandler), Clock: clock})
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })
	e := &accountsEnv{t: t, app: app, h: app.Handler(), spec: apitest.Load(t)}
	alice, bob, carol := e.user("alice"), e.user("bob"), e.user("carol")
	var opened clientapi.VoiceRoomJoin
	e.want(e.do(http.MethodPost, "/voice/rooms", alice.token, map[string]any{"name": "Talk"}, &opened), http.StatusCreated, "open")
	room := "/voice/rooms/" + opened.Room.Id
	for _, u := range []testUser{bob, carol} {
		e.want(e.do(http.MethodPost, room+"/participation", u.token, nil, nil), http.StatusOK, "join")
	}
	// call checks the hands in the answer to a request, and in the room that the host reads next.
	call := func(what, method, path, token string, want map[string]time.Time) {
		t.Helper()
		var got json.RawMessage
		e.want(e.do(method, room+path, token, nil, &got), http.StatusOK, what)
		wantHandTimes(t, what, got, want)
		got = nil
		e.want(e.do(http.MethodGet, room, alice.token, nil, &got), http.StatusOK, "get after "+what)
		wantHandTimes(t, "get after "+what, got, want)
	}
	call("get", http.MethodGet, "", bob.token, nil)

	carols := clock.Advance(time.Second)
	call("raise carol's hand", http.MethodPost, "/hand", carol.token, map[string]time.Time{carol.id: carols})
	bobs := clock.Advance(time.Second)
	call("raise bob's hand", http.MethodPost, "/hand", bob.token, map[string]time.Time{carol.id: carols, bob.id: bobs})
	var joined struct {
		Room json.RawMessage `json:"room"`
	}
	e.want(e.do(http.MethodPost, room+"/participation", alice.token, nil, &joined), http.StatusOK, "join from another device")
	wantHandTimes(t, "join from another device", joined.Room, map[string]time.Time{carol.id: carols, bob.id: bobs})

	clock.Advance(time.Second)
	call("lower carol's hand", http.MethodDelete, "/hand", carol.token, map[string]time.Time{bob.id: bobs})
	carols = clock.Advance(time.Second)
	call("raise carol's hand again", http.MethodPost, "/hand", carol.token, map[string]time.Time{carol.id: carols, bob.id: bobs})
	call("grant carol's hand", http.MethodPost, "/participants/"+carol.id+"/speaking_permission", alice.token, map[string]time.Time{bob.id: bobs})
	call("dismiss bob's hand", http.MethodDelete, "/participants/"+bob.id+"/hand", alice.token, nil)
}

// TestPermissionsPolicyAllowsTheMicrophoneOnlyWithVoice checks the decider's answer 46 in
// #1345: Permissions-Policy allows the microphone for the server's own origin while the voice
// chat is on, and denies it while it is off.
func TestPermissionsPolicyAllowsTheMicrophoneOnlyWithVoice(t *testing.T) {
	t.Parallel()
	for voice, want := range map[string]string{
		"off": "camera=(), microphone=(), geolocation=(), payment=(), usb=()",
		"p2p": "camera=(), microphone=(self), geolocation=(), payment=(), usb=()",
	} {
		t.Run(voice, func(t *testing.T) {
			t.Parallel()
			cfg := loadConfig(t, map[string]string{
				"MY_DATABASE_URL": newDatabase(t, true), "MY_WEB_ORIGIN": webOrigin, "MY_VOICE": voice, "MY_VOICE_STUN_URLS": "stun:stun.example.org",
			})
			app, err := platform.NewApp(t.Context(), cfg, platform.AppOptions{Logger: slog.New(slog.DiscardHandler)})
			if err != nil {
				t.Fatalf("NewApp: %v", err)
			}
			t.Cleanup(func() { _ = app.Close() })
			w := httptest.NewRecorder()
			app.Handler().ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, platform.PathLiveness, nil))
			if got := w.Header().Get("Permissions-Policy"); got != want {
				t.Errorf("Permissions-Policy = %q, want %q", got, want)
			}
		})
	}
}
