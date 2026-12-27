// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	appgraph "github.com/mycroblog/my/internal/app/graph"
	"github.com/mycroblog/my/internal/domain/gathering"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/platform"
)

// mute mutes target for user, for d or until unmuted with d 0.
func (e *eventBoardEnv) mute(user, target string, d time.Duration) {
	e.t.Helper()
	if _, err := e.app.Graph.Mute(e.t.Context(), e.ids[user], e.ids[target], appgraph.MuteInput{Duration: d}); err != nil {
		e.t.Fatalf("Mute(%s, %s) = %v", user, target, err)
	}
}

func (e *eventBoardEnv) unmute(user, target string) {
	e.t.Helper()
	if _, err := e.app.Graph.Unmute(e.t.Context(), e.ids[user], e.ids[target]); err != nil {
		e.t.Fatalf("Unmute(%s, %s) = %v", user, target, err)
	}
}

// wantEvents checks the IDs of the events that GET /events with query lists to user.
func (e *eventBoardEnv) wantEvents(what, user, query string, want ...string) {
	e.t.Helper()
	var page clientapi.EventPage
	if got := e.outcome(e.send(user, http.MethodGet, "/events"+query, nil, nil, &page)); got != "200" {
		e.t.Fatalf("%s: GET /events%s as %s = %s", what, query, user, got)
	}
	var ids []string
	for _, ev := range page.Items {
		ids = append(ids, ev.Id)
	}
	if !slices.Equal(ids, want) {
		e.t.Errorf("%s: GET /events%s as %s = %v, want %v", what, query, user, ids, want)
	}
}

// wantBoard checks the posts that the board of eventID lists to user.
func (e *eventBoardEnv) wantBoard(what, user, eventID string, want ...string) {
	e.t.Helper()
	if got := e.boardIDs(user, eventID); !slices.Equal(got, want) {
		e.t.Errorf("%s: the board as %s = %v, want %v", what, user, got, want)
	}
}

// boardPages lists the board of eventID as user in pages of limit, and returns the posts of each.
func (e *eventBoardEnv) boardPages(user, eventID string, limit int) [][]string {
	e.t.Helper()
	var pages [][]string
	query := fmt.Sprintf("?limit=%d", limit)
	for range 100 {
		got, page := e.board(user, eventID, query)
		if got != "200" || len(page.Items) > limit {
			e.t.Fatalf("GET the board%s = %s with %d posts", query, got, len(page.Items))
		}
		pages = append(pages, eventBoardStatusIDs(page.Items))
		if page.NextCursor == nil {
			return pages
		}
		query = fmt.Sprintf("?limit=%d&cursor=%s", limit, *page.NextCursor)
	}
	e.t.Fatalf("the board by %d does not end", limit)
	return nil
}

// TestEventsOfAMutedOrganizerThroughTheAPI checks through the API that GET /events leaves out the
// events of an organizer the user mutes, for that user alone, but one the user answered, while
// organizer_id and the event itself show them, and that they come back when the mute expires or is
// lifted (ADR-0161 §18).
func TestEventsOfAMutedOrganizerThroughTheAPI(t *testing.T) {
	t.Parallel()
	e := newEventBoardEnv(t, platform.AppOptions{}, "alice", "gina", "sam")
	ev := e.createEvent("", nil).Id
	e.answer("gina", ev, gathering.AnswerDeclined)
	ofAlice := "?organizer_id=" + e.ids["alice"]

	e.mute("sam", "alice", time.Hour)
	e.mute("gina", "alice", 0)
	e.wantEvents("muted", "sam", "")
	e.wantEvents("muted", "sam", ofAlice, ev)
	e.wantEvents("muted by who declined", "gina", "", ev)
	e.wantEvents("muted by others", "alice", "", ev)
	e.event("sam", ev)

	e.at(time.Hour - time.Second)
	e.wantEvents("a second before the mute expires", "sam", "")
	e.at(time.Hour)
	e.wantEvents("the mute expired", "sam", "", ev)

	e.mute("sam", "alice", 0)
	e.wantEvents("muted again", "sam", "")
	e.at(eventBoardEndsIn + time.Minute)
	e.wantEvents("ended, muted", "sam", "?ended=true")
	e.wantEvents("ended, muted", "sam", ofAlice+"&ended=true", ev)
	e.wantEvents("ended, muted by who declined", "gina", "?ended=true", ev)
	e.unmute("sam", "alice")
	e.wantEvents("ended, unmuted", "sam", "?ended=true", ev)
}

// TestEventBoardHidesThePostsOfMutedPeople checks that a board leaves out the posts of the people
// the user mutes, the organizer included, for that user alone and until the mute ends, that such a
// post still opens by its ID, and that a block still hides the posts both ways (ADR-0161 §18).
func TestEventBoardHidesThePostsOfMutedPeople(t *testing.T) {
	t.Parallel()
	e := newEventBoardEnv(t, platform.AppOptions{}, "alice", "gina", "mona", "dan")
	ev := e.createEvent("readers", nil).Id
	posts := map[string]string{}
	for _, name := range []string{"gina", "mona", "dan"} {
		e.answer(name, ev, gathering.AnswerGoing)
	}
	for _, name := range []string{"alice", "gina", "mona", "dan"} {
		posts[name] = e.mustPostOnBoard(name, ev, map[string]any{"text": "from " + name}).Id
	}
	all := []string{posts["dan"], posts["mona"], posts["gina"], posts["alice"]}
	for _, name := range []string{"alice", "gina", "mona", "dan"} {
		e.wantBoard("before", name, ev, all...)
	}

	e.mute("mona", "gina", time.Hour)
	e.mute("mona", "alice", 0)
	e.wantBoard("muting an attendee and the organizer", "mona", ev, posts["dan"], posts["mona"])
	for _, name := range []string{"alice", "gina", "dan"} {
		e.wantBoard("muted by mona", name, ev, all...)
	}
	for _, name := range []string{"gina", "alice"} {
		var st clientapi.Status
		if got := e.outcome(e.send("mona", http.MethodGet, "/statuses/"+posts[name], nil, nil, &st)); got != "200" || st.Id != posts[name] {
			t.Errorf("GET the post of the muted %s = %s %q, want it", name, got, st.Id)
		}
	}

	e.at(time.Hour)
	e.wantBoard("one mute expired", "mona", ev, posts["dan"], posts["mona"], posts["gina"])
	e.unmute("mona", "alice")
	e.wantBoard("the other mute lifted", "mona", ev, all...)

	if _, err := e.app.Graph.Block(t.Context(), e.ids["dan"], e.ids["gina"]); err != nil {
		t.Fatal(err)
	}
	e.wantBoard("blocking gina", "dan", ev, posts["dan"], posts["mona"], posts["alice"])
	e.wantBoard("blocked by dan", "gina", ev, posts["mona"], posts["gina"], posts["alice"])
	e.wantBoard("not in the block", "mona", ev, all...)
}

// TestEventBoardPagesAcrossMutedPeople checks that the pages of a board stay full and in order
// across the posts of a muted author and of one across a block, and that the last page has no cursor
// though hidden posts follow it (ADR-0161 §18).
func TestEventBoardPagesAcrossMutedPeople(t *testing.T) {
	t.Parallel()
	e := newEventBoardEnv(t, platform.AppOptions{}, "alice", "gina", "mona", "dan")
	ev := e.createEvent("readers", nil).Id
	for _, name := range []string{"gina", "mona", "dan"} {
		e.answer(name, ev, gathering.AnswerGoing)
	}
	e.mute("mona", "gina", 0)
	if _, err := e.app.Graph.Block(t.Context(), e.ids["dan"], e.ids["mona"]); err != nil {
		t.Fatal(err)
	}
	// Oldest first: hidden posts begin and end the board, one or several in a row between.
	var want []string
	for i, name := range []string{
		"gina", "dan", "gina", "alice", "gina", "alice", "alice", "gina", "dan", "gina", "gina", "gina", "alice", "mona", "gina", "alice", "gina", "dan",
	} {
		id := e.mustPostOnBoard(name, ev, map[string]any{"text": fmt.Sprintf("post %d", i)}).Id
		if name == "alice" || name == "mona" {
			want = append([]string{id}, want...)
		}
	}
	for _, limit := range []int{1, 2, 3, len(want), 40} {
		pages := e.boardPages("mona", ev, limit)
		for i, p := range pages {
			if last := i == len(pages)-1; !last && len(p) != limit || last && len(p) == 0 {
				t.Errorf("by %d: page %d of %d has %d posts, want it full or the last", limit, i+1, len(pages), len(p))
			}
		}
		if got := slices.Concat(pages...); !slices.Equal(got, want) {
			t.Errorf("by %d: the board = %v, want %v", limit, got, want)
		}
	}
}

// TestEventBoardGoesOnAfterALongMutedRun checks that a page that gives up on a long run of hidden
// posts is short but carries a cursor, and that following it reaches the posts after the run
// (ADR-0161 §18).
func TestEventBoardGoesOnAfterALongMutedRun(t *testing.T) {
	t.Parallel()
	e := newEventBoardEnv(t, platform.AppOptions{}, "alice", "gina", "mona")
	ev := e.createEvent("readers", nil).Id
	e.answer("gina", ev, gathering.AnswerGoing)
	e.answer("mona", ev, gathering.AnswerGoing)
	e.mute("mona", "gina", 0)
	oldest := e.mustPostOnBoard("alice", ev, map[string]any{"text": "the oldest"}).Id
	for i := range 60 {
		e.mustPostOnBoard("gina", ev, map[string]any{"text": fmt.Sprintf("hidden %d", i)})
	}
	newest := e.mustPostOnBoard("alice", ev, map[string]any{"text": "the newest"}).Id

	pages := e.boardPages("mona", ev, 1)
	if got, want := slices.Concat(pages...), []string{newest, oldest}; !slices.Equal(got, want) {
		t.Errorf("the board = %v, want %v", got, want)
	}
	if !slices.ContainsFunc(pages[:len(pages)-1], func(p []string) bool { return len(p) == 0 }) {
		t.Errorf("the pages %v have no short one with a cursor, want one within the run", pages)
	}
}
