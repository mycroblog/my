// SPDX-License-Identifier: AGPL-3.0-only

package federation_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"testing"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appfederation "github.com/mycroblog/my/internal/app/federation"
	appgraph "github.com/mycroblog/my/internal/app/graph"
	"github.com/mycroblog/my/internal/domain/federation"
)

// listedAuthor is the local author of the follower list tests.
const (
	listedAuthor    = "0192f3a4-7b1c-7d2e-9f00-1a2b3c4d5e6f"
	listedAuthorURI = "https://social.example/ap/actors/" + listedAuthor
)

// movingClock is a clock that a test moves.
type movingClock struct{ t time.Time }

func (c *movingClock) Now() time.Time { return c.t }

func (c *movingClock) Advance(d time.Duration) { c.t = c.t.Add(d) }

// listedFollowers are the active followers of listedAuthor, newest first, as the graph and account
// modules tell them. reads counts the followers read.
type listedFollowers struct {
	ids     []string
	uris    map[string]string
	inboxes map[string]appaccount.RemoteInbox
	// added numbers the followers, so that no ID comes back after an unfollow.
	added int
	reads int
}

func newListedFollowers() *listedFollowers {
	return &listedFollowers{uris: map[string]string{}, inboxes: map[string]appaccount.RemoteInbox{}}
}

// add makes uri a follower with its inbox on inboxOrigin.
func (f *listedFollowers) add(uri, inboxOrigin string) {
	f.added++
	id := "follower-" + strconv.Itoa(f.added)
	f.ids = append([]string{id}, f.ids...)
	f.uris[id] = uri
	f.inboxes[id] = appaccount.RemoteInbox{InboxURL: inboxOrigin + "/inbox/" + id, SharedInboxURL: inboxOrigin + "/inbox"}
}

func (f *listedFollowers) Counters(context.Context, string) (appgraph.Counters, error) {
	return appgraph.Counters{AccountID: listedAuthor, FollowersCount: int64(len(f.ids))}, nil
}

func (f *listedFollowers) ActiveFollowerIDs(_ context.Context, _, before string, limit int) ([]string, string, error) {
	start := 0
	if before != "" {
		start = slices.Index(f.ids, before) + 1
	}
	end := min(start+limit, len(f.ids))
	ids := slices.Clone(f.ids[start:end])
	f.reads += len(ids)
	next := ""
	if len(ids) > 0 && end < len(f.ids) {
		next = ids[len(ids)-1]
	}
	return ids, next, nil
}

func (f *listedFollowers) AccountURIs(_ context.Context, ids []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		out[id] = f.uris[id]
	}
	return out, nil
}

func (f *listedFollowers) RemoteInboxes(_ context.Context, ids []string) (map[string]appaccount.RemoteInbox, error) {
	out := map[string]appaccount.RemoteInbox{}
	for _, id := range ids {
		if in, ok := f.inboxes[id]; ok {
			out[id] = in
		}
	}
	return out, nil
}

func (f *listedFollowers) lists(clock *movingClock) *appfederation.FollowerLists {
	return appfederation.NewFollowerLists(appfederation.FollowerListsDeps{Graph: f, Accounts: f, Clock: clock})
}

// createFor returns the Create of a post of listedAuthor with the visibility, and its document.
func createFor(t *testing.T, v federation.Visibility) (federation.OutboundActivity, []byte) {
	t.Helper()
	aud := federation.Address(v, federation.FollowersOf(listedAuthorURI), nil)
	doc, err := json.Marshal(map[string]any{
		"@context": "https://www.w3.org/ns/activitystreams", "type": "Create", "actor": listedAuthorURI,
		"id": "https://social.example/ap/objects/1/activity", "to": aud.To, "cc": aud.Cc,
		"object": map[string]any{"type": "Note", "id": "https://social.example/ap/objects/1", "to": aud.To, "cc": aud.Cc},
	})
	if err != nil {
		t.Fatal(err)
	}
	return federation.OutboundActivity{
		ID: "0192f3a4-7b1c-7d2e-9f00-000000000001", ActivityURI: "https://social.example/ap/objects/1/activity", Type: federation.ActivityCreate,
		ActorAccountID: listedAuthor, ObjectKind: federation.OutboundStatus, ObjectID: "0192f3a4-7b1c-7d2e-9f00-000000000002",
	}, doc
}

// headerFor returns the header of a private post to inbox.
func headerFor(t *testing.T, l *appfederation.FollowerLists, inbox string) string {
	t.Helper()
	act, doc := createFor(t, federation.VisibilityPrivate)
	v, err := l.Synchronization(t.Context(), act, doc, federation.IRI(inbox))
	if err != nil {
		t.Fatalf("Synchronization(%s): %v", inbox, err)
	}
	return v
}

func digestOf(members ...string) federation.SetDigest {
	var d federation.SetDigest
	for _, m := range members {
		d.Add(m)
	}
	return d
}

// TestFollowerListsHeader checks the header that each server gets: the digest of its own followers,
// told apart by scheme, host, and port, and none for a server without a follower and for a post that
// is not for the followers alone.
func TestFollowerListsHeader(t *testing.T) {
	f := newListedFollowers()
	f.add("https://a.example/users/1", "https://a.example")
	f.add("https://a.example/users/2", "https://a.example")
	f.add("https://a.example:8443/users/3", "https://a.example:8443")
	f.add("https://b.example/users/4", "https://b.example")
	l := f.lists(&movingClock{t: time.Unix(1_800_000_000, 0)})
	for inbox, want := range map[string]federation.SetDigest{
		"https://a.example/inbox":      digestOf("https://a.example/users/1", "https://a.example/users/2"),
		"https://a.example:8443/inbox": digestOf("https://a.example:8443/users/3"),
		"https://b.example/inbox":      digestOf("https://b.example/users/4"),
	} {
		got, err := federation.ParseCollectionSynchronization(headerFor(t, l, inbox), appfederation.CanonicalHost)
		if err != nil || got.Digest != want || got.CollectionID != listedAuthorURI+"/followers" || got.URL != listedAuthorURI+"/followers_synchronization" {
			t.Errorf("header for %s = %+v, %v; want the digest %s", inbox, got, err, want)
		}
	}
	if got := headerFor(t, l, "https://c.example/inbox"); got != "" {
		t.Errorf("header for a server without a follower = %q, want none", got)
	}
	for v, want := range map[federation.Visibility]bool{
		federation.VisibilityPublic: false, federation.VisibilityUnlisted: false, federation.VisibilityDirect: false,
		federation.VisibilityPrivate: true, federation.VisibilityLocal: true,
	} {
		act, doc := createFor(t, v)
		got, err := l.Synchronization(t.Context(), act, doc, "https://a.example/inbox")
		if err != nil || (got != "") != want {
			t.Errorf("header of a %s post = %q, %v; want one: %v", v, got, err, want)
		}
	}
}

// TestFollowerListsListOfOneServer checks that List gives a server its own followers, whose digest
// is the header's, and none of another server's.
func TestFollowerListsListOfOneServer(t *testing.T) {
	f := newListedFollowers()
	f.add("https://a.example/users/1", "https://a.example")
	f.add("https://b.example/users/2", "https://b.example")
	f.add("https://a.example/users/3", "https://a.example")
	f.add("https://a.example.b.example/users/4", "https://a.example.b.example")
	l := f.lists(&movingClock{t: time.Unix(1_800_000_000, 0)})
	for origin, want := range map[string][]string{
		"https://a.example":      {"https://a.example/users/3", "https://a.example/users/1"},
		"https://b.example":      {"https://b.example/users/2"},
		"http://a.example":       {},
		"https://a.example:8443": {},
		"https://c.example":      {},
	} {
		got, err := l.List(t.Context(), listedAuthor, origin)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("List(%s) = %v, %v; want %v", origin, got, err, want)
		}
	}
}

// TestFollowerListsFollowsTheGraph checks that the header is of the followers as they are when the
// request is sent, so that a retry after a follow or an unfollow carries another digest.
func TestFollowerListsFollowsTheGraph(t *testing.T) {
	f := newListedFollowers()
	f.add("https://a.example/users/1", "https://a.example")
	clock := &movingClock{t: time.Unix(1_800_000_000, 0)}
	l := f.lists(clock)
	check := func(when string, members ...string) {
		t.Helper()
		got, err := federation.ParseCollectionSynchronization(headerFor(t, l, "https://a.example/inbox"), appfederation.CanonicalHost)
		if err != nil || got.Digest != digestOf(members...) {
			t.Errorf("%s: digest = %s, %v; want that of %v", when, got.Digest, err, members)
		}
	}
	check("first", "https://a.example/users/1")
	f.add("https://a.example/users/2", "https://a.example")
	check("after a follow", "https://a.example/users/1", "https://a.example/users/2")
	f.ids = f.ids[:1]
	check("after an unfollow", "https://a.example/users/2")
	// One follow ended and another began, so the number of followers is the same, and the delivery is
	// made again as early as its retry policy allows.
	clock.Advance(min(
		appfederation.DeliveryRetryPolicy.Backoff(1, func() float64 { return 0 }),
		appfederation.DeliveryRetryPolicy.Backoff(1, func() float64 { return 0.999 }),
	))
	f.ids = nil
	f.add("https://a.example/users/3", "https://a.example")
	check("after a follow in place of another", "https://a.example/users/3")
}

// TestFollowerListsLeavesTheHeaderOut checks the followers that cannot be synchronized.
func TestFollowerListsLeavesTheHeaderOut(t *testing.T) {
	const inbox = "https://a.example/inbox"
	header := func(t *testing.T, f *listedFollowers) string {
		t.Helper()
		return headerFor(t, f.lists(&movingClock{t: time.Unix(1_800_000_000, 0)}), inbox)
	}
	fill := func(onServer, elsewhere int) *listedFollowers {
		f := newListedFollowers()
		for i := range onServer {
			f.add("https://a.example/users/"+strconv.Itoa(i), "https://a.example")
		}
		for i := range elsewhere {
			f.add("https://b.example/users/"+strconv.Itoa(i), "https://b.example")
		}
		return f
	}

	t.Run("a follower whose inbox is elsewhere", func(t *testing.T) {
		f := fill(2, 0)
		f.add("https://a.example/users/moved", "https://inboxes.example")
		if got := header(t, f); got != "" {
			t.Errorf("header = %q, want none", got)
		}
		l := f.lists(&movingClock{t: time.Unix(1_800_000_000, 0)})
		if got := headerFor(t, l, "https://inboxes.example/inbox"); got != "" {
			t.Errorf("header for the server of the inbox = %q, want none", got)
		}
	})
	t.Run("the limit on one server", func(t *testing.T) {
		if got := header(t, fill(federation.FollowerSyncMaxOnServer, 0)); got == "" {
			t.Errorf("no header for %d followers on the server", federation.FollowerSyncMaxOnServer)
		}
		if got := header(t, fill(federation.FollowerSyncMaxOnServer+1, 0)); got != "" {
			t.Errorf("header = %q for %d followers on the server, want none", got, federation.FollowerSyncMaxOnServer+1)
		}
	})
	t.Run("the limit of the author", func(t *testing.T) {
		if got := header(t, fill(1, federation.FollowerSyncMaxFollowers-2)); got == "" {
			t.Errorf("no header for %d followers", federation.FollowerSyncMaxFollowers-1)
		}
		f := fill(1, federation.FollowerSyncMaxFollowers-1)
		if got := header(t, f); got != "" {
			t.Errorf("header = %q for %d followers, want none", got, federation.FollowerSyncMaxFollowers)
		}
		if f.reads >= federation.FollowerSyncMaxFollowers {
			t.Errorf("%d followers read to find that there are too many", f.reads)
		}
		l := f.lists(&movingClock{t: time.Unix(1_800_000_000, 0)})
		if got, err := l.List(t.Context(), listedAuthor, "https://a.example"); !errors.Is(err, appfederation.ErrNotFound) {
			t.Errorf("List of %d followers = %v, %v; want ErrNotFound", federation.FollowerSyncMaxFollowers, got, err)
		}
	})
}

// TestFollowerListsReadsTheFollowersOncePerPost checks that the deliveries of a post to many servers
// do not each read every follower of the author.
func TestFollowerListsReadsTheFollowersOncePerPost(t *testing.T) {
	const servers, each = 100, 10
	f := newListedFollowers()
	for i := range servers * each {
		origin := fmt.Sprintf("https://s%d.example", i%servers)
		f.add(origin+"/users/"+strconv.Itoa(i), origin)
	}
	l := f.lists(&movingClock{t: time.Unix(1_800_000_000, 0)})
	for i := range servers {
		if headerFor(t, l, fmt.Sprintf("https://s%d.example/inbox", i)) == "" {
			t.Fatalf("no header for server %d", i)
		}
	}
	// One read of every follower, and at most a page more for each delivery that checks for news.
	if f.reads > 2*servers*each {
		t.Errorf("%d deliveries read %d followers of an author who has %d", servers, f.reads, servers*each)
	}
}
