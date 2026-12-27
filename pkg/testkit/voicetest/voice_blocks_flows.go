// SPDX-License-Identifier: AGPL-3.0-only

package voicetest

import (
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/uow"
	appvoice "github.com/mycroblog/my/internal/app/voice"
	"github.com/mycroblog/my/internal/domain/voice"
)

// The cases of VoiceRoomsFlows for the blocks and the mutes of the people in a room (ADR-0100 §18).

// silently records a block of blocked by blocker without its event, as a block that no evaluation of
// the room has seen yet.
func (e *roomsEnv) silently(blocker, blocked string) {
	e.members.set(func() { e.members.blocks[[2]string{blocker, blocked}] = true })
}

func (e *roomsEnv) setMute(account, target string, muted bool) {
	e.members.set(func() { e.members.mutes[[2]string{account, target}] = muted })
}

// roomsLeaver is a participant with an open room stream, to check how the participation ended.
type roomsLeaver struct {
	participation string
	stream        appvoice.RoomStream
}

// watch opens the room stream of a session of account.
func (e *roomsEnv) watch(t *testing.T, room, account, session string) roomsLeaver {
	t.Helper()
	return roomsLeaver{e.wantParticipant(t, room, account, true).ParticipationID, e.openStream(t, account, room, session)}
}

// wantOutByBlock checks that account left the room by a block: the record says blocked, and the
// stream only that the user can no longer be in the room.
func (e *roomsEnv) wantOutByBlock(t *testing.T, what, room, account string, l roomsLeaver) {
	t.Helper()
	if _, in := e.participants(t, room)[account]; in {
		t.Errorf("%s is still in the room", what)
		return
	}
	if end, err := e.h.Voice.FindParticipationEnd(t.Context(), nil, l.participation); err != nil || end.Reason != voice.BlockedInRoom {
		t.Errorf("the recorded end of %s = %q, %v; want %q", what, end.Reason, err, voice.BlockedInRoom)
	}
	if s := e.streamState(t, l.stream); s.End != appvoice.StreamRemoved || s.Reason != appvoice.ReasonUnavailable {
		t.Errorf("the stream of %s = %s %s, want %s %s", what, s.End, s.Reason, appvoice.StreamRemoved, appvoice.ReasonUnavailable)
	}
}

// trues returns the keys of m that hold true, in order.
func trues(m map[string]bool) []string {
	var out []string
	for k, v := range m {
		if v {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

// roomsMarks checks that the marks of a room name the people whom the viewer blocks and mutes, apart,
// that the other side learns nothing, and that the viewer's own presence never counts.
func roomsMarks(t *testing.T, e *roomsEnv) {
	host, bob, carol, dave := e.account(true), e.account(false), e.account(false), e.account(false)
	opened := e.open(t, host, appvoice.SettingsInput{})
	r := opened.Room.ID
	sessions := map[string]string{host: opened.Session}
	for _, a := range []string{bob, carol, dave} {
		sessions[a] = e.join(t, a, r).Session
	}
	everybody := []string{host, bob, carol, dave}
	want := func(when, account string, blocks, mutes, hidden []string) {
		t.Helper()
		others := slices.DeleteFunc(slices.Clone(everybody), func(a string) bool { return a == account })
		m, err := e.svc.Marks(t.Context(), account, others)
		if err != nil {
			t.Fatalf("Marks %s: %v", when, err)
		}
		s := e.streamState(t, e.openStream(t, account, r, sessions[account]))
		for from, m := range map[string]appvoice.Marks{"Marks": m, "StreamState": s.Marks} {
			if got := trues(m.Blocks); !slices.Equal(got, blocks) {
				t.Errorf("%s: the blocks of %s = %v, want %v", when, from, got, blocks)
			}
			if got := trues(m.Mutes); !slices.Equal(got, mutes) {
				t.Errorf("%s: the mutes of %s = %v, want %v", when, from, got, mutes)
			}
		}
		if got := trues(s.Blocked); !slices.Equal(got, hidden) {
			t.Errorf("%s: the hidden reactions = %v, want those of %v", when, got, hidden)
		}
	}
	want("without a block", bob, nil, nil, nil)
	e.block(t, bob, carol)
	e.setMute(bob, dave, true)
	want("of the blocker", bob, []string{carol}, []string{dave}, []string{carol})
	want("of the blocked", carol, nil, nil, []string{bob})
	want("of the muted", dave, nil, nil, nil)
	want("of a bystander", host, nil, nil, nil)

	e.silently(bob, bob)
	e.setMute(bob, bob, true)
	want("of the blocker, on itself", bob, []string{carol}, []string{dave}, []string{carol})
}

// hostChangeCast are the people of a room whose host changes.
type hostChangeCast struct {
	room, host, next string
	sessions         map[string]string
	// bystander has no relation with next.
	bystander string
}

// keepOthers advances the clock by d with the heartbeats of everybody but the host.
func (e *roomsEnv) keepOthers(t *testing.T, c *hostChangeCast, d time.Duration) {
	t.Helper()
	joined := map[string]appvoice.Joined{}
	for account, session := range c.sessions {
		if account != c.host {
			joined[account] = appvoice.Joined{Session: session}
		}
	}
	e.keep(t, c.room, d, joined)
}

// toTheEndOfTheGrace goes on to 20 seconds before the grace of the absent host ends.
func (e *roomsEnv) toTheEndOfTheGrace(t *testing.T, c *hostChangeCast) {
	t.Helper()
	g, err := e.h.Voice.FindHostGrace(t.Context(), nil, c.room)
	if err != nil {
		t.Fatalf("the grace of the host: %v", err)
	}
	e.keepOthers(t, c, g.EndsAt.Sub(e.clock.Now())-20*time.Second)
}

// hostChange is one way a room gets the host next.
type hostChange struct {
	name string
	// auto is a change without a choice of the host: next is a co-host who takes over.
	auto bool
	// scheduled is a room that a schedule opened, whose host never came.
	scheduled bool
	// stays is whether the former host stays in the room when no block says otherwise.
	stays bool
	// approach goes on to just before the change, when it needs time.
	approach func(t *testing.T, e *roomsEnv, c *hostChangeCast)
	// change changes the host; it runs again for an automatic change that waited.
	change func(t *testing.T, e *roomsEnv, c *hostChangeCast) error
}

func hostChanges() []hostChange {
	pastTheGrace := func(t *testing.T, e *roomsEnv, _ *hostChangeCast) error {
		e.clock.Advance(21 * time.Second)
		return e.svc.Sweep(t.Context())
	}
	return []hostChange{
		{name: "handing over", stays: true, change: func(t *testing.T, e *roomsEnv, c *hostChangeCast) error {
			_, err := e.svc.HandOver(t.Context(), c.host, c.room, c.next)
			return err
		}},
		{name: "leaving with a next host", change: func(t *testing.T, e *roomsEnv, c *hostChangeCast) error {
			return e.svc.Leave(t.Context(), c.host, c.room, appvoice.LeaveInput{NextHostID: c.next})
		}},
		{name: "the end of the host's grace", auto: true, approach: func(t *testing.T, e *roomsEnv, c *hostChangeCast) {
			e.keepOthers(t, c, time.Minute)
			e.toTheEndOfTheGrace(t, c)
		}, change: pastTheGrace},
		{name: "a host who lost the eligibility", auto: true, stays: true, change: func(t *testing.T, e *roomsEnv, c *hostChangeCast) error {
			e.members.set(func() { e.members.starters[c.host] = false })
			return e.svc.CheckHosts(t.Context())
		}},
		{name: "a suspended host", auto: true, change: func(t *testing.T, e *roomsEnv, c *hostChangeCast) error {
			e.members.set(func() { e.members.inactive[c.host] = true })
			return e.svc.CheckAccount(t.Context(), c.host)
		}},
		{name: "the absent host of a schedule", auto: true, scheduled: true, approach: func(t *testing.T, e *roomsEnv, c *hostChangeCast) {
			e.toTheEndOfTheGrace(t, c)
		}, change: pastTheGrace},
	}
}

// cast opens a room for the change h with its host, unless it is absent, the next host, and a
// bystander; more join after them.
func (e *roomsEnv) cast(t *testing.T, h hostChange, more ...string) *hostChangeCast {
	t.Helper()
	c := &hostChangeCast{host: e.account(true), next: e.account(true), bystander: e.account(false), sessions: map[string]string{}}
	if h.scheduled {
		c.room = e.openScheduled(t, scheduledInput(c.host, "event:"+c.host)).ID
	} else {
		opened := e.open(t, c.host, appvoice.SettingsInput{})
		c.room, c.sessions[c.host] = opened.Room.ID, opened.Session
	}
	for _, a := range append([]string{c.next, c.bystander}, more...) {
		c.sessions[a] = e.join(t, a, c.room).Session
	}
	if h.auto {
		e.cohost(t, c.room, c.next)
	}
	return c
}

// roomsHostChangeBlocks checks, for each way a host changes, that the participants in a block relation
// with the new host leave, whichever side blocked, a co-host and a former host who would stay
// included, and that the others stay.
func roomsHostChangeBlocks(t *testing.T, e *roomsEnv) {
	for _, h := range hostChanges() {
		t.Run(h.name, func(t *testing.T) {
			blocks, blocked, cohost := e.account(false), e.account(false), e.account(false)
			c := e.cast(t, h, blocks, blocked, cohost)
			e.cohost(t, c.room, cohost)
			if h.approach != nil {
				h.approach(t, e, c)
			}
			leavers := map[string]string{blocks: "who blocks the new host", blocked: "whom the new host blocks", cohost: "the co-host in a block relation"}
			if h.stays {
				leavers[c.host] = "the former host in a block relation"
				e.silently(c.next, c.host)
			}
			e.silently(blocks, c.next)
			e.silently(c.next, blocked)
			e.silently(cohost, c.next)
			watched := map[string]roomsLeaver{}
			for a := range leavers {
				watched[a] = e.watch(t, c.room, a, c.sessions[a])
			}
			if err := h.change(t, e, c); err != nil {
				t.Fatalf("the change of host: %v", err)
			}
			if got := e.room(t, c.room); got.Head.HostAccountID != c.next || got.Head.State != voice.StateOpen {
				t.Fatalf("room = %+v, want open with the new host %s", got.Head, c.next)
			}
			for a, what := range leavers {
				e.wantOutByBlock(t, what, c.room, a, watched[a])
			}
			in := slices.Sorted(maps.Keys(e.participants(t, c.room)))
			if want := slices.Sorted(slices.Values([]string{c.next, c.bystander})); !slices.Equal(in, want) {
				t.Errorf("in the room = %v, want the new host and the bystander %v", in, want)
			}
			if err := e.svc.End(t.Context(), c.next, c.room); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// slipIn joins account to room with a live session as another process does, without the evaluation of
// the room that Join makes, which would change the host by itself.
func (e *roomsEnv) slipIn(t *testing.T, account, room string) {
	t.Helper()
	ctx := t.Context()
	p := appvoice.Participation{ID: e.ids.NewID(), RoomID: room, AccountID: account, JoinedAt: e.clock.Now()}
	session := e.ids.NewID()
	err := e.h.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		if err := e.h.Voice.InsertParticipation(ctx, tx, p); err != nil {
			return err
		}
		return tx.Emit(ctx, appvoice.ParticipationStarted{Participation: p})
	})
	if err := errors.Join(err,
		e.kv.Set(ctx, "voice.session", p.ID, []byte(session), time.Hour),
		e.kv.Set(ctx, "voice.heartbeat", session, []byte(p.ID), appvoice.HeartbeatLease),
	); err != nil {
		t.Errorf("a join by another process: %v", err)
	}
}

// roomsHostChangeRaces has someone in a block relation with the new host join during each read of the
// blocks that a change of host makes before its commit. The change either saw them and takes them out, or changes
// nothing: the host's own command fails with ErrConflict, and an automatic change waits for the
// next evaluation, after which they are out.
func roomsHostChangeRaces(t *testing.T, e *roomsEnv) {
	for _, h := range hostChanges() {
		t.Run(h.name, func(t *testing.T) {
			refused := 0
			for n := 1; n <= 20; n++ {
				c := e.cast(t, h)
				if h.approach != nil {
					h.approach(t, e, c)
				}
				newcomer := e.account(false)
				fired := false
				e.members.after("block_reads", n, func() {
					if e.room(t, c.room).Head.HostAccountID == c.next {
						return // read after the commit: a join now decides on the new host itself
					}
					fired = true
					e.slipIn(t, newcomer, c.room)
					e.silently(c.next, newcomer)
				})
				err := h.change(t, e, c)
				e.members.set(func() { delete(e.members.hooks, "block_reads") })
				if err != nil && !errors.Is(err, appvoice.ErrConflict) {
					t.Fatalf("the change with a join at read %d: %v", n, err)
				}
				if e.room(t, c.room).Head.HostAccountID == c.host {
					if !h.auto && err == nil {
						t.Fatalf("a join at read %d: the command succeeded and the host did not change", n)
					}
					refused++
					e.wantParticipant(t, c.room, newcomer, true)
					e.wantParticipant(t, c.room, c.bystander, true)
					if err := h.change(t, e, c); err != nil {
						t.Fatalf("the change after a join at read %d, again: %v", n, err)
					}
				} else if err != nil {
					t.Fatalf("a join at read %d: the host changed with %v", n, err)
				}
				if got := e.room(t, c.room).Head; got.HostAccountID != c.next || got.State != voice.StateOpen {
					t.Fatalf("after a join at read %d, room = %+v, want open with the new host", n, got)
				}
				e.wantParticipant(t, c.room, newcomer, false)
				e.wantParticipant(t, c.room, c.bystander, true)
				if err := e.svc.End(t.Context(), c.next, c.room); err != nil {
					t.Fatal(err)
				}
				if !fired {
					break
				}
			}
			if refused == 0 {
				t.Error("no join between the reads and the change held the change back")
			}
		})
	}
}

// roomsKeeperBlockedMeanwhile commits blocks between the read of the blocks that a change of host or
// a new co-host makes and its commit, whose voice.check_block makes nobody leave: once the change
// committed, those in a block relation with the new host or co-host, either way, are out, and the
// others stay.
func roomsKeeperBlockedMeanwhile(t *testing.T, e *roomsEnv) {
	changes := append(hostChanges(), hostChange{name: "a new co-host", change: func(t *testing.T, e *roomsEnv, c *hostChangeCast) error {
		_, err := e.svc.AssignCohost(t.Context(), c.host, c.room, c.next)
		return err
	}})
	for _, h := range changes {
		t.Run(h.name, func(t *testing.T) {
			blocks, blocked := e.account(false), e.account(false)
			c := e.cast(t, h, blocks, blocked)
			if h.approach != nil {
				h.approach(t, e, c)
			}
			leavers := map[string]string{blocks: "who blocks the new keeper meanwhile", blocked: "whom the new keeper blocks meanwhile"}
			watched := map[string]roomsLeaver{}
			for a := range leavers {
				watched[a] = e.watch(t, c.room, a, c.sessions[a])
			}
			fired := false
			e.members.after("blocked_among", 1, func() {
				fired = true
				block := func(blocker, blocked string) { e.block(t, blocker, blocked) }
				if h.auto {
					// The job runs on a co-host, and decides on the co-host while the change commits:
					// it then finds the new host as the one to leave, and does nothing.
					block = e.silently
				}
				block(blocks, c.next)
				block(c.next, blocked)
				e.wantParticipant(t, c.room, blocks, true)
				e.wantParticipant(t, c.room, blocked, true)
			})
			if err := h.change(t, e, c); err != nil {
				t.Fatalf("the change: %v", err)
			}
			if !fired {
				t.Fatal("the change read no blocks")
			}
			if p := e.wantParticipant(t, c.room, c.next, true); !p.Cohost() && e.room(t, c.room).Head.HostAccountID != c.next {
				t.Fatalf("%+v is neither the host nor a co-host", p)
			}
			for a, what := range leavers {
				e.wantOutByBlock(t, what, c.room, a, watched[a])
			}
			e.wantParticipant(t, c.room, c.bystander, true)
			if err := e.svc.End(t.Context(), e.room(t, c.room).Head.HostAccountID, c.room); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// roomsCandidateBlocks checks a co-host candidate of a scheduled room who joins (ADR-0100 §11, §16):
// as they become a co-host, those in a block relation with them leave, also one who joins
// meanwhile; a candidate in a block relation with the host or a co-host does not get in; and one who
// does not become a co-host makes nobody leave.
func roomsCandidateBlocks(t *testing.T, e *roomsEnv) {
	ctx := t.Context()
	scheduled := func(candidates ...string) (room, host string) {
		host = e.account(true)
		in := scheduledInput(host, "event:"+host)
		in.CohostCandidates = candidates
		return e.openScheduled(t, in).ID, host
	}

	t.Run("takes out both sides", func(t *testing.T) {
		cand, blocks, blocked, bystander := e.account(false), e.account(false), e.account(false), e.account(false)
		r, host := scheduled(cand)
		e.block(t, blocks, cand)
		e.block(t, cand, blocked)
		watched := map[string]roomsLeaver{}
		for _, a := range []string{host, blocks, blocked, bystander} {
			watched[a] = e.watch(t, r, a, e.join(t, a, r).Session)
		}
		e.join(t, cand, r)
		if p := e.wantParticipant(t, r, cand, true); !p.Cohost() {
			t.Errorf("the candidate = %+v, want a co-host", p)
		}
		e.wantOutByBlock(t, "who blocks the candidate", r, blocks, watched[blocks])
		e.wantOutByBlock(t, "whom the candidate blocks", r, blocked, watched[blocked])
		e.wantParticipant(t, r, host, true)
		e.wantParticipant(t, r, bystander, true)
	})

	t.Run("takes out who joins meanwhile", func(t *testing.T) {
		cand, blocked, late := e.account(false), e.account(false), e.account(false)
		r, host := scheduled(cand)
		e.block(t, cand, blocked)
		e.block(t, cand, late)
		e.join(t, host, r)
		e.join(t, blocked, r)
		fired := false
		e.kv.afterGet("voice.session", e.wantParticipant(t, r, blocked, true).ParticipationID, func() {
			fired = true
			e.join(t, late, r)
		})
		e.join(t, cand, r)
		if !fired {
			t.Fatal("the hook did not run")
		}
		if p := e.wantParticipant(t, r, cand, true); !p.Cohost() {
			t.Errorf("the candidate = %+v, want a co-host", p)
		}
		e.wantParticipant(t, r, blocked, false)
		e.wantParticipant(t, r, late, false)
		e.wantParticipant(t, r, host, true)
	})

	t.Run("refuses a block with the host or a co-host", func(t *testing.T) {
		for _, tc := range []struct {
			name             string
			hostIn, byCohost bool
			byCandidate      bool
		}{
			{name: "blocked by the host", hostIn: true},
			{name: "blocking the host", hostIn: true, byCandidate: true},
			{name: "blocked by the absent host"},
			{name: "blocking the absent host", byCandidate: true},
			{name: "blocked by a co-host", hostIn: true, byCohost: true},
			{name: "blocking a co-host", hostIn: true, byCohost: true, byCandidate: true},
		} {
			cand, first, guest := e.account(false), e.account(false), e.account(false)
			r, host := scheduled(first, cand)
			e.join(t, guest, r)
			e.join(t, first, r)
			if tc.hostIn {
				e.join(t, host, r)
			}
			other := host
			if tc.byCohost {
				other = first
			}
			if tc.byCandidate {
				e.block(t, cand, other)
			} else {
				e.block(t, other, cand)
			}
			e.block(t, cand, guest)
			_, err := e.svc.Join(ctx, cand, r)
			wantErr(t, "Join of a candidate "+tc.name, err, appvoice.ErrNotFound)
			e.wantParticipant(t, r, cand, false)
			e.wantParticipant(t, r, first, true)
			e.wantParticipant(t, r, guest, true)
			e.wantParticipant(t, r, host, tc.hostIn)
		}
	})

	t.Run("leaves all in without becoming a co-host", func(t *testing.T) {
		removed, guest := e.account(false), e.account(false)
		r, host := scheduled(removed)
		e.join(t, host, r)
		e.join(t, removed, r)
		if _, err := e.svc.RemoveCohost(ctx, host, r, removed); err != nil {
			t.Fatal(err)
		}
		if err := e.svc.Leave(ctx, removed, r, appvoice.LeaveInput{}); err != nil {
			t.Fatal(err)
		}
		e.join(t, guest, r)
		e.block(t, removed, guest)
		e.join(t, removed, r)
		if p := e.wantParticipant(t, r, removed, true); p.Cohost() {
			t.Errorf("the candidate whom the host removed = %+v, want no co-host", p)
		}
		e.wantParticipant(t, r, guest, true)

		fourth, blocks := e.account(false), e.account(false)
		r, host = scheduled(fourth)
		e.join(t, host, r)
		e.join(t, blocks, r)
		for range voice.MaxCohosts {
			a := e.account(false)
			e.join(t, a, r)
			if _, err := e.svc.AssignCohost(ctx, host, r, a); err != nil {
				t.Fatal(err)
			}
		}
		e.block(t, blocks, fourth)
		e.join(t, fourth, r)
		if p := e.wantParticipant(t, r, fourth, true); p.Cohost() {
			t.Errorf("the candidate past the co-hosts = %+v, want no co-host", p)
		}
		e.wantParticipant(t, r, blocks, true)
	})
}

// roomsMutedHosts checks that the list of rooms, also by hashtag and across its pages, leaves out the
// rooms of a host whom the viewer mutes, but for the one the viewer is in and those the viewer is
// invited to, and that the room itself, the profile of its host, and the card of a post show it.
func roomsMutedHosts(t *testing.T, e *roomsEnv) {
	ctx := t.Context()
	viewer, other := e.account(false), e.account(false)
	names := map[string]string{}
	open := func(name string, more ...string) (host, room string) {
		host = e.account(true)
		room = e.open(t, host, appvoice.SettingsInput{Name: name, Hashtags: []string{"go"}, Speakers: voice.SpeakersEveryone}).Room.ID
		names[room] = name
		for _, a := range more {
			e.join(t, a, room)
		}
		return host, room
	}
	guests := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = e.account(false)
		}
		return out
	}
	// The hidden rooms begin, part, and end the list, by their participants.
	mutedHost, muted := open("muted", guests(6)...)
	open("plain", guests(5)...)
	inviter, invited := open("invited", guests(4)...)
	revoker, revoked := open("revoked", guests(3)...)
	cohost, speaker := e.account(false), e.account(false)
	keeper, kept := open("muted co-host and speaker", cohost, speaker)
	inHost, _ := open("in it", viewer)
	lastHost, _ := open("muted, last")
	if _, err := e.svc.AssignCohost(ctx, keeper, kept, cohost); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Speak(ctx, speaker, kept); err != nil {
		t.Fatal(err)
	}
	for room, host := range map[string]string{invited: inviter, revoked: revoker} {
		if _, err := e.svc.Invite(ctx, host, room, viewer, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.svc.RevokeInvitation(ctx, revoker, revoked, viewer); err != nil {
		t.Fatal(err)
	}

	want := func(what, account string, rooms ...string) {
		t.Helper()
		for _, tag := range []string{"", "go"} {
			for _, limit := range []int{0, 1, 2, len(rooms)} {
				var got []string
				q := appvoice.ListQuery{Tag: tag, Limit: limit}
				for {
					page, more, err := e.svc.List(ctx, account, q)
					if err != nil {
						t.Fatal(err)
					}
					for _, r := range page {
						got = append(got, names[r.ID])
					}
					if !more {
						break
					}
					if len(page) == 0 || len(got) > len(names) {
						t.Fatalf("%s: List by %d with the tag %q does not end: %v", what, limit, tag, got)
					}
					q.After = &page[len(page)-1].Key
				}
				if !slices.Equal(got, rooms) {
					t.Errorf("%s: List by %d with the tag %q = %v, want %v", what, limit, tag, got, rooms)
				}
			}
		}
	}
	all := []string{"muted", "plain", "invited", "revoked", "muted co-host and speaker", "in it", "muted, last"}
	want("before", viewer, all...)
	for _, host := range []string{mutedHost, inviter, revoker, cohost, speaker, inHost, lastHost} {
		e.setMute(viewer, host, true)
	}
	want("muting", viewer, "plain", "invited", "muted co-host and speaker", "in it")
	want("another viewer", other, all...)
	want("the muted host", mutedHost, all...)

	if v, err := e.svc.Get(ctx, viewer, muted); err != nil || v.ID != muted {
		t.Errorf("Get of the room of a muted host = %s, %v; want it", v.ID, err)
	}
	if v, ok, err := e.svc.ProfileRoom(ctx, viewer, mutedHost); err != nil || !ok || v.ID != muted {
		t.Errorf("ProfileRoom of a muted host = %s, %v, %v; want the room", v.ID, ok, err)
	}
	if got, err := e.svc.LinkedRooms(ctx, viewer, []string{muted}); err != nil || got[muted].ID != muted {
		t.Errorf("LinkedRooms of the room of a muted host = %v, %v; want it", got, err)
	}
	e.setMute(viewer, mutedHost, false)
	want("one mute over", viewer, "muted", "plain", "invited", "muted co-host and speaker", "in it")
	if _, err := e.svc.Join(ctx, viewer, muted); err != nil {
		t.Errorf("Join of the room of a host muted before: %v", err)
	}
}
