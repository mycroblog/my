// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/dbupgrade"
	appgathering "github.com/mycroblog/my/internal/app/gathering"
	"github.com/mycroblog/my/internal/app/identity"
	"github.com/mycroblog/my/internal/domain/gathering"
	domidentity "github.com/mycroblog/my/internal/domain/identity"
	domainnotification "github.com/mycroblog/my/internal/domain/notification"
)

// blockLater makes by block on a minute after what came before, and runs the jobs. It returns the
// event_attendance_ended of an attendance that ends then.
func (e *eventEnv) blockLater(t *testing.T, by, on string) eventNotice {
	t.Helper()
	e.clock.Advance(time.Minute)
	e.block(t, by, on)
	e.drain(t)
	return e.endedNow()
}

// endedNow is the event_attendance_ended of an attendance that ends at the time of the clock.
func (e *eventEnv) endedNow() eventNotice {
	return eventNotice{domainnotification.TypeEventAttendanceEnded, domainnotification.EventAttendanceEndedKey(e.event.ID, e.clock.Now())}
}

// wantAttendees checks who answers going or maybe, as the organizer lists them, how many go, and
// who co-organizes the event.
func (e *eventEnv) wantAttendees(t *testing.T, what string, going int, coorganizers []string, want ...string) {
	t.Helper()
	v, err := e.app.Events.Get(t.Context(), e.ids["alice"], e.event.ID)
	if err != nil {
		t.Fatalf("%s: Get(alice) = %v", what, err)
	}
	as, _, err := e.app.Events.Attendees(t.Context(), e.ids["alice"], e.event.ID, "", 50)
	if err != nil {
		t.Fatalf("%s: Attendees = %v", what, err)
	}
	names := map[string]string{}
	for name, id := range e.ids {
		names[id] = name
	}
	var got, hosts []string
	for _, a := range as {
		got = append(got, names[a.AccountID])
	}
	for _, c := range v.Coorganizers {
		hosts = append(hosts, names[c.AccountID])
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) || v.Head.GoingCount != going || !slices.Equal(hosts, coorganizers) {
		t.Errorf("%s: attendees %v, %d going, co-organizers %v; want %v, %d, %v", what, got, v.Head.GoingCount, hosts, want, going, coorganizers)
	}
}

func (e *eventEnv) nameCoorganizer(t *testing.T, name string) {
	t.Helper()
	if _, err := e.app.Events.AssignCoorganizer(t.Context(), e.ids["alice"], e.event.ID, e.ids[name]); err != nil {
		t.Fatalf("AssignCoorganizer(%s) = %v", name, err)
	}
	e.drain(t)
}

// TestEventBlockEndsTheAttendance checks ADR-0161 §18 through the app: a block either way between an
// attendee and the organizer or a co-organizer ends the attendance once its job ran, the person is
// told unless the block is theirs or they had declined, again for a later attendance, and nobody
// else hears of it.
func TestEventBlockEndsTheAttendance(t *testing.T) {
	t.Parallel()
	for _, host := range []string{"alice", "bob"} {
		for _, byHost := range []bool{true, false} {
			name := host + " blocks"
			if !byHost {
				name = host + " is blocked"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				e := newEventEnv(t, "bob", "carol", "dave", "erin", "frank")
				e.nameCoorganizer(t, "bob")
				e.answer(t, "carol", gathering.AnswerGoing)
				e.answer(t, "dave", gathering.AnswerMaybe)
				e.answer(t, "erin", gathering.AnswerDeclined)
				e.answer(t, "frank", gathering.AnswerGoing)
				want := map[string][]eventNotice{}
				for _, person := range []string{"carol", "dave", "erin"} {
					pair := [2]string{host, person}
					if !byHost {
						pair = [2]string{person, host}
					}
					ended := e.blockLater(t, pair[0], pair[1])
					if byHost && person != "erin" {
						want[person] = append(want[person], ended)
					}
				}
				e.wantAttendees(t, "after the blocks", 1, []string{"bob"}, "frank")

				// Lifted, answered again, and blocked again.
				by, on := e.ids[host], e.ids["carol"]
				if !byHost {
					by, on = on, by
				}
				if _, err := e.app.Graph.Unblock(t.Context(), by, on); err != nil {
					t.Fatal(err)
				}
				e.drain(t)
				e.wantAttendees(t, "after the block was lifted", 1, []string{"bob"}, "frank")
				e.answerLater(t, "carol", gathering.AnswerGoing)
				e.wantAttendees(t, "after the new answer", 2, []string{"bob"}, "carol", "frank")
				if byHost {
					want["carol"] = append(want["carol"], e.blockLater(t, host, "carol"))
				} else {
					e.blockLater(t, "carol", host)
				}
				e.wantAttendees(t, "after the second block", 1, []string{"bob"}, "frank")
				for who := range e.ids {
					wantNotices(t, who, e.notices(t, who), want[who]...)
				}
			})
		}
	}
}

// TestEventBlockRemovesACoorganizer checks ADR-0161 §18 through the app: a block between the
// organizer and a co-organizer removes the co-organizer, who is told unless the block is theirs;
// between two co-organizers, the blocked one goes; and naming one ends the attendance of the people
// in a block with them, whoever blocked.
func TestEventBlockRemovesACoorganizer(t *testing.T) {
	t.Parallel()
	t.Run("the organizer blocks", func(t *testing.T) {
		t.Parallel()
		e := newEventEnv(t, "bob")
		e.nameCoorganizer(t, "bob")
		ended := e.blockLater(t, "alice", "bob")
		e.wantAttendees(t, "after the block", 0, nil)
		wantNotices(t, "bob", e.notices(t, "bob"), ended)
		wantNotices(t, "alice", e.notices(t, "alice"))
	})
	t.Run("the co-organizer blocks", func(t *testing.T) {
		t.Parallel()
		e := newEventEnv(t, "bob")
		e.nameCoorganizer(t, "bob")
		e.answer(t, "alice", gathering.AnswerGoing)
		e.answer(t, "bob", gathering.AnswerGoing)
		e.blockLater(t, "bob", "alice")
		e.wantAttendees(t, "after the block", 1, nil, "alice")
		wantNotices(t, "bob", e.notices(t, "bob"))
		wantNotices(t, "alice", e.notices(t, "alice"))
	})
	t.Run("a co-organizer blocks another", func(t *testing.T) {
		t.Parallel()
		e := newEventEnv(t, "bob", "carol")
		e.nameCoorganizer(t, "bob")
		e.nameCoorganizer(t, "carol")
		e.answer(t, "bob", gathering.AnswerGoing)
		e.answer(t, "carol", gathering.AnswerGoing)
		ended := e.blockLater(t, "carol", "bob")
		e.wantAttendees(t, "after the block", 1, []string{"carol"}, "carol")
		wantNotices(t, "bob", e.notices(t, "bob"), ended)
		wantNotices(t, "carol", e.notices(t, "carol"))
		wantNotices(t, "alice", e.notices(t, "alice"))
	})
	t.Run("one is named", func(t *testing.T) {
		t.Parallel()
		e := newEventEnv(t, "bob", "carol", "dave", "frank")
		for _, name := range []string{"bob", "carol", "dave", "frank"} {
			e.answer(t, name, gathering.AnswerGoing)
		}
		e.blockLater(t, "carol", "bob")
		e.blockLater(t, "bob", "dave")
		e.wantAttendees(t, "before", 4, nil, "bob", "carol", "dave", "frank")
		e.clock.Advance(time.Minute)
		e.nameCoorganizer(t, "bob")
		e.wantAttendees(t, "bob named", 2, []string{"bob"}, "bob", "frank")
		wantNotices(t, "carol", e.notices(t, "carol"), e.endedNow())
		wantNotices(t, "dave", e.notices(t, "dave"), e.endedNow())
		for _, name := range []string{"alice", "bob", "frank"} {
			wantNotices(t, name, e.notices(t, name))
		}
	})
}

// TestEventStartedKeepsItsAttendees checks through the app that a block after the start changes no
// record of the event, and that a new date of it applies the block (ADR-0161 §18).
func TestEventStartedKeepsItsAttendees(t *testing.T) {
	t.Parallel()
	e := newEventEnv(t, "carol")
	e.answer(t, "carol", gathering.AnswerGoing)
	e.drain(t)
	e.clock.Set(e.start.Add(3 * time.Hour))
	e.blockLater(t, "alice", "carol")
	e.wantAttendees(t, "started", 1, nil, "carol")
	wantNotices(t, "carol", e.notices(t, "carol"))

	e.clock.Advance(time.Minute)
	next := gathering.Schedule{StartsAt: e.start.Add(48 * time.Hour), EndsAt: e.start.Add(49 * time.Hour)}
	if _, err := e.app.Events.Update(t.Context(), e.ids["alice"], e.event.ID, appgathering.Patch{Schedule: &next}); err != nil {
		t.Fatalf("Update = %v", err)
	}
	e.drain(t)
	e.wantAttendees(t, "a new date", 0, nil)
	wantNotices(t, "carol", e.notices(t, "carol"), e.endedNow())
}

// TestEventBlockOfAnImport checks that the blocks of an imported file end the attendances as those
// made one by one do (ADR-0161 §18): of the organizer's file and of an attendee's.
func TestEventBlockOfAnImport(t *testing.T) {
	t.Parallel()
	e := newEventEnv(t, "carol", "dave", "erin", "frank")
	for _, name := range []string{"carol", "dave", "erin", "frank"} {
		e.answer(t, name, gathering.AnswerGoing)
	}
	e.drain(t)
	domain := e.app.Config.Host
	if e.app.Config.AccountDomain != "" {
		domain = e.app.Config.AccountDomain
	}
	e.clock.Advance(time.Minute)
	for _, file := range []struct{ by, text string }{
		{"alice", "carol@" + domain + "\ndave@" + domain + "\n"},
		{"erin", "alice@" + domain + "\n"},
	} {
		started, err := e.app.Imports.StartImport(t.Context(), identity.ImportInput{
			UserID: e.users[file.by], AccountID: e.ids[file.by], Kind: domidentity.ImportBlocks, Mode: domidentity.ImportMerge, Text: file.text,
		})
		if err != nil {
			t.Fatalf("StartImport(%s) = %v", file.by, err)
		}
		if err := e.app.Imports.ProcessImport(t.Context(), started.ID); err != nil {
			t.Fatalf("ProcessImport(%s) = %v", file.by, err)
		}
	}
	e.drain(t)
	e.wantAttendees(t, "after the imports", 1, nil, "frank")
	wantNotices(t, "carol", e.notices(t, "carol"), e.endedNow())
	wantNotices(t, "dave", e.notices(t, "dave"), e.endedNow())
	for _, name := range []string{"alice", "erin", "frank"} {
		wantNotices(t, name, e.notices(t, name))
	}
}

// TestEventBlockRacesAnAnswer checks on both dialects that an answer given at the same time as the
// block with the organizer never outlives it (ADR-0161 §18).
func TestEventBlockRacesAnAnswer(t *testing.T) {
	t.Parallel()
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			t.Parallel()
			people := []string{"carol", "dave", "erin", "frank", "gina", "hank"}
			e := newEventEnvOn(t, dialect, people...)
			for i, name := range people {
				by, on := "alice", name
				if i%2 == 1 {
					by, on = name, "alice"
				}
				ready := make(chan struct{})
				var wg sync.WaitGroup
				wg.Go(func() {
					<-ready
					if _, err := e.app.Events.Answer(t.Context(), e.ids[name], e.event.ID, gathering.AnswerGoing); err != nil && !errors.Is(err, appgathering.ErrNotFound) {
						t.Errorf("Answer(%s) = %v", name, err)
					}
				})
				wg.Go(func() {
					<-ready
					if _, err := e.app.Graph.Block(t.Context(), e.ids[by], e.ids[on]); err != nil {
						t.Errorf("Block(%s, %s) = %v", by, on, err)
					}
				})
				close(ready)
				wg.Wait()
			}
			e.drain(t)
			e.wantAttendees(t, "after the races", 0, nil)
		})
	}
}

// TestDataUpgradeWithdrawsBlockedAttendances checks on both dialects that `my db upgrade` has the
// step gathering.blocked_attendances, which ends the attendances that a block left behind, tells
// nobody, and may run again (ADR-0161 §18).
func TestDataUpgradeWithdrawsBlockedAttendances(t *testing.T) {
	t.Parallel()
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			t.Parallel()
			e := newEventEnvOn(t, dialect, "bob", "carol", "dave", "erin", "frank")
			ctx := t.Context()
			e.nameCoorganizer(t, "bob")
			for _, name := range []string{"bob", "carol", "dave", "erin", "frank"} {
				e.answer(t, name, gathering.AnswerGoing)
			}
			e.drain(t)
			// The jobs of these blocks have not run, as if they were made before the jobs existed.
			e.clock.Advance(time.Minute)
			e.block(t, "alice", "carol")
			e.block(t, "dave", "alice")
			e.block(t, "bob", "erin")
			steps := e.app.DataUpgrades.Steps()
			i := slices.IndexFunc(steps, func(s dbupgrade.Step) bool { return s.Key == "gathering.blocked_attendances" })
			if i < 0 || steps[i].Run == nil || steps[i].Description == "" {
				t.Fatalf("steps = %+v, want a described gathering.blocked_attendances", steps)
			}
			for range 2 {
				if err := steps[i].Run(ctx, e.app.UnitOfWork); err != nil {
					t.Fatalf("Run = %v", err)
				}
				e.wantAttendees(t, "after the step", 2, []string{"bob"}, "bob", "frank")
			}
			if _, err := e.app.DataUpgrades.Upgrade(ctx, nil); err != nil {
				t.Fatalf("Upgrade = %v", err)
			}
			e.drain(t)
			e.wantAttendees(t, "after the upgrade", 2, []string{"bob"}, "bob", "frank")
			for name := range e.ids {
				wantNotices(t, name, e.notices(t, name))
			}
		})
	}
}
