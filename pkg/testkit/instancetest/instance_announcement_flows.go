// SPDX-License-Identifier: AGPL-3.0-only

package instancetest

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appinstance "github.com/mycroblog/my/internal/app/instance"
	appmoderation "github.com/mycroblog/my/internal/app/moderation"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/instance"
	"github.com/mycroblog/my/pkg/testkit"
	"github.com/mycroblog/my/pkg/testkit/identitytest"
)

// instanceAnnouncementCases are the cases of InstanceFlows about the server-wide
// announcements (FR-726): drafts, publication, revisions, and withdrawal, the deletion of a draft
// alone, audited, the window in which
// the users see one, the list with the past ones, the administrators' pages of them by state, the times at which their notifications are
// scheduled, each user's reads and their erasure, invalid input that writes nothing, and the
// announcement_heads projection that equals a rebuild, and the published announcements that a
// process keeps for 30 seconds.
var instanceAnnouncementCases = []struct {
	name string
	run  func(t *testing.T, e *instanceEnv)
}{
	{"AnnouncementLifecycle", instanceAnnouncementLifecycle},
	{"DeletesOnlyDrafts", instanceDeletesOnlyDrafts},
	{"AnnouncementWindow", instanceAnnouncementWindow},
	{"PastAnnouncements", instancePastAnnouncements},
	{"AnnouncementPages", instanceAnnouncementPages},
	{"SchedulesAnnouncements", instanceSchedulesAnnouncements},
	{"RejectsInvalidAnnouncements", instanceRejectsInvalidAnnouncements},
	{"ErasesAnnouncementReads", instanceErasesAnnouncementReads},
	{"AnnouncementProjectionEqualsRebuild", instanceAnnouncementProjectionEqualsRebuild},
	{"KeepsPublishedAnnouncements", instanceKeepsPublishedAnnouncements},
}

const (
	announcementAdmin  = "0199f0e0-0000-7000-8000-0000000000ab"
	announcementReader = "0199f0e0-0000-7000-8000-0000000000ac"
)

func (e *instanceEnv) createAnnouncement(t *testing.T, body string, publish bool, startsAt, endsAt time.Time) instance.Announcement {
	t.Helper()
	e.clock.Advance(time.Second)
	a, err := e.service.CreateAnnouncement(t.Context(), appinstance.CreateAnnouncementInput{
		AnnouncementInput: appinstance.AnnouncementInput{Title: "Title: " + instance.AnnouncementLabel("", body), Body: body, StartsAt: startsAt, EndsAt: endsAt},
		Publish:           publish, CreatedByUserID: announcementAdmin,
	})
	if err != nil {
		t.Fatalf("CreateAnnouncement(%q) = %v", body, err)
	}
	return a
}

// shown returns the bodies of the announcements that the reader sees, with "*" before the read ones.
func (e *instanceEnv) shown(t *testing.T, userID string) []string {
	t.Helper()
	list, err := e.service.ShownAnnouncements(t.Context(), userID)
	if err != nil {
		t.Fatalf("ShownAnnouncements = %v", err)
	}
	out := []string{}
	for _, a := range list {
		mark := ""
		if a.Read {
			mark = "*"
		}
		out = append(out, mark+a.Revision.Body)
	}
	return out
}

func instanceAnnouncementLifecycle(t *testing.T, e *instanceEnv) {
	ctx := t.Context()
	draft := e.createAnnouncement(t, "# Maintenance\n\nOn **Sunday**.", false, time.Time{}, time.Time{})
	if draft.State != instance.AnnouncementDraft || !draft.PublishedAt.IsZero() || draft.Revision.RevisedByUserID != announcementAdmin ||
		!draft.CreatedAt.Equal(e.clock.Now()) {
		t.Errorf("draft = %+v, want a draft by the administrator, created now", draft)
	}
	if got := e.shown(t, announcementReader); len(got) != 0 {
		t.Errorf("shown with a draft = %q, want none", got)
	}
	if _, err := e.service.MarkAnnouncementRead(ctx, announcementReader, draft.ID); !errors.Is(err, appinstance.ErrNotFound) {
		t.Errorf("MarkAnnouncementRead(draft) = %v, want ErrNotFound", err)
	}

	e.clock.Advance(time.Second)
	published, err := e.service.PublishAnnouncement(ctx, draft.ID, announcementAdmin)
	if err != nil {
		t.Fatalf("PublishAnnouncement = %v", err)
	}
	if published.State != instance.AnnouncementPublished || !published.PublishedAt.Equal(e.clock.Now()) {
		t.Errorf("published = %+v, want published now", published)
	}
	e.clock.Advance(time.Second)
	again, err := e.service.PublishAnnouncement(ctx, draft.ID, "")
	if err != nil || !reflect.DeepEqual(again, published) {
		t.Errorf("PublishAnnouncement again = %+v, %v; want no change %+v", again, err, published)
	}

	e.clock.Advance(time.Second)
	updated, err := e.service.UpdateAnnouncement(ctx, appinstance.UpdateAnnouncementInput{
		AnnouncementID: draft.ID, AnnouncementInput: appinstance.AnnouncementInput{Title: "Maintenance on Monday", Body: "Maintenance on Monday."},
	})
	if err != nil {
		t.Fatalf("UpdateAnnouncement = %v", err)
	}
	if updated.State != instance.AnnouncementPublished || updated.Revision.ID == draft.Revision.ID ||
		updated.Revision.Body != "Maintenance on Monday." || updated.Revision.RevisedByUserID != "" || !updated.PublishedAt.Equal(published.PublishedAt) {
		t.Errorf("updated = %+v, want a new revision that stays published", updated)
	}
	if got, err := e.service.Announcement(ctx, draft.ID); err != nil || !reflect.DeepEqual(got, updated) {
		t.Errorf("Announcement = %+v, %v\nwant %+v", got, err, updated)
	}

	if got := e.shown(t, announcementReader); !reflect.DeepEqual(got, []string{"Maintenance on Monday."}) {
		t.Errorf("shown = %q, want the published announcement, unread", got)
	}
	for range 2 {
		e.clock.Advance(time.Second)
		if r, err := e.service.MarkAnnouncementRead(ctx, announcementReader, draft.ID); err != nil || !r.Read {
			t.Fatalf("MarkAnnouncementRead = %+v, %v", r, err)
		}
	}
	if got := e.shown(t, announcementReader); !reflect.DeepEqual(got, []string{"*Maintenance on Monday."}) {
		t.Errorf("shown after reading = %q, want it read", got)
	}
	if got := e.shown(t, announcementAdmin); !reflect.DeepEqual(got, []string{"Maintenance on Monday."}) {
		t.Errorf("shown to another user = %q, want it unread", got)
	}
	if r, ok, err := e.service.ShownAnnouncement(ctx, announcementReader, draft.ID); err != nil || !ok || !r.Read {
		t.Errorf("ShownAnnouncement = %+v, %v, %v; want it shown and read", r, ok, err)
	}

	e.clock.Advance(time.Second)
	withdrawn, err := e.service.WithdrawAnnouncement(ctx, draft.ID, announcementAdmin)
	if err != nil || withdrawn.State != instance.AnnouncementWithdrawn {
		t.Fatalf("WithdrawAnnouncement = %+v, %v", withdrawn, err)
	}
	if got := e.shown(t, announcementReader); len(got) != 0 {
		t.Errorf("shown after the withdrawal = %q, want none", got)
	}
	if _, ok, err := e.service.ShownAnnouncement(ctx, announcementReader, draft.ID); ok || err != nil {
		t.Errorf("ShownAnnouncement(withdrawn) = %v, %v; want not shown", ok, err)
	}
	if _, err := e.service.PublishAnnouncement(ctx, draft.ID, ""); !errors.Is(err, instance.ErrAnnouncementWithdrawn) {
		t.Errorf("PublishAnnouncement(withdrawn) = %v, want ErrAnnouncementWithdrawn", err)
	}
	if _, err := e.service.UpdateAnnouncement(ctx, appinstance.UpdateAnnouncementInput{
		AnnouncementID: draft.ID, AnnouncementInput: appinstance.AnnouncementInput{Title: "again", Body: "again"},
	}); !errors.Is(err, instance.ErrAnnouncementWithdrawn) {
		t.Errorf("UpdateAnnouncement(withdrawn) = %v, want ErrAnnouncementWithdrawn", err)
	}
	if again, err := e.service.WithdrawAnnouncement(ctx, draft.ID, ""); err != nil || !reflect.DeepEqual(again, withdrawn) {
		t.Errorf("WithdrawAnnouncement again = %+v, %v; want no change", again, err)
	}

	unknown := "0199f0e0-0000-7000-8000-0000000000ff"
	if _, err := e.service.Announcement(ctx, unknown); !errors.Is(err, appinstance.ErrNotFound) {
		t.Errorf("Announcement(unknown) = %v, want ErrNotFound", err)
	}
	if _, err := e.service.PublishAnnouncement(ctx, unknown, ""); !errors.Is(err, appinstance.ErrNotFound) {
		t.Errorf("PublishAnnouncement(unknown) = %v, want ErrNotFound", err)
	}
	if all, err := e.service.Announcements(ctx, appinstance.AnnouncementFilterAll, "", 1000); err != nil || len(all) != 1 || all[0].ID != draft.ID {
		t.Errorf("Announcements = %+v, %v; want the withdrawn one", all, err)
	}
}

func instanceDeletesOnlyDrafts(t *testing.T, e *instanceEnv) {
	ctx := t.Context()
	rec := &identitytest.AuditRecorder{}
	e.projectors.Register(appmoderation.EventAuditRecorded, func(_ context.Context, _ uow.Tx, ev uow.Event) error {
		rec.Add(ev.(appmoderation.AuditRecorded).Entry)
		return nil
	})
	draft := e.createAnnouncement(t, "A draft to drop.", false, time.Time{}, time.Time{})
	e.createAnnouncement(t, "A draft to keep.", false, time.Time{}, time.Time{})
	published := e.createAnnouncement(t, "Published.", true, time.Time{}, time.Time{})
	withdrawn := e.createAnnouncement(t, "Withdrawn.", true, time.Time{}, time.Time{})
	if _, err := e.service.WithdrawAnnouncement(ctx, withdrawn.ID, announcementAdmin); err != nil {
		t.Fatalf("WithdrawAnnouncement = %v", err)
	}

	e.clock.Advance(time.Second)
	if err := e.service.DeleteAnnouncement(ctx, draft.ID, announcementAdmin); err != nil {
		t.Fatalf("DeleteAnnouncement(draft) = %v", err)
	}
	if _, err := e.service.Announcement(ctx, draft.ID); !errors.Is(err, appinstance.ErrNotFound) {
		t.Errorf("Announcement(deleted) = %v, want ErrNotFound", err)
	}
	if err := e.service.DeleteAnnouncement(ctx, draft.ID, announcementAdmin); !errors.Is(err, appinstance.ErrNotFound) {
		t.Errorf("DeleteAnnouncement(deleted) = %v, want ErrNotFound", err)
	}
	for _, op := range []struct {
		name string
		do   func() error
	}{
		{"PublishAnnouncement", func() error { _, err := e.service.PublishAnnouncement(ctx, draft.ID, ""); return err }},
		{"UpdateAnnouncement", func() error {
			_, err := e.service.UpdateAnnouncement(ctx, appinstance.UpdateAnnouncementInput{
				AnnouncementID: draft.ID, AnnouncementInput: appinstance.AnnouncementInput{Title: "again", Body: "again"},
			})
			return err
		}},
		{"MarkAnnouncementRead", func() error { _, err := e.service.MarkAnnouncementRead(ctx, announcementReader, draft.ID); return err }},
	} {
		if err := op.do(); !errors.Is(err, appinstance.ErrNotFound) {
			t.Errorf("%s(deleted) = %v, want ErrNotFound", op.name, err)
		}
	}
	for _, a := range []instance.Announcement{published, withdrawn} {
		if err := e.service.DeleteAnnouncement(ctx, a.ID, announcementAdmin); !errors.Is(err, instance.ErrAnnouncementNotDraft) {
			t.Errorf("DeleteAnnouncement(%s) = %v, want ErrAnnouncementNotDraft", a.Revision.Body, err)
		}
	}
	listed := func() []string {
		t.Helper()
		all, err := e.service.Announcements(ctx, appinstance.AnnouncementFilterAll, "", 1000)
		if err != nil {
			t.Fatalf("Announcements = %v", err)
		}
		var out []string
		for _, a := range all {
			out = append(out, a.Revision.Body)
		}
		return out
	}
	want := []string{"Withdrawn.", "Published.", "A draft to keep."}
	if got := listed(); !reflect.DeepEqual(got, want) {
		t.Errorf("Announcements after the deletion = %q, want %q", got, want)
	}
	if err := appinstance.RebuildProjections(ctx, e.h.UnitOfWork, e.h.Instance); err != nil {
		t.Fatalf("RebuildProjections = %v", err)
	}
	if got := listed(); !reflect.DeepEqual(got, want) {
		t.Errorf("Announcements after a rebuild = %q, want %q", got, want)
	}
	var deleted []string
	for _, a := range rec.All() {
		if a.Action == appmoderation.AuditAnnouncementDeleted {
			deleted = append(deleted, a.TargetID+" "+a.TargetLabel+" by "+a.ActorUserID)
		}
	}
	if want := []string{draft.ID + " " + instance.AnnouncementLabel(draft.Revision.Title, draft.Revision.Body) + " by " + announcementAdmin}; !reflect.DeepEqual(deleted, want) {
		t.Errorf("audited deletions = %q, want %q", deleted, want)
	}
}

func instanceAnnouncementWindow(t *testing.T, e *instanceEnv) {
	start := e.clock.Now().Add(time.Hour)
	e.createAnnouncement(t, "first", true, time.Time{}, time.Time{})
	later := e.createAnnouncement(t, "later", true, start, start.Add(time.Hour))
	e.createAnnouncement(t, "second", true, time.Time{}, e.clock.Now().Add(90*time.Minute))
	if !later.Revision.StartsAt.Equal(start) || !later.Revision.EndsAt.Equal(start.Add(time.Hour)) {
		t.Errorf("window = %v..%v, want %v..%v", later.Revision.StartsAt, later.Revision.EndsAt, start, start.Add(time.Hour))
	}
	if got := e.shown(t, announcementReader); !reflect.DeepEqual(got, []string{"second", "first"}) {
		t.Errorf("shown before the window = %q, want the others, newest first", got)
	}
	e.clock.Advance(time.Hour)
	if got := e.shown(t, announcementReader); !reflect.DeepEqual(got, []string{"later", "second", "first"}) {
		t.Errorf("shown in the window = %q, want the one whose window started first", got)
	}
	e.clock.Advance(40 * time.Minute)
	if got := e.shown(t, announcementReader); !reflect.DeepEqual(got, []string{"later", "first"}) {
		t.Errorf("shown after the end of second = %q", got)
	}
	e.clock.Advance(time.Hour)
	if got := e.shown(t, announcementReader); !reflect.DeepEqual(got, []string{"first"}) {
		t.Errorf("shown after every window = %q, want first", got)
	}
}

// instancePastAnnouncements checks the list with the past announcements (ADR-0125 §3): those
// that have started to show, the ended ones included, newest ShowsFrom first, page by page,
// without the drafts, the withdrawn ones, and those whose window has not started; that one of
// them reads the same alone, with the reader's read; and that the title is trimmed and kept
// with each revision.
func instancePastAnnouncements(t *testing.T, e *instanceEnv) {
	ctx := t.Context()
	now := e.clock.Now()
	ended := e.createAnnouncement(t, "ended", true, time.Time{}, now.Add(30*time.Minute))
	draft := e.createAnnouncement(t, "draft", false, time.Time{}, time.Time{})
	future := e.createAnnouncement(t, "future", true, now.Add(48*time.Hour), time.Time{})
	withdrawn := e.createAnnouncement(t, "withdrawn", true, time.Time{}, time.Time{})
	if _, err := e.service.WithdrawAnnouncement(ctx, withdrawn.ID, announcementAdmin); err != nil {
		t.Fatal(err)
	}
	current := e.createAnnouncement(t, "current", true, time.Time{}, time.Time{})
	e.clock.Advance(time.Hour)
	var got []string
	after := appinstance.AnnouncementCursor{}
	for range 5 {
		page, more, err := e.service.PastAnnouncements(ctx, announcementReader, after, 1)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range page {
			label := a.Revision.Body
			if a.Ended {
				label += " (ended)"
			}
			got = append(got, label)
		}
		if !more {
			break
		}
		last := page[len(page)-1]
		after = appinstance.AnnouncementCursor{ShowsFrom: last.ShowsFrom(), ID: last.ID}
	}
	if want := []string{"current", "ended (ended)"}; !reflect.DeepEqual(got, want) {
		t.Errorf("past announcements = %q, want %q", got, want)
	}
	if _, ok, err := e.service.ShownAnnouncement(ctx, announcementReader, ended.ID); err != nil || ok {
		t.Errorf("ShownAnnouncement(ended) = %v, %v; want not shown", ok, err)
	}
	if a, ok, err := e.service.PastAnnouncement(ctx, announcementReader, ended.ID); err != nil || !ok || !a.Ended || a.Read {
		t.Errorf("PastAnnouncement(ended) = %+v, %v, %v; want it, ended and unread", a, ok, err)
	}
	if a, ok, err := e.service.PastAnnouncement(ctx, announcementReader, current.ID); err != nil || !ok || a.Ended || a.Read {
		t.Errorf("PastAnnouncement(current) = %+v, %v, %v; want it, not ended and unread", a, ok, err)
	}
	if _, err := e.service.MarkAnnouncementRead(ctx, announcementReader, current.ID); err != nil {
		t.Fatal(err)
	}
	if a, ok, err := e.service.PastAnnouncement(ctx, announcementReader, current.ID); err != nil || !ok || !a.Read {
		t.Errorf("PastAnnouncement(read) = %+v, %v, %v; want it read", a, ok, err)
	}
	if a, ok, err := e.service.PastAnnouncement(ctx, announcementAdmin, current.ID); err != nil || !ok || a.Read {
		t.Errorf("PastAnnouncement(of another user) = %+v, %v, %v; want it unread", a, ok, err)
	}
	for name, id := range map[string]string{
		"draft": draft.ID, "future": future.ID, "withdrawn": withdrawn.ID, "unknown": "0199f0e0-0000-7000-8000-0000000000ff",
	} {
		if _, ok, err := e.service.PastAnnouncement(ctx, announcementReader, id); err != nil || ok {
			t.Errorf("PastAnnouncement(%s) = %v, %v; want none", name, ok, err)
		}
	}
	if ids, err := e.service.ShownAnnouncementIDs(ctx); err != nil || !reflect.DeepEqual(ids, []string{current.ID}) {
		t.Errorf("ShownAnnouncementIDs = %v, %v; want only the current one", ids, err)
	}
	updated, err := e.service.UpdateAnnouncement(ctx, appinstance.UpdateAnnouncementInput{
		AnnouncementID: future.ID, AnnouncementInput: appinstance.AnnouncementInput{Title: "  Moved  ", Body: "future", StartsAt: future.Revision.StartsAt},
	})
	if err != nil || updated.Revision.Title != "Moved" {
		t.Errorf("UpdateAnnouncement(title) = %+v, %v; want the title trimmed", updated.Revision, err)
	}
}

// instanceAnnouncementPages checks the administrators' list (GET /admin/announcements): every
// announcement in any state, newest first, page by page by the ID of the last one, and each
// filter keeping the drafts, the published ones whose window has not started, those shown now,
// those whose window has ended, or the withdrawn ones, at the time of the query; an unknown
// filter is ErrInvalidValue.
func instanceAnnouncementPages(t *testing.T, e *instanceEnv) {
	ctx := t.Context()
	now := e.clock.Now()
	e.createAnnouncement(t, "ended", true, time.Time{}, now.Add(30*time.Minute))
	e.createAnnouncement(t, "draft", false, time.Time{}, time.Time{})
	e.createAnnouncement(t, "scheduled", true, now.Add(48*time.Hour), time.Time{})
	withdrawn := e.createAnnouncement(t, "withdrawn", true, time.Time{}, time.Time{})
	if _, err := e.service.WithdrawAnnouncement(ctx, withdrawn.ID, announcementAdmin); err != nil {
		t.Fatal(err)
	}
	e.createAnnouncement(t, "current", true, time.Time{}, now.Add(72*time.Hour))
	e.clock.Advance(time.Hour)

	bodies := func(list []instance.Announcement) []string {
		out := []string{}
		for _, a := range list {
			out = append(out, a.Revision.Body)
		}
		return out
	}
	var got []string
	before := ""
	for range 10 {
		page, err := e.service.Announcements(ctx, appinstance.AnnouncementFilterAll, before, 2)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, bodies(page)...)
		if len(page) < 2 {
			break
		}
		before = page[len(page)-1].ID
	}
	if want := []string{"current", "withdrawn", "scheduled", "draft", "ended"}; !reflect.DeepEqual(got, want) {
		t.Errorf("pages of every announcement = %q, want %q", got, want)
	}
	for filter, want := range map[appinstance.AnnouncementFilter][]string{
		appinstance.AnnouncementFilterDraft:     {"draft"},
		appinstance.AnnouncementFilterScheduled: {"scheduled"},
		appinstance.AnnouncementFilterShowing:   {"current"},
		appinstance.AnnouncementFilterEnded:     {"ended"},
		appinstance.AnnouncementFilterWithdrawn: {"withdrawn"},
	} {
		if list, err := e.service.Announcements(ctx, filter, "", 10); err != nil || !reflect.DeepEqual(bodies(list), want) {
			t.Errorf("Announcements(%s) = %q, %v; want %q", filter, bodies(list), err, want)
		}
	}
	e.clock.Advance(48 * time.Hour)
	if list, err := e.service.Announcements(ctx, appinstance.AnnouncementFilterShowing, "", 10); err != nil ||
		!reflect.DeepEqual(bodies(list), []string{"current", "scheduled"}) {
		t.Errorf("Announcements(showing) once the window started = %q, %v; want current and scheduled", bodies(list), err)
	}
	e.clock.Advance(24 * time.Hour)
	if list, err := e.service.Announcements(ctx, appinstance.AnnouncementFilterEnded, "", 10); err != nil ||
		!reflect.DeepEqual(bodies(list), []string{"current", "ended"}) {
		t.Errorf("Announcements(ended) once current ended = %q, %v; want current and ended", bodies(list), err)
	}
	if _, err := e.service.Announcements(ctx, "unknown", "", 10); !errors.Is(err, instance.ErrInvalidValue) {
		t.Errorf("Announcements(unknown) = %v, want ErrInvalidValue", err)
	}
}

// instanceSchedulesAnnouncements checks when an announcement is scheduled for its notifications
// (ADR-0125 §2): at its publication, at ShowsFrom, and again when a revision moves the start of
// the window before it has shown; not for a draft, nor for a revision after it has shown.
func instanceSchedulesAnnouncements(t *testing.T, e *instanceEnv) {
	ctx := t.Context()
	var scheduled []appinstance.AnnouncementScheduled
	e.projectors.Register(appinstance.EventAnnouncementScheduled, func(_ context.Context, _ uow.Tx, ev uow.Event) error {
		scheduled = append(scheduled, ev.(appinstance.AnnouncementScheduled))
		return nil
	})
	take := func() []appinstance.AnnouncementScheduled {
		out := scheduled
		scheduled = nil
		return out
	}
	start := e.clock.Now().Add(2 * time.Hour)
	draft := e.createAnnouncement(t, "draft", false, start, time.Time{})
	if got := take(); len(got) != 0 {
		t.Errorf("scheduled for a draft = %+v, want none", got)
	}
	published, err := e.service.PublishAnnouncement(ctx, draft.ID, announcementAdmin)
	if err != nil {
		t.Fatal(err)
	}
	if got := take(); len(got) != 1 || got[0].AnnouncementID != draft.ID || !got[0].ShowsFrom.Equal(start) || !published.ShowsFrom().Equal(start) {
		t.Errorf("scheduled at the publication = %+v, want at the start of the window %v", got, start)
	}
	revise := func(title string, startsAt time.Time) {
		t.Helper()
		if _, err := e.service.UpdateAnnouncement(ctx, appinstance.UpdateAnnouncementInput{
			AnnouncementID: draft.ID, AnnouncementInput: appinstance.AnnouncementInput{Title: title, Body: "draft", StartsAt: startsAt},
		}); err != nil {
			t.Fatal(err)
		}
	}
	revise("same window", start)
	if got := take(); len(got) != 0 {
		t.Errorf("scheduled for a revision of the title = %+v, want none", got)
	}
	sooner := start.Add(-time.Hour)
	revise("sooner", sooner)
	if got := take(); len(got) != 1 || !got[0].ShowsFrom.Equal(sooner) {
		t.Errorf("scheduled for a sooner start = %+v, want at %v", got, sooner)
	}
	e.clock.Advance(90 * time.Minute)
	revise("after it showed", start)
	if got := take(); len(got) != 0 {
		t.Errorf("scheduled for a revision after it showed = %+v, want none", got)
	}
	now := e.clock.Now()
	e.createAnnouncement(t, "at once", true, time.Time{}, time.Time{})
	if got := take(); len(got) != 1 || !got[0].ShowsFrom.Equal(now.Add(time.Second)) {
		t.Errorf("scheduled for an announcement published at once = %+v, want now", got)
	}
}

func instanceRejectsInvalidAnnouncements(t *testing.T, e *instanceEnv) {
	ctx := t.Context()
	now := e.clock.Now()
	for name, in := range map[string]appinstance.AnnouncementInput{
		"blank":          {Title: "t", Body: " \n\t"},
		"too long":       {Title: "t", Body: strings.Repeat("あ", instance.MaxAnnouncementBodyLength+1)},
		"NUL":            {Title: "t", Body: "a\x00b"},
		"invalid":        {Title: "t", Body: "\xff"},
		"ends first":     {Title: "t", Body: "ok", StartsAt: now.Add(time.Hour), EndsAt: now},
		"empty window":   {Title: "t", Body: "ok", StartsAt: now, EndsAt: now},
		"no title":       {Body: "ok"},
		"blank title":    {Title: " \t", Body: "ok"},
		"long title":     {Title: strings.Repeat("あ", instance.MaxAnnouncementTitleGraphemes+1), Body: "ok"},
		"two-line title": {Title: "a\nb", Body: "ok"},
		"title with NUL": {Title: "a\x00b", Body: "ok"},
		"invalid title":  {Title: "\xff", Body: "ok"},
	} {
		if _, err := e.service.CreateAnnouncement(ctx, appinstance.CreateAnnouncementInput{AnnouncementInput: in, Publish: true}); !errors.Is(err, instance.ErrInvalidValue) {
			t.Errorf("CreateAnnouncement(%s) = %v, want ErrInvalidValue", name, err)
		}
	}
	if all, err := e.service.Announcements(ctx, appinstance.AnnouncementFilterAll, "", 1000); err != nil || len(all) != 0 {
		t.Errorf("Announcements after invalid input = %+v, %v; want none", all, err)
	}
	a := e.createAnnouncement(t, "ok", false, time.Time{}, time.Time{})
	if _, err := e.service.UpdateAnnouncement(ctx, appinstance.UpdateAnnouncementInput{
		AnnouncementID: a.ID, AnnouncementInput: appinstance.AnnouncementInput{Title: "ok", Body: ""},
	}); !errors.Is(err, instance.ErrInvalidValue) {
		t.Errorf("UpdateAnnouncement(blank) = %v, want ErrInvalidValue", err)
	}
	if got, err := e.service.Announcement(ctx, a.ID); err != nil || got.Revision.ID != a.Revision.ID {
		t.Errorf("Announcement after an invalid update = %+v, %v; want unchanged", got, err)
	}
}

func instanceErasesAnnouncementReads(t *testing.T, e *instanceEnv) {
	ctx := t.Context()
	a := e.createAnnouncement(t, "hello", true, time.Time{}, time.Time{})
	for _, user := range []string{announcementReader, announcementAdmin} {
		if _, err := e.service.MarkAnnouncementRead(ctx, user, a.ID); err != nil {
			t.Fatalf("MarkAnnouncementRead(%s) = %v", user, err)
		}
	}
	step, err := e.service.EraseAccountData(ctx, appaccount.ErasureTarget{AccountID: testkit.NamedID("account"), UserID: announcementReader}, "", 100)
	if err != nil || !step.Done {
		t.Fatalf("EraseAccountData = %+v, %v", step, err)
	}
	if got := e.shown(t, announcementReader); !reflect.DeepEqual(got, []string{"hello"}) {
		t.Errorf("shown to the erased user = %q, want it unread", got)
	}
	if got := e.shown(t, announcementAdmin); !reflect.DeepEqual(got, []string{"*hello"}) {
		t.Errorf("shown to another user = %q, want it still read", got)
	}
}

func instanceAnnouncementProjectionEqualsRebuild(t *testing.T, e *instanceEnv) {
	ctx := t.Context()
	rng := rand.New(rand.NewPCG(665, 20261021)) //nolint:gosec // deterministic test input, not a secret
	var ids []string
	for round := range 3 {
		for step := range 30 {
			e.clock.Advance(time.Second)
			in := appinstance.AnnouncementInput{Title: fmt.Sprintf("title %d.%d", round, step), Body: fmt.Sprintf("announcement %d.%d", round, step)}
			var err error
			switch op := rng.IntN(5); {
			case op == 0 || len(ids) == 0:
				var a instance.Announcement
				a, err = e.service.CreateAnnouncement(ctx, appinstance.CreateAnnouncementInput{AnnouncementInput: in, Publish: rng.IntN(2) == 0})
				ids = append(ids, a.ID)
			case op == 1:
				_, err = e.service.UpdateAnnouncement(ctx, appinstance.UpdateAnnouncementInput{AnnouncementID: ids[rng.IntN(len(ids))], AnnouncementInput: in})
			case op == 2:
				_, err = e.service.PublishAnnouncement(ctx, ids[rng.IntN(len(ids))], "")
			case op == 3 && rng.IntN(3) == 0:
				_, err = e.service.WithdrawAnnouncement(ctx, ids[rng.IntN(len(ids))], "")
			case op == 4 && rng.IntN(3) == 0:
				err = e.service.DeleteAnnouncement(ctx, ids[rng.IntN(len(ids))], "")
			}
			if err != nil && !errors.Is(err, instance.ErrAnnouncementWithdrawn) && !errors.Is(err, instance.ErrAnnouncementNotDraft) &&
				!errors.Is(err, appinstance.ErrNotFound) {
				t.Fatalf("round %d step %d: %v", round, step, err)
			}
		}
		incremental, err := e.service.Announcements(ctx, appinstance.AnnouncementFilterAll, "", 1000)
		if err != nil || len(incremental) == 0 {
			t.Fatalf("round %d: Announcements = %d, %v", round, len(incremental), err)
		}
		if err := appinstance.RebuildProjections(ctx, e.h.UnitOfWork, e.h.Instance); err != nil {
			t.Fatalf("RebuildProjections = %v", err)
		}
		if rebuilt, err := e.service.Announcements(ctx, appinstance.AnnouncementFilterAll, "", 1000); err != nil || !reflect.DeepEqual(incremental, rebuilt) {
			t.Fatalf("round %d: incremental announcements differ from a rebuild (%v):\nincremental %+v\nrebuilt     %+v", round, err, incremental, rebuilt)
		}
	}
}

// countingPublishedAnnouncements counts the reads of the published announcements from the
// database.
type countingPublishedAnnouncements struct {
	appinstance.Repository
	reads int
}

func (c *countingPublishedAnnouncements) ListAnnouncements(ctx context.Context, publishedOnly bool) ([]instance.Announcement, error) {
	if publishedOnly {
		c.reads++
	}
	return c.Repository.ListAnnouncements(ctx, publishedOnly)
}

// instanceKeepsPublishedAnnouncements checks the published announcements that a process keeps for
// 30 seconds (#3718), with two services standing for two processes: the readers' lists read the
// database once within the interval, each caller with its own copy, and still follow the clock
// for the windows; a change through the same service shows at the next read, a failed one keeps
// what is kept; a change of another process shows once the interval is over, except to the reads
// of one announcement, which read the database every time.
func instanceKeepsPublishedAnnouncements(t *testing.T, e *instanceEnv) {
	ctx := t.Context()
	repo := &countingPublishedAnnouncements{Repository: e.h.Instance}
	kept := appinstance.NewService(appinstance.Deps{
		UnitOfWork: e.h.UnitOfWork, Repository: repo, Clock: e.clock, IDs: e.ids,
		Blobs: e.blobs, Sealer: e.sealer, SingleUserAccounts: e.accounts,
	})
	shown := func() []string {
		t.Helper()
		list, err := kept.ShownAnnouncements(ctx, announcementReader)
		if err != nil {
			t.Fatalf("ShownAnnouncements = %v", err)
		}
		out := []string{}
		for _, a := range list {
			mark := ""
			if a.Read {
				mark = "*"
			}
			out = append(out, mark+a.Revision.Body)
		}
		return out
	}
	past := func() []string {
		t.Helper()
		page, _, err := kept.PastAnnouncements(ctx, announcementReader, appinstance.AnnouncementCursor{}, 100)
		if err != nil {
			t.Fatalf("PastAnnouncements = %v", err)
		}
		out := []string{}
		for _, a := range page {
			label := a.Revision.Body
			if a.Ended {
				label += " (ended)"
			}
			out = append(out, label)
		}
		return out
	}
	expect := func(step string, want []string, reads int) {
		t.Helper()
		if got := shown(); !reflect.DeepEqual(got, want) || repo.reads != reads {
			t.Errorf("%s: shown = %q after %d reads, want %q after %d", step, got, repo.reads, want, reads)
		}
	}

	// Another process (e.service) writes the announcements; this one reads them once within the
	// interval.
	base := e.clock.Now()
	first := e.createAnnouncement(t, "first", true, time.Time{}, time.Time{})
	e.createAnnouncement(t, "window", true, base.Add(10*time.Second), base.Add(20*time.Second))
	draft := e.createAnnouncement(t, "draft", false, time.Time{}, time.Time{})
	keptAt := e.clock.Now()
	expect("first read", []string{"first"}, 1)
	if got := past(); !reflect.DeepEqual(got, []string{"first"}) {
		t.Errorf("past before the window = %q, want first", got)
	}
	ids, err := kept.ShownAnnouncementIDs(ctx)
	if err != nil || !reflect.DeepEqual(ids, []string{first.ID}) {
		t.Errorf("ShownAnnouncementIDs = %v, %v; want first", ids, err)
	}
	expect("repeated reads", []string{"first"}, 1)

	// Each caller gets its own copy.
	list, err := kept.ShownAnnouncements(ctx, announcementReader)
	if err != nil || len(list) != 1 || len(ids) != 1 {
		t.Fatalf("ShownAnnouncements = %+v, %v; ShownAnnouncementIDs = %v", list, err, ids)
	}
	list[0].Revision.Body = "changed by a caller"
	ids[0] = "changed by a caller"
	expect("after a caller changed its copy", []string{"first"}, 1)
	if again, err := kept.ShownAnnouncementIDs(ctx); err != nil || !reflect.DeepEqual(again, []string{first.ID}) {
		t.Errorf("ShownAnnouncementIDs after a caller changed its copy = %v, %v; want first", again, err)
	}

	// The windows follow the clock within the interval, without a new read.
	e.clock.Set(base.Add(12 * time.Second))
	expect("in the window", []string{"window", "first"}, 1)
	if ids, err := kept.ShownAnnouncementIDs(ctx); err != nil || len(ids) != 2 {
		t.Errorf("ShownAnnouncementIDs in the window = %v, %v; want two", ids, err)
	}
	e.clock.Set(base.Add(22 * time.Second))
	expect("after the window", []string{"first"}, 1)
	if got := past(); !reflect.DeepEqual(got, []string{"window (ended)", "first"}) || repo.reads != 1 {
		t.Errorf("past after the window = %q after %d reads, want the ended window and first after 1", got, repo.reads)
	}

	// The reads of the reader are not kept.
	if _, err := kept.MarkAnnouncementRead(ctx, announcementReader, first.ID); err != nil {
		t.Fatalf("MarkAnnouncementRead = %v", err)
	}
	expect("after reading first", []string{"*first"}, 1)

	// A change of another process shows once the interval is over; the reads of one
	// announcement read the database every time.
	other := e.createAnnouncement(t, "other", true, time.Time{}, time.Time{})
	expect("another process's change within the interval", []string{"*first"}, 1)
	if _, ok, err := kept.ShownAnnouncement(ctx, announcementReader, other.ID); err != nil || !ok {
		t.Errorf("ShownAnnouncement(other) within the interval = %v, %v; want it shown", ok, err)
	}
	if got, err := kept.Announcement(ctx, other.ID); err != nil || got.ID != other.ID {
		t.Errorf("Announcement(other) within the interval = %+v, %v; want it", got, err)
	}
	e.clock.Set(keptAt.Add(30*time.Second - time.Nanosecond))
	expect("just before the end of the interval", []string{"*first"}, 1)
	e.clock.Set(keptAt.Add(30 * time.Second))
	expect("at the end of the interval", []string{"other", "*first"}, 2)
	expect("within the next interval", []string{"other", "*first"}, 2)

	// A change through the same service shows at the next read.
	reads := repo.reads
	change := func(step string, want []string, do func() error) {
		t.Helper()
		e.clock.Advance(time.Second)
		if err := do(); err != nil {
			t.Fatalf("%s = %v", step, err)
		}
		reads++
		expect(step, want, reads)
		expect(step+", read again", want, reads)
	}
	var created, dropped instance.Announcement
	change("CreateAnnouncement", []string{"created", "other", "*first"}, func() (err error) {
		created, err = kept.CreateAnnouncement(ctx, appinstance.CreateAnnouncementInput{
			AnnouncementInput: appinstance.AnnouncementInput{Title: "created", Body: "created"}, Publish: true,
		})
		return err
	})
	change("UpdateAnnouncement", []string{"updated", "other", "*first"}, func() error {
		_, err := kept.UpdateAnnouncement(ctx, appinstance.UpdateAnnouncementInput{
			AnnouncementID: created.ID, AnnouncementInput: appinstance.AnnouncementInput{Title: "updated", Body: "updated"},
		})
		return err
	})
	change("CreateAnnouncement(draft)", []string{"updated", "other", "*first"}, func() (err error) {
		dropped, err = kept.CreateAnnouncement(ctx, appinstance.CreateAnnouncementInput{
			AnnouncementInput: appinstance.AnnouncementInput{Title: "dropped", Body: "dropped"},
		})
		return err
	})
	change("DeleteAnnouncement", []string{"updated", "other", "*first"}, func() error {
		return kept.DeleteAnnouncement(ctx, dropped.ID, announcementAdmin)
	})
	change("PublishAnnouncement", []string{"draft", "updated", "other", "*first"}, func() error {
		_, err := kept.PublishAnnouncement(ctx, draft.ID, announcementAdmin)
		return err
	})
	change("WithdrawAnnouncement", []string{"draft", "updated", "*first"}, func() error {
		_, err := kept.WithdrawAnnouncement(ctx, other.ID, announcementAdmin)
		return err
	})

	// A failed change keeps what is kept.
	for _, op := range []struct {
		name string
		want error
		do   func() error
	}{
		{"UpdateAnnouncement(blank)", instance.ErrInvalidValue, func() error {
			_, err := kept.UpdateAnnouncement(ctx, appinstance.UpdateAnnouncementInput{
				AnnouncementID: created.ID, AnnouncementInput: appinstance.AnnouncementInput{Title: "t", Body: " "},
			})
			return err
		}},
		{"UpdateAnnouncement(withdrawn)", instance.ErrAnnouncementWithdrawn, func() error {
			_, err := kept.UpdateAnnouncement(ctx, appinstance.UpdateAnnouncementInput{
				AnnouncementID: other.ID, AnnouncementInput: appinstance.AnnouncementInput{Title: "t", Body: "t"},
			})
			return err
		}},
		{"PublishAnnouncement(withdrawn)", instance.ErrAnnouncementWithdrawn, func() error {
			_, err := kept.PublishAnnouncement(ctx, other.ID, announcementAdmin)
			return err
		}},
		{"DeleteAnnouncement(published)", instance.ErrAnnouncementNotDraft, func() error {
			return kept.DeleteAnnouncement(ctx, first.ID, announcementAdmin)
		}},
		{"WithdrawAnnouncement(unknown)", appinstance.ErrNotFound, func() error {
			_, err := kept.WithdrawAnnouncement(ctx, "0199f0e0-0000-7000-8000-0000000000ff", announcementAdmin)
			return err
		}},
	} {
		if err := op.do(); !errors.Is(err, op.want) {
			t.Errorf("%s = %v, want %v", op.name, err, op.want)
		}
		expect("after a failed "+op.name, []string{"draft", "updated", "*first"}, reads)
	}
}
