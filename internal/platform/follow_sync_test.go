// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/adapter/httpsig"
	appfederation "github.com/mycroblog/my/internal/app/federation"
	appgraph "github.com/mycroblog/my/internal/app/graph"
	"github.com/mycroblog/my/internal/app/kernel"
	appmoderation "github.com/mycroblog/my/internal/app/moderation"
	appnotification "github.com/mycroblog/my/internal/app/notification"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/domain/federation"
	"github.com/mycroblog/my/internal/domain/graph"
	"github.com/mycroblog/my/internal/domain/moderation"
	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit"
)

const (
	syncHost       = "example.test"
	syncHeaderName = "Collection-Synchronization"
)

// syncNet is a relayNet that also keeps the GETs, answers the POSTs to a URL of refuse with 503, and
// says that the documents of moved came from another URL, as after a redirect.
type syncNet struct {
	*relayNet
	mu     sync.Mutex
	gets   []recordedPost
	refuse map[string]bool
	moved  map[string]string
}

func (n *syncNet) Do(ctx context.Context, req *kernel.HTTPRequest) (*kernel.HTTPResponse, error) {
	resp, err := n.relayNet.Do(ctx, req)
	n.mu.Lock()
	defer n.mu.Unlock()
	if req.Method != http.MethodPost {
		n.gets = append(n.gets, recordedPost{url: req.URL, header: req.Header.Clone()})
	}
	if err == nil && req.Method == http.MethodPost && n.refuse[req.URL] {
		resp.StatusCode = http.StatusServiceUnavailable
	}
	if to := n.moved[req.URL]; err == nil && to != "" {
		resp.URL = to
	}
	return resp, err
}

// got returns the GETs of the URL.
func (n *syncNet) got(u string) []recordedPost {
	n.mu.Lock()
	defer n.mu.Unlock()
	var out []recordedPost
	for _, g := range n.gets {
		if g.url == u {
			out = append(out, g)
		}
	}
	return out
}

// sentTo takes the POSTs to the inbox since the last call, and drops the others.
func (n *syncNet) sentTo(inbox string) []recordedPost {
	n.relayNet.mu.Lock()
	defer n.relayNet.mu.Unlock()
	var out []recordedPost
	for _, p := range n.posts {
		if p.url == inbox {
			out = append(out, p)
		}
	}
	n.posts = nil
	return out
}

// syncEnv is an App with the local users alice, bob, and carol, and the network of the test.
type syncEnv struct {
	*statusesClient
	net   *syncNet
	clock *testkit.Clock
	meter *testkit.Meter
	posts int
}

func newSyncEnv(t *testing.T, env map[string]string) *syncEnv {
	t.Helper()
	e := &syncEnv{
		net:   &syncNet{relayNet: &relayNet{docs: map[string][]byte{}}, refuse: map[string]bool{}, moved: map[string]string{}},
		clock: testkit.NewClock(time.Now().UTC().Truncate(time.Millisecond)), meter: testkit.NewMeter(),
	}
	e.statusesClient = newStatusesClientWith(t, env, platform.AppOptions{HTTPClient: e.net, Clock: e.clock, Meter: e.meter}, "alice", "bob", "carol")
	return e
}

// syncOnBothDialects runs a test on SQLite and on PostgreSQL, with the configuration env.
func syncOnBothDialects(t *testing.T, env map[string]string, run func(t *testing.T, e *syncEnv)) {
	t.Helper()
	for name, database := range map[string]func(*testing.T) string{
		"sqlite":   func(t *testing.T) string { return newDatabase(t, true) },
		"postgres": newPostgresDatabase,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			full := map[string]string{"MY_DATABASE": name, "MY_DATABASE_URL": database(t)}
			for k, v := range env {
				full[k] = v
			}
			run(t, newSyncEnv(t, full))
		})
	}
}

func (e *syncEnv) uri(user string) string {
	return "https://" + syncHost + "/ap/actors/" + e.ids[user]
}

// remote serves a remote actor and makes this server fetch it.
func (e *syncEnv) remote(t *testing.T, id string) remoteActor {
	t.Helper()
	r := newRemoteActor(t, e.net.relayNet, id, "Person", id+"/inbox")
	if _, err := e.app.RemoteActors.Resolve(t.Context(), id); err != nil {
		t.Fatalf("Resolve(%s): %v", id, err)
	}
	return r
}

func (e *syncEnv) accountID(t *testing.T, r remoteActor) string {
	t.Helper()
	a, err := e.app.Accounts.FindByURI(t.Context(), r.id)
	if err != nil {
		t.Fatalf("FindByURI(%s): %v", r.id, err)
	}
	return a.Account.ID
}

// follow makes the local users request to follow r; with accepted, r accepts them.
func (e *syncEnv) follow(t *testing.T, r remoteActor, accepted bool, users ...string) {
	t.Helper()
	for _, u := range users {
		e.net.sentTo(r.id + "/inbox")
		if _, err := e.app.Graph.Follow(t.Context(), e.ids[u], e.accountID(t, r)); err != nil {
			t.Fatalf("%s follows %s: %v", u, r.id, err)
		}
		sent := documents(t, e.net.sentTo(r.id+"/inbox"))
		if len(sent) != 1 || sent[0]["type"] != "Follow" {
			t.Fatalf("sent to %s = %v, want a Follow", r.id, sent)
		}
		if !accepted {
			continue
		}
		code := e.receive(t, r, map[string]any{"id": r.id + "/accepts/" + e.ids[u], "type": "Accept", "actor": r.id, "object": sent[0]["id"]}, syncSignature{})
		if code != http.StatusAccepted || e.following(t, u, r) != graph.StateActive {
			t.Fatalf("Accept of %s = %d, the follow is %s", u, code, e.following(t, u, r))
		}
	}
}

func (e *syncEnv) following(t *testing.T, user string, r remoteActor) graph.State {
	t.Helper()
	rel, err := e.app.Graph.Relationship(t.Context(), e.ids[user], e.accountID(t, r))
	if err != nil {
		t.Fatal(err)
	}
	return rel.Following
}

func documents(t *testing.T, posts []recordedPost) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, p := range posts {
		var doc map[string]any
		if err := json.Unmarshal(p.body, &doc); err != nil {
			t.Fatal(err)
		}
		out = append(out, doc)
	}
	return out
}

// syncSignature is how a request is signed: its Collection-Synchronization ("" for none), whether
// the signature leaves it out, and whether it is of RFC 9421 instead of draft-cavage.
type syncSignature struct {
	header             string
	uncovered, rfc9421 bool
}

// receive POSTs activity to the shared inbox signed by signer and returns the status.
func (e *syncEnv) receive(t *testing.T, signer remoteActor, activity map[string]any, s syncSignature) int {
	t.Helper()
	activity["@context"] = "https://www.w3.org/ns/activitystreams"
	body, err := json.Marshal(activity)
	if err != nil {
		t.Fatal(err)
	}
	opts := appfederation.SignOptions{
		Scheme: appfederation.SchemeCavage, Algorithm: appfederation.AlgRSAPKCS1SHA256,
		Components: []string{"(request-target)", "host", "date", "digest"},
	}
	if s.rfc9421 {
		opts.Scheme, opts.Components, opts.TTL = appfederation.SchemeRFC9421, []string{"@method", "@target-uri", "content-digest"}, 5*time.Minute
	}
	header := http.Header{"Content-Type": {"application/activity+json"}}
	if s.header != "" {
		header.Set(syncHeaderName, s.header)
		if !s.uncovered {
			opts.Components = append(opts.Components, strings.ToLower(syncHeaderName))
		}
	}
	return e.serve(t, signer, http.MethodPost, "/ap/inbox", header, body, opts).Code
}

// serve sends a request signed by signer to this server.
func (e *syncEnv) serve(t *testing.T, signer remoteActor, method, path string, header http.Header, body []byte, opts appfederation.SignOptions) *httptest.ResponseRecorder {
	t.Helper()
	req := &kernel.HTTPRequest{Method: method, URL: "https://" + syncHost + path, Body: body, Header: header}
	req.Header.Set("Date", e.clock.Now().UTC().Format(http.TimeFormat))
	req.Header.Set("Host", syncHost)
	if err := httpsig.New().Sign(req, appfederation.SigningKey{KeyID: signer.id + "#main-key", PrivateKey: signer.key}, opts); err != nil {
		t.Fatalf("Sign: %v", err)
	}
	hr := httptest.NewRequestWithContext(t.Context(), method, req.URL, bytes.NewReader(body))
	for k, v := range req.Header {
		if k != "Host" {
			hr.Header[k] = v
		}
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, hr)
	return rec
}

// setMode sets the federation mode through the admin API.
func (e *syncEnv) setMode(t *testing.T, mode federation.Mode) {
	t.Helper()
	body := map[string]any{"values": map[string]any{"federation_mode": string(mode)}}
	if res := e.do("alice", http.MethodPatch, "/admin/settings", body, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("PATCH federation_mode = %d", res.StatusCode)
	}
}

// syncDigest is the digest of FEP-8fcf: the XOR of the SHA-256 of the ids, computed without the code under test.
func syncDigest(ids ...string) string {
	var d [sha256.Size]byte
	for _, id := range ids {
		for i, b := range sha256.Sum256([]byte(id)) {
			d[i] ^= b
		}
	}
	return hex.EncodeToString(d[:])
}

func (e *syncEnv) repairs(outcome string) float64 {
	return e.meter.Sum(appfederation.FollowSyncRepairs.Name, map[string]string{appfederation.LabelOutcome: outcome})
}

// syncOffer is a followers-only post of a remote actor with its Collection-Synchronization.
type syncOffer struct {
	syncSignature
	signer, actor            remoteActor
	collection, list, digest string
}

// offer returns the well-formed post of r whose list, which r serves, has users.
func (e *syncEnv) offer(t *testing.T, r remoteActor, users ...string) *syncOffer {
	t.Helper()
	var uris []string
	for _, u := range users {
		uris = append(uris, e.uri(u))
	}
	o := &syncOffer{signer: r, actor: r, collection: r.id + "/followers", list: r.id + "/followers_synchronization", digest: syncDigest(uris...)}
	e.serveList(t, o.list, uris, "")
	return o
}

// serveList serves a list of followers at id, with the next page when it is not "".
func (e *syncEnv) serveList(t *testing.T, id string, items []string, next string) {
	t.Helper()
	doc := map[string]any{"@context": "https://www.w3.org/ns/activitystreams", "id": id, "type": "OrderedCollection", "orderedItems": items}
	if items == nil {
		doc["orderedItems"] = []string{}
	}
	if next != "" {
		doc["type"], doc["next"] = "OrderedCollectionPage", next
	}
	e.net.serve(t, id, doc)
}

// send delivers o, which this server answers with 202, and returns the id of the post.
func (e *syncEnv) send(t *testing.T, o *syncOffer) string {
	t.Helper()
	e.posts++
	id := o.actor.id + "/statuses/" + strconv.Itoa(e.posts)
	to := []string{o.actor.id + "/followers"}
	s := o.syncSignature
	s.header = fmt.Sprintf(`collectionId="%s", url="%s", digest="%s"`, o.collection, o.list, o.digest)
	code := e.receive(t, o.signer, map[string]any{
		"id": id + "/activity", "type": "Create", "actor": o.actor.id, "to": to,
		"object": map[string]any{
			"id": id, "type": "Note", "attributedTo": o.actor.id, "to": to, "content": "<p>for followers</p>",
			"published": e.clock.Now().UTC().Format(time.RFC3339),
		},
	}, s)
	if code != http.StatusAccepted {
		t.Fatalf("POST the Create of %s = %d, want 202", id, code)
	}
	return id
}

// run runs the job of o itself, as one that waited in the queue while something changed.
func (e *syncEnv) run(t *testing.T, o *syncOffer) queue.Result {
	t.Helper()
	h, _, ok := e.app.Handlers.Lookup(appfederation.JobSyncFollows)
	if !ok {
		t.Fatal("no handler for " + appfederation.JobSyncFollows)
	}
	payload, err := json.Marshal(map[string]string{"actor_uri": o.actor.id, "collection_id": o.collection, "url": o.list, "digest": o.digest})
	if err != nil {
		t.Fatal(err)
	}
	return h(t.Context(), queue.Job{ID: e.app.IDs.NewID(), Type: appfederation.JobSyncFollows, Payload: payload})
}

// syncEnds are the offers of a list without alice: what each needs to end her follow, or what keeps
// it. Every list that is served has the digest of the header, unless the case says otherwise, so
// that only the condition of the case keeps the follow.
var syncEnds = []struct {
	name string
	edit func(t *testing.T, e *syncEnv, o *syncOffer)
	// ended says that the follow ends; fetched that the list is fetched.
	ended, fetched bool
}{
	{"draft-cavage", func(*testing.T, *syncEnv, *syncOffer) {}, true, true},
	{"rfc9421", func(_ *testing.T, _ *syncEnv, o *syncOffer) { o.rfc9421 = true }, true, true},
	{"paged", func(t *testing.T, e *syncEnv, o *syncOffer) {
		e.serveList(t, o.list, nil, o.list+"?page=2")
		e.serveList(t, o.list+"?page=2", []string{e.uri("bob")}, "")
	}, true, true},
	{"ten-pages", func(t *testing.T, e *syncEnv, o *syncOffer) { e.servePages(t, o, federation.FollowerSyncMaxPages) }, true, true},

	// The header is not the actor's.
	{"uncovered-cavage", func(_ *testing.T, _ *syncEnv, o *syncOffer) { o.uncovered = true }, false, false},
	{"uncovered-rfc9421", func(_ *testing.T, _ *syncEnv, o *syncOffer) { o.uncovered, o.rfc9421 = true, true }, false, false},
	{"signed-by-another", func(t *testing.T, e *syncEnv, o *syncOffer) { o.signer = e.remote(t, o.actor.id+"-neighbour") }, false, false},
	{"of-another-actor", func(t *testing.T, e *syncEnv, o *syncOffer) {
		o.signer = e.remote(t, o.actor.id+"-neighbour")
		o.actor = o.signer
	}, false, false},
	{"another-collection", func(_ *testing.T, _ *syncEnv, o *syncOffer) { o.collection = o.actor.id + "/following" }, false, false},
	{"list-on-another-host", func(t *testing.T, e *syncEnv, o *syncOffer) {
		o.list = "https://elsewhere.example/list"
		e.serveList(t, o.list, []string{e.uri("bob")}, "")
	}, false, false},
	{"list-on-another-port", func(t *testing.T, e *syncEnv, o *syncOffer) {
		o.list = strings.Replace(o.list, ".example/", ".example:8443/", 1)
		e.serveList(t, o.list, []string{e.uri("bob")}, "")
	}, false, false},
	{"digest-agrees", func(_ *testing.T, e *syncEnv, o *syncOffer) { o.digest = syncDigest(e.uri("alice"), e.uri("bob")) }, false, false},

	// The list cannot be read whole.
	{"list-missing", func(_ *testing.T, e *syncEnv, o *syncOffer) {
		e.net.relayNet.mu.Lock()
		defer e.net.relayNet.mu.Unlock()
		delete(e.net.docs, o.list)
	}, false, true},
	{"list-malformed", func(t *testing.T, e *syncEnv, o *syncOffer) {
		e.net.serve(t, o.list, map[string]any{"id": o.list, "type": "Person"})
	}, false, true},
	{"digest-of-another-list", func(_ *testing.T, e *syncEnv, o *syncOffer) { o.digest = syncDigest(e.uri("bob"), e.uri("carol")) }, false, true},
	{"redirected-to-another-host", func(_ *testing.T, e *syncEnv, o *syncOffer) {
		e.net.mu.Lock()
		defer e.net.mu.Unlock()
		e.net.moved[o.list] = "https://elsewhere.example/list"
	}, false, true},
	{"page-missing", func(t *testing.T, e *syncEnv, o *syncOffer) {
		e.serveList(t, o.list, []string{e.uri("bob")}, o.list+"?page=2")
	}, false, true},
	{"page-on-another-host", func(t *testing.T, e *syncEnv, o *syncOffer) {
		e.serveList(t, o.list, []string{e.uri("bob")}, "https://elsewhere.example/page-2")
		e.serveList(t, "https://elsewhere.example/page-2", nil, "")
	}, false, true},
	{"too-many-pages", func(t *testing.T, e *syncEnv, o *syncOffer) { e.servePages(t, o, federation.FollowerSyncMaxPages+1) }, false, true},
	{"too-many-items", func(t *testing.T, e *syncEnv, o *syncOffer) { e.serveItems(t, o, federation.FollowerSyncMaxItems+1) }, false, true},
	{"as-many-items-as-read", func(t *testing.T, e *syncEnv, o *syncOffer) { e.serveItems(t, o, federation.FollowerSyncMaxItems) }, true, true},
}

// serveItems serves a list of n items for o over five pages: bob, and actors that do not exist.
func (e *syncEnv) serveItems(t *testing.T, o *syncOffer, n int) {
	t.Helper()
	items := []string{e.uri("bob")}
	for i := 1; i < n; i++ {
		items = append(items, fmt.Sprintf("https://%s/ap/actors/none-%d", syncHost, i))
	}
	pages := slices.Collect(slices.Chunk(items, (n+4)/5))
	for p, page := range pages {
		next := ""
		if p < len(pages)-1 {
			next = pageURL(o.list, p+1)
		}
		e.serveList(t, pageURL(o.list, p), page, next)
	}
	o.digest = syncDigest(items...)
}

func pageURL(list string, n int) string {
	if n == 0 {
		return list
	}
	return list + "?page=" + strconv.Itoa(n)
}

// servePages serves the list of o, bob alone, over n pages.
func (e *syncEnv) servePages(t *testing.T, o *syncOffer, n int) {
	t.Helper()
	for p := range n {
		items, next := []string(nil), pageURL(o.list, p+1)
		if p == n-1 {
			items, next = []string{e.uri("bob")}, ""
		}
		e.serveList(t, pageURL(o.list, p), items, next)
	}
}

// TestFollowSyncEnds checks when a local follow that the followee's server does not list ends
// (FEP-8fcf, ADR-0006 §33): as by a Reject, telling no one, and only for a header that the actor's
// signature covers and a list that was read whole. Each case has a server of its own, which alice
// and bob have followed for longer than the grace period, and carol has asked to follow.
func TestFollowSyncEnds(t *testing.T) {
	t.Parallel()
	syncOnBothDialects(t, map[string]string{"MY_QUEUE": "inline"}, func(t *testing.T, e *syncEnv) {
		instance, err := e.app.Accounts.EnsureInstanceActor(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		remotes := map[string]remoteActor{}
		for _, tc := range syncEnds {
			r := e.remote(t, "https://"+tc.name+".example/users/dan")
			e.follow(t, r, true, "alice", "bob")
			e.follow(t, r, false, "carol")
			remotes[tc.name] = r
		}
		e.clock.Advance(federation.FollowerSyncGrace + time.Minute)
		notified := e.notifications(t, "alice")
		for _, tc := range syncEnds {
			t.Run(tc.name, func(t *testing.T) {
				r := remotes[tc.name]
				o := e.offer(t, r, "bob")
				tc.edit(t, e, o)
				before := e.repairs(appfederation.FollowSyncEnded)
				e.net.sentTo("")
				post := e.send(t, o)

				want, repaired := graph.StateActive, 0.0
				if tc.ended {
					want, repaired = graph.StateNone, 1
				}
				if got := e.following(t, "alice", r); got != want {
					t.Errorf("alice's follow = %s, want %s", got, want)
				}
				if got := e.following(t, "bob", r); got != graph.StateActive {
					t.Errorf("bob's follow, which is listed or must not change = %s, want active", got)
				}
				if got := e.following(t, "carol", r); got != graph.StatePending {
					t.Errorf("carol's request, which is not listed = %s, want pending", got)
				}
				if got := e.repairs(appfederation.FollowSyncEnded) - before; got != repaired {
					t.Errorf("%v follows counted as ended, want %v", got, repaired)
				}
				gets := e.net.got(o.list)
				if (len(gets) > 0) != tc.fetched || len(gets) > 1 {
					t.Errorf("the list was fetched %d times, want fetched: %v", len(gets), tc.fetched)
				}
				for _, g := range gets {
					if !strings.Contains(g.header.Get("Signature"), instance.ID) {
						t.Errorf("the fetch is signed %q, want by the instance actor", g.header.Get("Signature"))
					}
				}
				if sent := documents(t, e.net.sentTo(r.id+"/inbox")); len(sent) != 0 {
					t.Errorf("sent to %s: %v, want nothing", r.id, sent)
				}
				// The post is taken in whatever becomes of the header.
				if o.signer.id == r.id {
					if _, err := e.app.Content.FindStatusByURI(t.Context(), post); err != nil {
						t.Errorf("the post was not taken in: %v", err)
					}
				}
			})
		}
		if got := e.notifications(t, "alice"); got != notified {
			t.Errorf("alice has %d notifications, want the %d from before", got, notified)
		}
		if err := e.meter.Err(); err != nil {
			t.Error(err)
		}
	})
}

func (e *syncEnv) notifications(t *testing.T, user string) int {
	t.Helper()
	ns, err := e.app.Notifications.List(t.Context(), e.ids[user], appnotification.Query{})
	if err != nil {
		t.Fatal(err)
	}
	return len(ns)
}

// TestFollowSyncAcceptsAndUndoes checks the repairs of what the list has and this server does not:
// a pending follow becomes active, and an Undo of a Follow takes back one that no local account has.
func TestFollowSyncAcceptsAndUndoes(t *testing.T) {
	t.Parallel()
	syncOnBothDialects(t, map[string]string{"MY_QUEUE": "inline"}, func(t *testing.T, e *syncEnv) {
		r := e.remote(t, "https://remote.example/users/dan")
		e.follow(t, r, true, "alice")
		e.follow(t, r, false, "bob")

		o := e.offer(t, r, "alice", "bob")
		e.send(t, o)
		if got := e.following(t, "bob", r); got != graph.StateActive {
			t.Errorf("bob's pending follow, which is listed = %s, want active", got)
		}
		if sent := documents(t, e.net.sentTo(r.id+"/inbox")); len(sent) != 0 {
			t.Errorf("sent %v after the pending follow became active, want nothing", sent)
		}

		// carol follows no one, and the other account does not exist here.
		e.clock.Advance(appfederation.FollowSyncFetchEvery)
		missing := "https://" + syncHost + "/ap/actors/" + testkit.NamedID("missing")
		items := []string{e.uri("alice"), e.uri("bob"), e.uri("carol"), missing}
		o.digest = syncDigest(items...)
		e.serveList(t, o.list, items, "")
		e.send(t, o)
		sent := documents(t, e.net.sentTo(r.id+"/inbox"))
		if len(sent) != 1 || sent[0]["type"] != "Undo" || sent[0]["actor"] != e.uri("carol") {
			t.Fatalf("sent %v, want carol's Undo alone", sent)
		}
		inner, _ := sent[0]["object"].(map[string]any)
		if inner["type"] != "Follow" || inner["actor"] != e.uri("carol") || inner["object"] != r.id {
			t.Errorf("the Undo is of %v, want the Follow of %s by carol", inner, r.id)
		}
		for user, want := range map[string]graph.State{"alice": graph.StateActive, "bob": graph.StateActive, "carol": graph.StateNone} {
			if got := e.following(t, user, r); got != want {
				t.Errorf("%s's follow = %s, want %s", user, got, want)
			}
		}
		for outcome, want := range map[string]float64{
			appfederation.FollowSyncEnded: 0, appfederation.FollowSyncAccepted: 1, appfederation.FollowSyncUndone: 1,
		} {
			if got := e.repairs(outcome); got != want {
				t.Errorf("repairs counted %s = %v, want %v", outcome, got, want)
			}
		}
	})
}

// TestFollowSyncWaits checks the two waits: a follow younger than the grace period does not end, and
// the list of an actor is fetched at most once per FollowSyncFetchEvery, whatever the first fetch gave.
func TestFollowSyncWaits(t *testing.T) {
	t.Parallel()
	syncOnBothDialects(t, map[string]string{"MY_QUEUE": "inline"}, func(t *testing.T, e *syncEnv) {
		r := e.remote(t, "https://remote.example/users/dan")
		e.follow(t, r, true, "alice", "bob")
		o := e.offer(t, r, "bob")
		fetches := func(when string, want int) {
			t.Helper()
			if got := len(e.net.got(o.list)); got != want {
				t.Errorf("%s: the list was fetched %d times, want %d", when, got, want)
			}
		}

		e.clock.Advance(federation.FollowerSyncGrace - time.Minute)
		e.send(t, o)
		fetches("in the grace period", 1)
		if got := e.following(t, "alice", r); got != graph.StateActive {
			t.Fatalf("alice's follow of 9 minutes = %s, want active", got)
		}

		// After the grace period, within the interval of the fetch.
		e.clock.Advance(appfederation.FollowSyncFetchEvery - time.Minute)
		e.send(t, o)
		fetches("within the interval", 1)
		if got := e.following(t, "alice", r); got != graph.StateActive {
			t.Errorf("alice's follow without a fetch = %s, want active", got)
		}

		// Another actor of the same server has an interval of its own.
		other := e.remote(t, "https://remote.example/users/erin")
		e.follow(t, other, false, "alice")
		e.send(t, e.offer(t, other, "alice"))
		if got := e.following(t, "alice", other); got != graph.StateActive {
			t.Errorf("alice's follow of another actor = %s, want active", got)
		}

		e.clock.Advance(time.Minute)
		e.send(t, o)
		fetches("after the interval", 2)
		if got := e.following(t, "alice", r); got != graph.StateNone {
			t.Errorf("alice's follow after both waits = %s, want none", got)
		}
	})
}

// TestFollowSyncRestrictions checks that the repair runs only in the federation modes that let
// follows go out, and never for a suspended server or account, also when the job was already queued.
func TestFollowSyncRestrictions(t *testing.T) {
	t.Parallel()
	syncOnBothDialects(t, map[string]string{"MY_QUEUE": "inline"}, func(t *testing.T, e *syncEnv) {
		remotes := map[string]remoteActor{}
		for _, name := range []string{"off", "outbound", "inbound", "both", "domain", "account"} {
			remotes[name] = e.remote(t, "https://"+name+".example/users/dan")
			e.follow(t, remotes[name], true, "alice", "bob")
		}
		e.clock.Advance(federation.FollowerSyncGrace + time.Minute)

		// The list would end alice's follow and take carol's back.
		job := func(name string, repaired bool) {
			t.Helper()
			r := remotes[name]
			o := e.offer(t, r, "bob", "carol")
			e.net.sentTo("")
			res := e.run(t, o)
			if len(e.net.got(o.list)) > 0 != repaired {
				t.Errorf("%s: the list was fetched %d times, want fetched: %v (%v)", name, len(e.net.got(o.list)), repaired, res.Err())
			}
			if sent := documents(t, e.net.sentTo(r.id+"/inbox")); len(sent) > 0 != repaired {
				t.Errorf("%s: sent %v, want carol's Undo: %v", name, sent, repaired)
			}
		}
		for _, tc := range []struct {
			mode     federation.Mode
			repaired bool
		}{{federation.ModeOff, false}, {federation.ModeOutbound, false}, {federation.ModeInbound, true}, {federation.ModeBoth, true}} {
			e.setMode(t, tc.mode)
			job(string(tc.mode), tc.repaired)
			want := graph.StateActive
			if tc.repaired {
				want = graph.StateNone
			}
			if got := e.following(t, "alice", remotes[string(tc.mode)]); got != want {
				t.Errorf("mode %s: alice's follow = %s, want %s", tc.mode, got, want)
			}
		}

		if _, err := e.app.Moderation.IssueDomainAction(t.Context(), appmoderation.DomainActionInput{Domain: "domain.example", Kind: moderation.DomainSuspend}); err != nil {
			t.Fatal(err)
		}
		job("domain", false)
		if _, err := e.app.Moderation.IssueAccountAction(t.Context(), appmoderation.AccountActionInput{
			TargetAccountID: e.accountID(t, remotes["account"]), Kind: moderation.ActionSuspend, ReasonCategory: moderation.CategorySpam,
		}); err != nil {
			t.Fatal(err)
		}
		job("account", false)
	})
}

// TestFollowSyncQueuesOneJob checks that the inbox only enqueues the job, and keeps one pending for
// each actor, however many posts arrive.
func TestFollowSyncQueuesOneJob(t *testing.T) {
	t.Parallel()
	syncOnBothDialects(t, nil, func(t *testing.T, e *syncEnv) {
		dan, erin := e.remote(t, "https://remote.example/users/dan"), e.remote(t, "https://remote.example/users/erin")
		for _, r := range []remoteActor{dan, erin, dan, dan} {
			o := e.offer(t, r, "bob")
			e.send(t, o)
			if got := e.net.got(o.list); len(got) != 0 {
				t.Errorf("the inbox fetched the list of %s", r.id)
			}
		}
		if jobs := mustJobs(t, e.statusesClient, appfederation.JobSyncFollows); len(jobs) != 2 {
			t.Errorf("%d pending jobs for two actors, want 2: %+v", len(jobs), jobs)
		}
	})
}

// syncHeaderOf returns the Collection-Synchronization of a delivery by alice, "" without one, and
// fails when her signature does not cover it.
func (e *syncEnv) syncHeaderOf(t *testing.T, p recordedPost) string {
	t.Helper()
	u, err := url.Parse(p.url)
	if err != nil {
		t.Fatal(err)
	}
	header := p.header.Clone()
	header.Set("Host", u.Host)
	if header.Get(syncHeaderName) == "" {
		return ""
	}
	alice, err := e.app.Accounts.FindByID(t.Context(), e.ids["alice"])
	if err != nil {
		t.Fatal(err)
	}
	r := &appfederation.SignedRequest{Method: http.MethodPost, URL: u, Header: header, Body: p.body}
	v := httpsig.New()
	sig, err := v.Parse(r)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if err := v.Verify(r, sig, appfederation.VerifyOptions{PublicKey: alicePublicKey(t, alice.Keys), Algorithm: appfederation.AlgRSAPKCS1SHA256}); err != nil {
		t.Errorf("Verify: %v", err)
	}
	got, ok := appfederation.SignedHeader(r, sig, syncHeaderName)
	if !ok {
		t.Errorf("the signature covers %v, want %s too", sig.Components, syncHeaderName)
	}
	return got
}

// list GETs the followers of alice on the server of signer.
func (e *syncEnv) list(t *testing.T, signer remoteActor) (int, []string) {
	t.Helper()
	rec := e.serve(t, signer, http.MethodGet, "/ap/actors/"+e.ids["alice"]+"/followers_synchronization",
		http.Header{"Accept": {"application/activity+json"}}, nil, appfederation.SignOptions{
			Scheme: appfederation.SchemeCavage, Algorithm: appfederation.AlgRSAPKCS1SHA256, Components: []string{"(request-target)", "host", "date"},
		})
	var doc struct {
		OrderedItems []string `json:"orderedItems"`
	}
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
	}
	slices.Sort(doc.OrderedItems)
	return rec.Code, doc.OrderedItems
}

// TestFollowerSyncSending checks the sending side: alice's followers-only posts carry to each server
// the digest of its own followers, and the list that they name gives a server those and no other's,
// to verified requests alone, while she hides her followers.
func TestFollowerSyncSending(t *testing.T) {
	t.Parallel()
	syncOnBothDialects(t, map[string]string{"MY_QUEUE": "inline"}, func(t *testing.T, e *syncEnv) {
		dan, erin := e.remote(t, "https://one.example/users/dan"), e.remote(t, "https://one.example/users/erin")
		frank, gina := e.remote(t, "https://two.example/users/frank"), e.remote(t, "https://three.example/users/gina")
		for _, r := range []remoteActor{dan, erin, frank} {
			if code := e.receive(t, r, map[string]any{"id": r.id + "/follow", "type": "Follow", "actor": r.id, "object": e.uri("alice")}, syncSignature{}); code != http.StatusAccepted {
				t.Fatalf("Follow of %s = %d", r.id, code)
			}
		}
		if res := e.do("alice", http.MethodPatch, "/accounts/update_credentials", map[string]any{"follows_visibility": "private"}, nil); res.StatusCode != http.StatusOK {
			t.Fatalf("hiding alice's followers = %d", res.StatusCode)
		}

		header := func(followers ...string) string {
			return fmt.Sprintf(`collectionId="%[1]s/followers", url="%[1]s/followers_synchronization", digest="%[2]s"`, e.uri("alice"), syncDigest(followers...))
		}
		params := func(value string) map[string]string {
			t.Helper()
			if value == "" {
				return nil
			}
			m, err := federation.ParseHeaderParameters(value)
			if err != nil {
				t.Errorf("header %q: %v", value, err)
			}
			return m
		}
		for visibility, carries := range map[string]bool{"public": false, "unlisted": false, "private": true, "local": true} {
			e.net.sentTo("")
			e.post("alice", map[string]any{"text": "a " + visibility + " post", "visibility": visibility})
			e.net.relayNet.mu.Lock()
			posts := slices.Clone(e.net.posts)
			e.net.relayNet.mu.Unlock()
			if len(posts) != 3 {
				t.Fatalf("%d deliveries of a %s post, want 3", len(posts), visibility)
			}
			for _, p := range posts {
				want := header(dan.id, erin.id)
				if strings.HasPrefix(p.url, "https://two.example/") {
					want = header(frank.id)
				}
				if !carries {
					want = ""
				}
				if got := e.syncHeaderOf(t, p); !reflect.DeepEqual(params(got), params(want)) {
					t.Errorf("a %s post to %s carries %q, want %q", visibility, p.url, got, want)
				}
			}
		}

		for _, tc := range []struct {
			signer remoteActor
			want   []string
		}{{dan, []string{dan.id, erin.id}}, {frank, []string{frank.id}}, {gina, nil}} {
			code, got := e.list(t, tc.signer)
			if code != http.StatusOK || !slices.Equal(got, tc.want) {
				t.Errorf("the list for %s = %d %v, want %v", tc.signer.id, code, got, tc.want)
			}
		}
		path := "/ap/actors/" + e.ids["alice"] + "/followers_synchronization"
		if code, doc := apGet(t, e.statusesClient, path); code != http.StatusUnauthorized || doc["orderedItems"] != nil {
			t.Errorf("unsigned GET of the list = %d %v, want 401", code, doc)
		}
		forged := remoteActor{id: dan.id, key: gina.key}
		if code, got := e.list(t, forged); code != http.StatusUnauthorized {
			t.Errorf("GET of the list with a signature that does not verify = %d %v, want 401", code, got)
		}
		if _, err := e.app.Moderation.IssueDomainAction(t.Context(), appmoderation.DomainActionInput{Domain: "two.example", Kind: moderation.DomainSuspend}); err != nil {
			t.Fatal(err)
		}
		if code, got := e.list(t, frank); code == http.StatusOK {
			t.Errorf("GET of the list by a suspended server = 200 %v, want it refused", got)
		}
	})
}

// TestFollowerSyncReplacedFollower checks the digest after one follower left and another came: their
// number is the same, and the header is of the followers that there are when the post is sent.
func TestFollowerSyncReplacedFollower(t *testing.T) {
	t.Parallel()
	syncOnBothDialects(t, map[string]string{"MY_QUEUE": "inline"}, func(t *testing.T, e *syncEnv) {
		dan, erin := e.remote(t, "https://one.example/users/dan"), e.remote(t, "https://one.example/users/erin")
		follow := func(r remoteActor) map[string]any {
			return map[string]any{"id": r.id + "/follow", "type": "Follow", "actor": r.id, "object": e.uri("alice")}
		}
		receive := func(r remoteActor, activity map[string]any) {
			t.Helper()
			if code := e.receive(t, r, activity, syncSignature{}); code != http.StatusAccepted {
				t.Fatalf("%s of %s = %d, want 202", activity["type"], r.id, code)
			}
		}
		check := func(when string, r remoteActor) {
			t.Helper()
			e.net.sentTo("")
			e.post("alice", map[string]any{"text": "for followers", "visibility": "private"})
			posts := e.net.sentTo(r.id + "/inbox")
			if len(posts) != 1 {
				t.Fatalf("%s: %d deliveries to %s, want 1", when, len(posts), r.id)
			}
			m, err := federation.ParseHeaderParameters(e.syncHeaderOf(t, posts[0]))
			if want := syncDigest(r.id); err != nil || m["digest"] != want {
				t.Errorf("%s: digest = %q, %v; want %s of %s alone", when, m["digest"], err, want, r.id)
			}
			if code, got := e.list(t, r); code != http.StatusOK || !slices.Equal(got, []string{r.id}) {
				t.Errorf("%s: the list = %d %v, want %s alone", when, code, got, r.id)
			}
		}
		receive(dan, follow(dan))
		check("before", dan)
		receive(dan, map[string]any{"id": dan.id + "/undo", "type": "Undo", "actor": dan.id, "object": follow(dan)})
		receive(erin, follow(erin))
		check("at once", erin)
		for _, d := range []time.Duration{time.Second, 10 * time.Second, time.Minute, 10 * time.Minute} {
			e.clock.Advance(d)
			check("after another "+d.String(), erin)
		}
	})
}

// TestFollowerSyncRetry checks that a delivery made again carries the digest of the followers at the
// time of the retry.
func TestFollowerSyncRetry(t *testing.T) {
	t.Parallel()
	syncOnBothDialects(t, nil, func(t *testing.T, e *syncEnv) {
		ctx := t.Context()
		const sharedInbox = "https://one.example/inbox"
		var followers []string
		follow := func(name string) {
			t.Helper()
			r := newRemoteActorWith(t, e.net.relayNet, "https://one.example/users/"+name, "Person", func(doc map[string]any) {
				doc["inbox"] = doc["id"].(string) + "/inbox"
				doc["endpoints"] = map[string]any{"sharedInbox": sharedInbox}
			})
			if _, err := e.app.RemoteActors.Resolve(ctx, r.id); err != nil {
				t.Fatal(err)
			}
			if err := e.app.Graph.ReceiveFollow(ctx, appgraph.ReceiveFollowInput{URI: r.id + "/follow", FollowerID: e.accountID(t, r), FolloweeID: e.ids["alice"]}); err != nil {
				t.Fatal(err)
			}
			followers = append(followers, r.id)
		}
		follow("dan")
		e.post("alice", map[string]any{"text": "for followers", "visibility": "private"})
		run := func(typ string, j queue.PendingJob) queue.Result {
			t.Helper()
			h, _, _ := e.app.Handlers.Lookup(typ)
			return h(ctx, queue.Job{ID: j.ID, Type: j.Type, Payload: j.Payload})
		}
		for _, j := range mustJobs(t, e.statusesClient, appfederation.JobFanOut) {
			if res := run(appfederation.JobFanOut, j); res.Err() != nil {
				t.Fatal(res.Err())
			}
		}
		// The deliveries of the Accept of the follow and of the Create.
		deliver := func(refuse bool) string {
			t.Helper()
			e.net.mu.Lock()
			e.net.refuse[sharedInbox] = refuse
			e.net.mu.Unlock()
			e.net.sentTo("")
			for _, j := range mustJobs(t, e.statusesClient, appfederation.JobDeliver) {
				run(appfederation.JobDeliver, j)
			}
			var found []string
			for _, p := range e.net.sentTo(sharedInbox) {
				if documents(t, []recordedPost{p})[0]["type"] == "Create" {
					found = append(found, e.syncHeaderOf(t, p))
				}
			}
			if len(found) != 1 {
				t.Fatalf("%d requests with the Create, want 1", len(found))
			}
			m, err := federation.ParseHeaderParameters(found[0])
			if err != nil {
				t.Fatalf("header %q: %v", found[0], err)
			}
			return m["digest"]
		}
		if got, want := deliver(true), syncDigest(followers...); got != want {
			t.Errorf("digest of the first request = %s, want %s", got, want)
		}
		follow("erin")
		if got, want := deliver(false), syncDigest(followers...); got != want {
			t.Errorf("digest of the retry = %s, want %s of both followers", got, want)
		}
	})
}
