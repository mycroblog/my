// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/adapter/httpsig"
	appfederation "github.com/mycroblog/my/internal/app/federation"
	appgraph "github.com/mycroblog/my/internal/app/graph"
	"github.com/mycroblog/my/internal/app/identity"
	appinstance "github.com/mycroblog/my/internal/app/instance"
	"github.com/mycroblog/my/internal/app/kernel"
	appmoderation "github.com/mycroblog/my/internal/app/moderation"
	appnotification "github.com/mycroblog/my/internal/app/notification"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/domain/federation"
	"github.com/mycroblog/my/internal/domain/instance"
	"github.com/mycroblog/my/internal/domain/moderation"
	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit"
)

const (
	blockHeaderName = "Block-Synchronization"
	blockListPath   = "/ap/block_synchronization"
)

// blockNet is a syncNet whose GETs of a URL of status answer that status, and whose POSTs that are
// not signed with RFC 9421 get 401 while rfc9421 is set.
type blockNet struct {
	*syncNet
	mu      sync.Mutex
	status  map[string]int
	rfc9421 bool
}

func (n *blockNet) Do(ctx context.Context, req *kernel.HTTPRequest) (*kernel.HTTPResponse, error) {
	resp, err := n.syncNet.Do(ctx, req)
	n.mu.Lock()
	defer n.mu.Unlock()
	if err != nil {
		return resp, err
	}
	if code := n.status[req.URL]; req.Method != http.MethodPost && code != 0 {
		resp.StatusCode = code
	}
	if req.Method == http.MethodPost && n.rfc9421 && req.Header.Get("Signature-Input") == "" {
		resp.StatusCode = http.StatusUnauthorized
	}
	return resp, nil
}

// blockEnv is a syncEnv on a blockNet.
type blockEnv struct {
	*syncEnv
	blocks *blockNet
}

// blocksOnBothDialects runs a test on SQLite and on PostgreSQL with the inline queue.
func blocksOnBothDialects(t *testing.T, run func(t *testing.T, e *blockEnv)) {
	t.Helper()
	for name, database := range map[string]func(*testing.T) string{
		"sqlite":   func(t *testing.T) string { return newDatabase(t, true) },
		"postgres": newPostgresDatabase,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			net := &syncNet{relayNet: &relayNet{docs: map[string][]byte{}}, refuse: map[string]bool{}, moved: map[string]string{}}
			e := &blockEnv{
				syncEnv: &syncEnv{net: net, clock: testkit.NewClock(time.Now().UTC().Truncate(time.Millisecond)), meter: testkit.NewMeter()},
				blocks:  &blockNet{syncNet: net, status: map[string]int{}},
			}
			e.statusesClient = newStatusesClientWith(t, map[string]string{"MY_DATABASE": name, "MY_DATABASE_URL": database(t), "MY_QUEUE": "inline"},
				platform.AppOptions{HTTPClient: e.blocks, Clock: e.clock, Meter: e.meter}, "alice", "bob", "carol")
			run(t, e)
		})
	}
}

// blockMembers is the digest of blocks given as blocker, blocked, blocker, blocked, and so on.
func blockMembers(uris ...string) string {
	var members []string
	for p := range slices.Chunk(uris, 2) {
		members = append(members, p[0]+" "+p[1])
	}
	return syncDigest(members...)
}

func blockHeaderValue(list, digest string) string {
	return fmt.Sprintf(`url="%s", digest="%s"`, list, digest)
}

// blockDelivery is a post of actor, about nobody here, with a Block-Synchronization.
type blockDelivery struct {
	signer, actor      remoteActor
	list, digest       string
	uncovered, rfc9421 bool
	// followers is a Collection-Synchronization that goes with it, "" for none.
	followers string
}

// serveBlocks serves at id the list of blocks, given as in blockMembers.
func (e *blockEnv) serveBlocks(t *testing.T, id, digest string, uris ...string) {
	t.Helper()
	items := []map[string]any{}
	for p := range slices.Chunk(uris, 2) {
		items = append(items, map[string]any{"type": "Block", "actor": p[0], "object": p[1]})
	}
	e.net.serve(t, id, map[string]any{
		"@context": "https://www.w3.org/ns/activitystreams", "id": id, "type": "OrderedCollection", "totalItems": len(items),
		"orderedItems": items, "blockSynchronizationDigest": digest,
	})
}

func (e *blockEnv) deliver(t *testing.T, d *blockDelivery) {
	t.Helper()
	e.posts++
	id := fmt.Sprintf("%s/statuses/%d", d.actor.id, e.posts)
	public := []string{"https://www.w3.org/ns/activitystreams#Public"}
	body, err := json.Marshal(map[string]any{
		"@context": "https://www.w3.org/ns/activitystreams", "id": id + "/activity", "type": "Create", "actor": d.actor.id, "to": public,
		"object": map[string]any{"id": id, "type": "Note", "attributedTo": d.actor.id, "to": public, "content": "<p>hello</p>", "published": e.clock.Now().UTC().Format(time.RFC3339)},
	})
	if err != nil {
		t.Fatal(err)
	}
	opts := appfederation.SignOptions{Scheme: appfederation.SchemeCavage, Algorithm: appfederation.AlgRSAPKCS1SHA256, Components: []string{"(request-target)", "host", "date", "digest"}}
	if d.rfc9421 {
		opts.Scheme, opts.Components, opts.TTL = appfederation.SchemeRFC9421, []string{"@method", "@target-uri", "content-digest"}, 5*time.Minute
	}
	header := http.Header{"Content-Type": {"application/activity+json"}}
	for name, value := range map[string]string{blockHeaderName: blockHeaderValue(d.list, d.digest), syncHeaderName: d.followers} {
		if value == "" {
			continue
		}
		header.Set(name, value)
		if !d.uncovered {
			opts.Components = append(opts.Components, strings.ToLower(name))
		}
	}
	if rec := e.serve(t, d.signer, http.MethodPost, "/ap/inbox", header, body, opts); rec.Code != http.StatusAccepted {
		t.Fatalf("POST of %s = %d %s, want 202", id, rec.Code, rec.Body)
	}
}

// runBlockJobs runs the pending jobs of the block synchronization, which the queue would run after
// BlockSyncDelay, and returns how many there were.
func runBlockJobs(t *testing.T, app *platform.App, clock *testkit.Clock) int {
	t.Helper()
	jobs, err := app.JobInspector.ListJobs(t.Context(), clock.Now(), queue.JobFilter{Type: appfederation.JobSyncBlocks}, queue.JobPosition{}, 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, j := range jobs {
		if got := j.RunAt.Sub(clock.Now()); got > appfederation.BlockSyncDelay || got <= 0 {
			t.Errorf("the job runs in %v, want within %v", got, appfederation.BlockSyncDelay)
		}
		h, _, ok := app.Handlers.Lookup(j.Type)
		if !ok {
			t.Fatal("no handler for " + j.Type)
		}
		if err := app.JobCanceler.CancelJob(t.Context(), clock.Now(), j.ID); err != nil {
			t.Fatal(err)
		}
		h(t.Context(), queue.Job{ID: j.ID, Type: j.Type, Payload: j.Payload, Attempt: 1})
	}
	return len(jobs)
}

// blocked reports whether r blocks the local user, as this server has recorded.
func (e *blockEnv) blocked(t *testing.T, r remoteActor, user string) bool {
	t.Helper()
	rel, err := e.app.Graph.Relationship(t.Context(), e.ids[user], e.accountID(t, r))
	if err != nil {
		t.Fatal(err)
	}
	return rel.BlockedBy
}

// receiveBlockOf makes r block the local user with a Block; id is "" for one without an id.
func (e *blockEnv) receiveBlockOf(t *testing.T, r remoteActor, user, id string) {
	t.Helper()
	act := map[string]any{"type": "Block", "actor": r.id, "object": e.uri(user), "id": id}
	if code := e.receive(t, r, act, syncSignature{}); code != http.StatusAccepted || !e.blocked(t, r, user) {
		t.Fatalf("Block of %s = %d, recorded %v", user, code, e.blocked(t, r, user))
	}
}

// blockReceptions are deliveries whose list has the block of bob, which is recorded, and that of
// carol, which is not, and leaves out that of alice.
var blockReceptions = []struct {
	name string
	edit func(t *testing.T, e *blockEnv, d *blockDelivery)
	// repaired says that alice's block is lifted and carol's recorded; queued that the delivery
	// enqueues the job.
	repaired, queued bool
}{
	{"draft-cavage", func(*testing.T, *blockEnv, *blockDelivery) {}, true, true},
	{"rfc9421", func(_ *testing.T, _ *blockEnv, d *blockDelivery) { d.rfc9421 = true }, true, true},
	{"both-headers-cavage", func(t *testing.T, e *blockEnv, d *blockDelivery) { d.withFollowers(t, e) }, true, true},
	{"both-headers-rfc9421", func(t *testing.T, e *blockEnv, d *blockDelivery) { d.withFollowers(t, e); d.rfc9421 = true }, true, true},

	{"uncovered-cavage", func(_ *testing.T, _ *blockEnv, d *blockDelivery) { d.uncovered = true }, false, false},
	{"uncovered-rfc9421", func(_ *testing.T, _ *blockEnv, d *blockDelivery) { d.uncovered, d.rfc9421 = true, true }, false, false},
	{"by-another-server", func(t *testing.T, e *blockEnv, d *blockDelivery) {
		d.signer = e.remote(t, "https://foreign.example/users/mallory")
		d.actor = d.signer
	}, false, false},
	{"list-on-another-port", func(t *testing.T, e *blockEnv, d *blockDelivery) {
		d.list = strings.Replace(d.list, ".example/", ".example:8443/", 1)
		e.serveBlocks(t, d.list, d.digest, d.actor.id, e.uri("bob"), d.actor.id, e.uri("carol"))
	}, false, false},

	{"status-401", blockListStatus(http.StatusUnauthorized), false, true},
	{"status-403", blockListStatus(http.StatusForbidden), false, true},
	{"status-404", blockListStatus(http.StatusNotFound), false, true},
	{"status-410", blockListStatus(http.StatusGone), false, true},
	{"status-500", blockListStatus(http.StatusInternalServerError), false, true},
	{"status-503", blockListStatus(http.StatusServiceUnavailable), false, true},
	{"redirected", func(_ *testing.T, e *blockEnv, d *blockDelivery) {
		e.net.mu.Lock()
		defer e.net.mu.Unlock()
		e.net.moved[d.list] = "https://elsewhere.example/blocks"
	}, false, true},
}

// blockListStatus answers the fetch of the list, whose body is still the whole list, with code.
func blockListStatus(code int) func(*testing.T, *blockEnv, *blockDelivery) {
	return func(_ *testing.T, e *blockEnv, d *blockDelivery) {
		e.blocks.mu.Lock()
		defer e.blocks.mu.Unlock()
		e.blocks.status[d.list] = code
	}
}

// withFollowers adds a Collection-Synchronization whose digest differs, so that its list is fetched.
func (d *blockDelivery) withFollowers(t *testing.T, e *blockEnv) {
	t.Helper()
	list := d.actor.id + "/followers_synchronization"
	e.serveList(t, list, nil, "")
	d.followers = fmt.Sprintf(`collectionId="%s/followers", url="%s", digest="%s"`, d.actor.id, list, syncDigest("another"))
}

// TestBlockSyncReceiving checks which deliveries repair the blocks of a server (FEP-070c, ADR-0006
// §34), in both signature schemes and beside a Collection-Synchronization: only a header that the
// signature covers and whose list is on the signer's server is used, and a list that the server
// does not serve lifts nothing. Nobody is notified and nothing is sent.
func TestBlockSyncReceiving(t *testing.T) {
	t.Parallel()
	blocksOnBothDialects(t, func(t *testing.T, e *blockEnv) {
		instanceActor, err := e.app.Accounts.EnsureInstanceActor(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		remotes := map[string]remoteActor{}
		for _, tc := range blockReceptions {
			r := e.remote(t, "https://"+tc.name+".example/users/dan")
			e.receiveBlockOf(t, r, "alice", r.id+"/blocks/1")
			e.receiveBlockOf(t, r, "bob", "")
			remotes[tc.name] = r
		}
		e.clock.Advance(federation.BlockSyncGrace + time.Minute)
		notified := e.notifications(t, "alice") + e.notifications(t, "carol")
		for _, tc := range blockReceptions {
			t.Run(tc.name, func(t *testing.T) {
				r := remotes[tc.name]
				listed := []string{r.id, e.uri("bob"), r.id, e.uri("carol")}
				d := &blockDelivery{signer: r, actor: r, list: "https://" + tc.name + ".example/blocks", digest: blockMembers(listed...)}
				e.serveBlocks(t, d.list, d.digest, listed...)
				tc.edit(t, e, d)
				e.net.sentTo("")
				e.deliver(t, d)
				if got := len(e.net.got(d.list)); got != 0 {
					t.Errorf("the inbox fetched the list %d times, want the job to do it", got)
				}
				if d.followers != "" && len(e.net.got(r.id+"/followers_synchronization")) != 1 {
					t.Error("the Collection-Synchronization beside the header was not used")
				}
				if got := runBlockJobs(t, e.app, e.clock); (got == 1) != tc.queued || got > 1 {
					t.Errorf("%d jobs, want one: %v", got, tc.queued)
				}
				if got := e.blocked(t, r, "alice"); got == tc.repaired {
					t.Errorf("alice's block, which is not listed, is in force: %v, want %v", got, !tc.repaired)
				}
				if !e.blocked(t, r, "bob") {
					t.Error("bob's block, which is listed, was lifted")
				}
				if got := e.blocked(t, r, "carol"); got != tc.repaired {
					t.Errorf("carol's block, which is listed, is in force: %v, want %v", got, tc.repaired)
				}
				gets := e.net.got(d.list)
				if (len(gets) > 0) != tc.queued {
					t.Errorf("the list was fetched %d times, want fetched: %v", len(gets), tc.queued)
				}
				for _, g := range gets {
					if !strings.Contains(g.header.Get("Signature")+g.header.Get("Signature-Input"), instanceActor.ID) {
						t.Errorf("the fetch is signed %q, want by the instance actor", g.header.Get("Signature"))
					}
				}
				if sent := documents(t, e.net.sentTo(r.id+"/inbox")); len(sent) != 0 {
					t.Errorf("sent %v, want nothing", sent)
				}
			})
		}
		if got := e.notifications(t, "alice") + e.notifications(t, "carol"); got != notified {
			t.Errorf("%d notifications, want the %d from before", got, notified)
		}
	})
}

// TestBlockSyncQueuesOneJob checks that the deliveries of one server, whoever signs them, keep one job
// pending, and those of another server another.
func TestBlockSyncQueuesOneJob(t *testing.T) {
	t.Parallel()
	blocksOnBothDialects(t, func(t *testing.T, e *blockEnv) {
		dan, erin, frank := e.remote(t, "https://one.example/users/dan"), e.remote(t, "https://one.example/users/erin"), e.remote(t, "https://two.example/users/frank")
		for _, r := range []remoteActor{dan, erin, frank, dan} {
			u, err := url.Parse(r.id)
			if err != nil {
				t.Fatal(err)
			}
			e.deliver(t, &blockDelivery{signer: r, actor: r, list: "https://" + u.Host + "/blocks", digest: blockMembers(r.id, e.uri("alice"))})
		}
		if got := runBlockJobs(t, e.app, e.clock); got != 2 {
			t.Errorf("%d pending jobs for two servers, want 2", got)
		}
	})
}

// TestBlockSyncUndo checks that an Undo with an embedded Block lifts a block that the server's list
// added, which has no id here, whatever the id of the Block is, but only for that pair and only
// when the blocker signs it; a block received with an id is lifted by that id alone.
func TestBlockSyncUndo(t *testing.T) {
	t.Parallel()
	blocksOnBothDialects(t, func(t *testing.T, e *blockEnv) {
		dan, erin := e.remote(t, "https://one.example/users/dan"), e.remote(t, "https://one.example/users/erin")
		e.receiveBlockOf(t, dan, "bob", dan.id+"/blocks/bob")
		listed := []string{dan.id, e.uri("alice"), dan.id, e.uri("bob"), dan.id, e.uri("carol"), erin.id, e.uri("alice")}
		d := &blockDelivery{signer: dan, actor: dan, list: "https://one.example/blocks", digest: blockMembers(listed...)}
		e.serveBlocks(t, d.list, d.digest, listed...)
		e.deliver(t, d)
		if runBlockJobs(t, e.app, e.clock) != 1 || !e.blocked(t, dan, "alice") || !e.blocked(t, dan, "carol") || !e.blocked(t, erin, "alice") {
			t.Fatal("the list did not add the blocks")
		}
		undo := func(signer, blocker remoteActor, user string) {
			t.Helper()
			e.posts++
			id := fmt.Sprintf("%s/blocks/unknown-%d", blocker.id, e.posts)
			if code := e.receive(t, signer, map[string]any{
				"id": id + "/undo", "type": "Undo", "actor": signer.id,
				"object": map[string]any{"id": id, "type": "Block", "actor": blocker.id, "object": e.uri(user)},
			}, syncSignature{}); code != http.StatusAccepted && code < 400 {
				t.Fatalf("Undo = %d", code)
			}
		}
		check := func(when string, alice, bob, carol, byErin bool) {
			t.Helper()
			for _, c := range []struct {
				r    remoteActor
				user string
				want bool
			}{{dan, "alice", alice}, {dan, "bob", bob}, {dan, "carol", carol}, {erin, "alice", byErin}} {
				if got := e.blocked(t, c.r, c.user); got != c.want {
					t.Errorf("%s: %s blocks %s: %v, want %v", when, c.r.id, c.user, got, c.want)
				}
			}
		}
		undo(erin, dan, "alice")
		check("erin undoes dan's block", true, true, true, true)
		undo(dan, dan, "bob")
		check("dan undoes another block than the one with an id", true, true, true, true)
		undo(dan, dan, "alice")
		check("dan undoes his block of alice", false, true, true, true)
	})
}

// blockHeaderOf returns the Block-Synchronization of a delivery by the local user, "" without one,
// and whether it has a Collection-Synchronization; it fails when the signature does not cover them.
func (e *blockEnv) blockHeaderOf(t *testing.T, user string, p recordedPost) (value string, followers, rfc9421 bool) {
	t.Helper()
	u, err := url.Parse(p.url)
	if err != nil {
		t.Fatal(err)
	}
	header := p.header.Clone()
	header.Set("Host", u.Host)
	a, err := e.app.Accounts.FindByID(t.Context(), e.ids[user])
	if err != nil {
		t.Fatal(err)
	}
	r := &appfederation.SignedRequest{Method: http.MethodPost, URL: u, Header: header, Body: p.body}
	v := httpsig.New()
	sig, err := v.Parse(r)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if err := v.Verify(r, sig, appfederation.VerifyOptions{PublicKey: alicePublicKey(t, a.Keys), Algorithm: appfederation.AlgRSAPKCS1SHA256}); err != nil {
		t.Errorf("Verify: %v", err)
	}
	for _, name := range []string{blockHeaderName, syncHeaderName} {
		if header.Get(name) == "" {
			continue
		}
		if _, ok := appfederation.SignedHeader(r, sig, name); !ok {
			t.Errorf("the signature covers %v, want %s too", sig.Components, name)
		}
	}
	return header.Get(blockHeaderName), header.Get(syncHeaderName) != "", header.Get("Signature-Input") != ""
}

// TestBlockSyncSending checks the Block-Synchronization of deliveries: none to a server whose accounts
// were never blocked, and to the others the digest of the blocks of their accounts as they are when
// the request is sent, zeros once the last one is lifted, covered by both signature schemes, also
// beside a Collection-Synchronization.
func TestBlockSyncSending(t *testing.T) {
	t.Parallel()
	blocksOnBothDialects(t, func(t *testing.T, e *blockEnv) {
		ctx := t.Context()
		dan, erin, frank := e.remote(t, "https://one.example/users/dan"), e.remote(t, "https://one.example/users/erin"), e.remote(t, "https://two.example/users/frank")
		// erin and frank follow alice, so that her posts go to both servers.
		for _, r := range []remoteActor{erin, frank} {
			if code := e.receive(t, r, map[string]any{"id": r.id + "/follow", "type": "Follow", "actor": r.id, "object": e.uri("alice")}, syncSignature{}); code != http.StatusAccepted {
				t.Fatalf("Follow = %d", code)
			}
		}
		post := func(when string, want string) {
			t.Helper()
			for _, visibility := range []string{"public", "private"} {
				e.net.sentTo("")
				e.post("alice", map[string]any{"text": "hello", "visibility": visibility})
				e.net.relayNet.mu.Lock()
				posts := slices.Clone(e.net.posts)
				e.net.relayNet.mu.Unlock()
				last := map[string]recordedPost{}
				for _, p := range posts {
					last[p.url] = p
				}
				if len(last) != 2 {
					t.Fatalf("%s: posts to %d inboxes, want 2", when, len(last))
				}
				for inbox, p := range last {
					expect := want
					if strings.HasPrefix(inbox, "https://two.example/") {
						expect = ""
					}
					got, followers, rfc := e.blockHeaderOf(t, "alice", p)
					if got != expect {
						params, err := federation.ParseHeaderParameters(got)
						if expect == "" || err != nil || blockHeaderValue(params["url"], params["digest"]) != expect {
							t.Errorf("%s: a %s post to %s carries %q, want %q", when, visibility, inbox, got, expect)
						}
					}
					if followers != (visibility == "private") || rfc != e.blocks.rfc9421 {
						t.Errorf("%s: a %s post to %s: Collection-Synchronization %v, RFC 9421 %v", when, visibility, inbox, followers, rfc)
					}
				}
			}
		}
		header := func(uris ...string) string {
			return blockHeaderValue("https://"+syncHost+blockListPath, blockMembers(uris...))
		}
		change := func(do func(context.Context, string, string) (appgraph.Relationship, error), user string, r remoteActor) {
			t.Helper()
			if _, err := do(ctx, e.ids[user], e.accountID(t, r)); err != nil {
				t.Fatal(err)
			}
		}
		post("before any block", "")
		if _, err := e.app.Graph.Mute(ctx, e.ids["bob"], e.accountID(t, dan), appgraph.MuteInput{}); err != nil {
			t.Fatal(err)
		}
		e.receiveBlockOf(t, dan, "carol", "")
		post("after a mute and a received block", "")

		e.net.sentTo("")
		change(e.app.Graph.Block, "bob", dan)
		sent := e.net.sentTo(dan.id + "/inbox")
		if len(sent) != 1 {
			t.Fatalf("%d deliveries of the Block, want 1", len(sent))
		}
		if got, _, _ := e.blockHeaderOf(t, "bob", sent[0]); !strings.Contains(got, blockMembers(e.uri("bob"), dan.id)) {
			t.Errorf("the Block itself carries %q, want the digest with it", got)
		}
		post("after a block", header(e.uri("bob"), dan.id))
		change(e.app.Graph.Block, "carol", dan)
		post("after another block", header(e.uri("bob"), dan.id, e.uri("carol"), dan.id))
		change(e.app.Graph.Unblock, "bob", dan)
		post("after an unblock", header(e.uri("carol"), dan.id))
		e.blocks.mu.Lock()
		e.blocks.rfc9421 = true
		e.blocks.mu.Unlock()
		post("with RFC 9421", header(e.uri("carol"), dan.id))
		change(e.app.Graph.Unblock, "carol", dan)
		post("after the last unblock", header())

		refs, err := e.app.Accounts.AccountRefs(ctx, []string{e.ids["alice"], e.accountID(t, dan), testkit.NamedID("missing")})
		if a, d := refs[e.ids["alice"]], refs[e.accountID(t, dan)]; err != nil || len(refs) != 2 || a.URI != e.uri("alice") || !a.Local || a.Deleted || d.URI != dan.id || d.Local || d.Deleted {
			t.Errorf("AccountRefs = %+v, %v; want alice and dan", refs, err)
		}
	})
}

// blockList GETs the list of this server's blocks as signer.
func (e *blockEnv) blockList(t *testing.T, signer remoteActor, query string) (*httptest.ResponseRecorder, federation.BlockListPage) {
	t.Helper()
	rec := e.serve(t, signer, http.MethodGet, blockListPath+query, http.Header{"Accept": {"application/activity+json"}}, nil, appfederation.SignOptions{
		Scheme: appfederation.SchemeCavage, Algorithm: appfederation.AlgRSAPKCS1SHA256, Components: []string{"(request-target)", "host", "date"},
	})
	if rec.Code != http.StatusOK {
		return rec, federation.BlockListPage{}
	}
	p, err := federation.ReadBlockListPage(rec.Body.Bytes())
	if err != nil || p.Unreadable != 0 {
		t.Fatalf("the list %s = %+v, %v", rec.Body, p, err)
	}
	return rec, p
}

// TestBlockListEndpoint checks who reads which blocks over HTTP: a verified signer those of its own
// server, an unsigned or forged request none (401), and a server that this one does not federate
// with a 403, which is never an empty list; nothing is served with federation off.
func TestBlockListEndpoint(t *testing.T) {
	t.Parallel()
	blocksOnBothDialects(t, func(t *testing.T, e *blockEnv) {
		ctx := t.Context()
		dan, erin := e.remote(t, "https://one.example/users/dan"), e.remote(t, "https://one.example/users/erin")
		frank, gina := e.remote(t, "https://two.example/users/frank"), e.remote(t, "https://three.example/users/gina")
		for _, b := range []struct {
			user string
			r    remoteActor
		}{{"alice", dan}, {"bob", frank}} {
			if _, err := e.app.Graph.Block(ctx, e.ids[b.user], e.accountID(t, b.r)); err != nil {
				t.Fatal(err)
			}
		}
		e.receiveBlockOf(t, dan, "bob", "")
		for _, tc := range []struct {
			signer remoteActor
			want   []federation.BlockPair
		}{
			{dan, []federation.BlockPair{{Actor: federation.IRI(e.uri("alice")), Object: federation.IRI(dan.id)}}},
			{erin, []federation.BlockPair{{Actor: federation.IRI(e.uri("alice")), Object: federation.IRI(dan.id)}}},
			{frank, []federation.BlockPair{{Actor: federation.IRI(e.uri("bob")), Object: federation.IRI(frank.id)}}},
			{gina, nil},
		} {
			rec, p := e.blockList(t, tc.signer, "?origin=https://two.example")
			var uris []string
			for _, b := range tc.want {
				uris = append(uris, string(b.Actor), string(b.Object))
			}
			if rec.Code != http.StatusOK || !slices.Equal(p.Items, tc.want) || p.Digest == nil || p.Digest.String() != blockMembers(uris...) ||
				rec.Header().Get("ETag") != `"`+blockMembers(uris...)+`"` || rec.Header().Get("Cache-Control") != "private, no-store" {
				t.Errorf("the list for %s = %d %v %s, want %v", tc.signer.id, rec.Code, rec.Header(), rec.Body, tc.want)
			}
		}
		if code, doc := apGet(t, e.statusesClient, blockListPath); code != http.StatusUnauthorized || doc["orderedItems"] != nil {
			t.Errorf("unsigned GET = %d %v, want 401", code, doc)
		}
		if rec, _ := e.blockList(t, remoteActor{id: dan.id, key: gina.key}, ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("GET with a signature that does not verify = %d, want 401", rec.Code)
		}
		if rec, _ := e.blockList(t, dan, "?page=true&after=unknown"); rec.Code != http.StatusNotFound {
			t.Errorf("GET with an unknown cursor = %d, want 404", rec.Code)
		}
		actor, err := e.app.Accounts.EnsureInstanceActor(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if code, doc := apGet(t, e.statusesClient, "/ap/actors/"+actor.ID); code != http.StatusOK || doc["blockSynchronization"] != "https://"+syncHost+blockListPath {
			t.Errorf("the instance actor = %d %v, want its blockSynchronization", code, doc["blockSynchronization"])
		}

		refused := func(when string, r remoteActor) {
			t.Helper()
			if rec, _ := e.blockList(t, r, ""); rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "orderedItems") {
				t.Errorf("%s: GET by %s = %d %s, want 403", when, r.id, rec.Code, rec.Body)
			}
		}
		if _, err := e.app.Moderation.IssueDomainAction(ctx, appmoderation.DomainActionInput{Domain: "two.example", Kind: moderation.DomainSuspend}); err != nil {
			t.Fatal(err)
		}
		refused("suspended", frank)
		if _, _, err := e.app.Moderation.AllowDomain(ctx, appmoderation.AllowDomainInput{Domain: "one.example"}); err != nil {
			t.Fatal(err)
		}
		if _, err := e.app.Instance.SetSetting(ctx, appinstance.SetSettingInput{Key: instance.SettingFederationScope, Value: string(instance.FederationScopeAllowlist)}); err != nil {
			t.Fatal(err)
		}
		refused("not allowed", gina)
		if rec, _ := e.blockList(t, dan, ""); rec.Code != http.StatusOK {
			t.Errorf("GET by an allowed server = %d, want 200", rec.Code)
		}
		e.setMode(t, federation.ModeOff)
		if rec, _ := e.blockList(t, dan, ""); rec.Code != http.StatusNotFound {
			t.Errorf("GET with federation off = %d, want 404", rec.Code)
		}
	})
}

// blockServer is one of the servers that TestBlockSyncTwoServers connects.
type blockServer struct {
	host string
	app  *platform.App
	h    http.Handler
	ids  map[string]string
	logs syncBuffer
}

func (s *blockServer) uri(user string) string {
	return "https://" + s.host + "/ap/actors/" + s.ids[user]
}

// blockServers is the network between servers of this software: it hands every request to the handler
// of its host, except the POSTs of a Block or of its Undo while lost is set, which it answers with
// 202 as if they had arrived.
type blockServers struct {
	mu      sync.Mutex
	servers map[string]*blockServer
	lost    bool
	dropped int
}

func (n *blockServers) Do(ctx context.Context, req *kernel.HTTPRequest) (*kernel.HTTPResponse, error) {
	u, err := url.Parse(req.URL)
	if err != nil {
		return nil, err
	}
	n.mu.Lock()
	s := n.servers[u.Host]
	drop := n.lost && req.Method == http.MethodPost && bytes.Contains(req.Body, []byte(`"Block"`))
	if drop {
		n.dropped++
	}
	n.mu.Unlock()
	if s == nil || drop {
		code := http.StatusNotFound
		if drop {
			code = http.StatusAccepted
		}
		return &kernel.HTTPResponse{StatusCode: code, Header: http.Header{}, URL: req.URL, Body: http.NoBody}, nil
	}
	hr := httptest.NewRequestWithContext(ctx, req.Method, req.URL, bytes.NewReader(req.Body))
	for k, v := range req.Header {
		if k != "Host" {
			hr.Header[k] = v
		}
	}
	rec := httptest.NewRecorder()
	s.h.ServeHTTP(rec, hr)
	return &kernel.HTTPResponse{StatusCode: rec.Code, Header: rec.Header(), URL: req.URL, Body: io.NopCloser(rec.Body)}, nil
}

// TestBlockSyncTwoServers loses a Block and its Undo between two servers of this software, each of
// which the next delivery repairs, without a notification. The logs of both, at the debug level,
// tell no digest and no list.
func TestBlockSyncTwoServers(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	clock := testkit.NewClock(time.Now().UTC().Truncate(time.Millisecond))
	network := &blockServers{servers: map[string]*blockServer{}}
	serve := func(host string, users ...string) *blockServer {
		t.Helper()
		s := &blockServer{host: host, ids: map[string]string{}}
		cfg := loadConfig(t, map[string]string{"MY_HOST": host, "MY_DATABASE_URL": newDatabase(t, true), "MY_QUEUE": "inline"})
		app, err := platform.NewApp(ctx, cfg, platform.AppOptions{HTTPClient: network, Clock: clock, Logger: slog.New(slog.NewTextHandler(&s.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = app.Close() })
		s.app, s.h = app, app.Handler()
		for _, user := range users {
			reg, err := app.Identity.CreateAdmin(ctx, identity.CreateAdminInput{Username: user, Email: user + "@example.com", Password: "correct horse battery staple"})
			if err != nil {
				t.Fatal(err)
			}
			s.ids[user] = reg.AccountID
		}
		if _, err := app.Accounts.EnsureInstanceActor(ctx); err != nil {
			t.Fatal(err)
		}
		network.mu.Lock()
		network.servers[host] = s
		network.mu.Unlock()
		return s
	}
	one, two := serve("one.example", "alice", "carol"), serve("two.example", "bob", "dave")
	resolve := func(s *blockServer, uri string) string {
		t.Helper()
		a, err := s.app.RemoteActors.Resolve(ctx, uri)
		if err != nil {
			t.Fatalf("Resolve(%s) on %s: %v", uri, s.host, err)
		}
		return a.Account.ID
	}
	bobOnOne, daveOnOne, aliceOnTwo := resolve(one, two.uri("bob")), resolve(one, two.uri("dave")), resolve(two, one.uri("alice"))
	notified := func() int {
		t.Helper()
		ns, err := two.app.Notifications.List(ctx, two.ids["bob"], appnotification.Query{})
		if err != nil {
			t.Fatal(err)
		}
		return len(ns)
	}
	check := func(when string, want bool) {
		t.Helper()
		rel, err := two.app.Graph.Relationship(ctx, two.ids["bob"], aliceOnTwo)
		if err != nil || rel.BlockedBy != want {
			t.Errorf("%s: alice blocks bob on his server: %v, %v; want %v", when, rel.BlockedBy, err, want)
		}
	}
	// lose changes alice's block of bob, whose activity is lost.
	lose := func(change func(context.Context, string, string) (appgraph.Relationship, error)) {
		t.Helper()
		network.mu.Lock()
		network.lost, network.dropped = true, 0
		network.mu.Unlock()
		if _, err := change(ctx, one.ids["alice"], bobOnOne); err != nil {
			t.Fatal(err)
		}
		network.mu.Lock()
		defer network.mu.Unlock()
		if network.lost = false; network.dropped != 1 {
			t.Fatalf("%d activities were lost, want 1", network.dropped)
		}
	}
	before := notified()

	lose(one.app.Graph.Block)
	check("after the lost Block", false)
	// carol's follow of dave is the next delivery.
	if _, err := one.app.Graph.Follow(ctx, one.ids["carol"], daveOnOne); err != nil {
		t.Fatal(err)
	}
	if got := runBlockJobs(t, two.app, clock); got != 1 {
		t.Fatalf("the Follow enqueued %d jobs, want 1", got)
	}
	check("after the next delivery", true)

	clock.Advance(federation.BlockSyncGrace + time.Minute)
	lose(one.app.Graph.Unblock)
	check("after the lost Undo", true)
	if _, err := one.app.Graph.Unfollow(ctx, one.ids["carol"], daveOnOne); err != nil {
		t.Fatal(err)
	}
	if got := runBlockJobs(t, two.app, clock); got != 1 {
		t.Fatalf("the Undo of the Follow enqueued %d jobs, want 1", got)
	}
	check("after the delivery after it", false)
	if got := notified(); got != before {
		t.Errorf("bob has %d notifications, want %d", got, before)
	}

	for _, s := range []*blockServer{one, two} {
		logs := s.logs.String()
		if !strings.Contains(logs, "blocks synchronized") && s == two {
			t.Error("the logs of the receiving server were not captured")
		}
		for _, secret := range []string{blockMembers(one.uri("alice"), two.uri("bob")), blockMembers(), `digest="`, `digest=\"`, one.uri("alice"), two.uri("bob")} {
			for line := range strings.Lines(logs) {
				if strings.Contains(line, secret) {
					t.Errorf("a log line of %s tells %q: %s", s.host, secret, line)
				}
			}
		}
	}
}
