// SPDX-License-Identifier: AGPL-3.0-only

package federation_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appfederation "github.com/mycroblog/my/internal/app/federation"
	appgraph "github.com/mycroblog/my/internal/app/graph"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/domain/federation"
)

const (
	blockHost = "social.example"
	peerList  = "https://a.example/blocks"
)

// blockClock is a kernel.Clock that stands still until the test advances it.
type blockClock struct{ now time.Time }

func (c *blockClock) Now() time.Time { return c.now }

func (c *blockClock) Advance(d time.Duration) { c.now = c.now.Add(d) }

// blockKV is a kernel.KeyValueStore in memory whose entries expire by its clock, for one goroutine.
type blockKV struct {
	clock   *blockClock
	entries map[string]blockEntry
}

type blockEntry struct {
	value   []byte
	expires time.Time // zero: never
}

func (s *blockKV) get(namespace, key string) ([]byte, bool) {
	e, ok := s.entries[namespace+"/"+key]
	if !ok || !e.expires.IsZero() && !e.expires.After(s.clock.now) {
		return nil, false
	}
	return e.value, true
}

func (s *blockKV) Get(_ context.Context, namespace, key string) ([]byte, error) {
	v, ok := s.get(namespace, key)
	if !ok {
		return nil, kernel.ErrKeyNotFound
	}
	return bytes.Clone(v), nil
}

func (s *blockKV) Set(_ context.Context, namespace, key string, value []byte, ttl time.Duration) error {
	e := blockEntry{value: bytes.Clone(value)}
	if ttl > 0 {
		e.expires = s.clock.now.Add(ttl)
	}
	s.entries[namespace+"/"+key] = e
	return nil
}

func (s *blockKV) Delete(_ context.Context, namespace, key string) error {
	delete(s.entries, namespace+"/"+key)
	return nil
}

func (s *blockKV) IncrBy(ctx context.Context, namespace, key string, n int64, ttl time.Duration) (int64, error) {
	v, ok := s.get(namespace, key)
	if !ok {
		return n, s.Set(ctx, namespace, key, []byte(strconv.FormatInt(n, 10)), ttl)
	}
	cur, err := strconv.ParseInt(string(v), 10, 64)
	if err != nil {
		return 0, err
	}
	e := s.entries[namespace+"/"+key]
	e.value = []byte(strconv.FormatInt(cur+n, 10))
	s.entries[namespace+"/"+key] = e
	return cur + n, nil
}

func (s *blockKV) CompareAndSwap(ctx context.Context, namespace, key string, old, value []byte, ttl time.Duration) (bool, error) {
	v, ok := s.get(namespace, key)
	if ok != (old != nil) || !bytes.Equal(v, old) {
		return false, nil
	}
	if value == nil {
		return true, s.Delete(ctx, namespace, key)
	}
	return true, s.Set(ctx, namespace, key, value, ttl)
}

func (s *blockKV) DeleteExpired(context.Context, int) (int64, error) { return 0, nil }

// blockWorld is the graph and account modules of the block synchronization tests, and the network
// of the lists.
type blockWorld struct {
	host      string            // of the local accounts
	uris      map[string]string // by account ID
	clock     *blockClock
	histories []appgraph.BlockHistory
	version   appgraph.BlocksVersion
	seq       int
	deleted   map[string]bool
	// unknown are the remote actors that are not stored; those of unreachable fail to be fetched.
	unknown     map[string]bool
	unreachable map[string]error
	resolved    []string
	// docs are the documents of the lists by URL, and fetched those asked for.
	docs    map[string]string
	fetched []string
	logs    bytes.Buffer
}

func newBlockWorld() *blockWorld {
	return &blockWorld{
		host: blockHost, uris: map[string]string{}, clock: &blockClock{now: time.Unix(1_800_000_000, 0).UTC()}, deleted: map[string]bool{}, unknown: map[string]bool{},
		unreachable: map[string]error{}, docs: map[string]string{},
	}
}

func localURI(name string) string { return "https://" + blockHost + "/ap/actors/" + name }

// idOf returns the ID of the account uri, a UUID made from it.
func (w *blockWorld) idOf(uri string) string {
	h := sha256.Sum256([]byte(uri))
	s := hex.EncodeToString(h[:])
	id := s[:8] + "-" + s[8:12] + "-7" + s[13:16] + "-8" + s[17:20] + "-" + s[20:32]
	w.uris[id] = uri
	return id
}

func (w *blockWorld) uriOf(id string) string { return w.uris[id] }

func (w *blockWorld) next() string {
	w.seq++
	return fmt.Sprintf("%09d", w.seq)
}

// block records a block of blocked by blocker.
func (w *blockWorld) block(blocker, blocked string) {
	id := w.next()
	w.histories = append(w.histories, appgraph.BlockHistory{Block: appgraph.Block{ID: id, BlockerAccountID: w.idOf(blocker), BlockedAccountID: w.idOf(blocked), CreatedAt: w.clock.Now()}})
	w.version.NewestBlocks = id
}

func (w *blockWorld) inForce(blocker, blocked string) *appgraph.BlockHistory {
	blocker, blocked = w.idOf(blocker), w.idOf(blocked)
	for i := range w.histories {
		if h := &w.histories[i]; h.Retraction == nil && h.Block.BlockerAccountID == blocker && h.Block.BlockedAccountID == blocked {
			return h
		}
	}
	return nil
}

func (w *blockWorld) lift(blocker, blocked string) {
	if h := w.inForce(blocker, blocked); h != nil {
		h.Retraction = newOf(h.Retraction)
		h.Retraction.BlockID, h.Retraction.RetractedAt = h.Block.ID, w.clock.Now()
		w.version.NewestRetractions = w.next()
	}
}

func (w *blockWorld) BlocksVersion(context.Context) (appgraph.BlocksVersion, error) {
	return w.version, nil
}

func (w *blockWorld) BlockHistories(_ context.Context, after string, limit int) ([]appgraph.BlockHistory, string, error) {
	start := 0
	if after != "" {
		start = 1 + slices.IndexFunc(w.histories, func(h appgraph.BlockHistory) bool { return h.Block.ID == after })
	}
	end := min(start+limit, len(w.histories))
	next := ""
	if end < len(w.histories) {
		next = w.histories[end-1].Block.ID
	}
	return slices.Clone(w.histories[start:end]), next, nil
}

func (w *blockWorld) AccountRefs(_ context.Context, ids []string) (map[string]appaccount.Ref, error) {
	out := map[string]appaccount.Ref{}
	for _, id := range ids {
		uri := w.uriOf(id)
		if uri == "" {
			continue
		}
		out[id] = appaccount.Ref{URI: uri, Local: strings.HasPrefix(uri, "https://"+w.host+"/"), Deleted: w.deleted[uri]}
	}
	return out, nil
}

// newOf returns a new value of the type that p points to, a domain type that the app layer names
// only in a field.
func newOf[T any](*T) *T { return new(T) }

func (w *blockWorld) actor(uri string) appaccount.Actor {
	id := w.idOf(uri)
	a := appaccount.Actor{Account: appaccount.Account{ID: id, URI: uri, ActorType: "person"}}
	a.Lifecycle.AccountID, a.Lifecycle.State = id, "active"
	if name, ok := strings.CutPrefix(uri, localURI("")); ok {
		a.Local = newOf(a.Local)
		a.Local.AccountID, a.Local.Username = id, name
	} else {
		a.Account.Domain, _, _ = strings.Cut(strings.TrimPrefix(uri, "https://"), "/")
	}
	return a
}

func (w *blockWorld) FindByURIs(_ context.Context, uris []string) (map[string]appaccount.Actor, error) {
	out := map[string]appaccount.Actor{}
	for _, uri := range uris {
		if !w.unknown[uri] {
			out[uri] = w.actor(uri)
		}
	}
	return out, nil
}

func (w *blockWorld) Resolve(_ context.Context, uri string) (appaccount.Actor, error) {
	w.resolved = append(w.resolved, uri)
	if err := w.unreachable[uri]; err != nil {
		return appaccount.Actor{}, fmt.Errorf("actor: %w", err)
	}
	delete(w.unknown, uri)
	return w.actor(uri), nil
}

func (w *blockWorld) ReceiveBlock(_ context.Context, in appgraph.RemoteBlockInput) error {
	blocker, blocked := w.uriOf(in.BlockerAccountID), w.uriOf(in.BlockedAccountID)
	if w.inForce(blocker, blocked) == nil {
		w.block(blocker, blocked)
	}
	return nil
}

func (w *blockWorld) RetractRemoteBlock(_ context.Context, in appgraph.RemoteUnblockInput) error {
	blocker, blocked := w.uriOf(in.BlockerAccountID), w.uriOf(in.BlockedAccountID)
	h := w.inForce(blocker, blocked)
	if h == nil {
		return appgraph.ErrNotFound
	}
	if in.RecordedBefore.IsZero() || h.Block.CreatedAt.Before(in.RecordedBefore) {
		w.lift(blocker, blocked)
	}
	return nil
}

func (w *blockWorld) FetchBlockList(_ context.Context, uri string) ([]byte, error) {
	w.fetched = append(w.fetched, uri)
	doc, ok := w.docs[uri]
	if !ok {
		return nil, appfederation.ErrNotFound
	}
	return []byte(doc), nil
}

func (w *blockWorld) lists() *appfederation.BlockLists {
	return appfederation.NewBlockLists(appfederation.BlockListsDeps{Graph: w, Accounts: w, Clock: w.clock, Host: w.host})
}

// job returns the job of the block synchronization on w.
func (w *blockWorld) job(t *testing.T) func(digest string) queue.Result {
	t.Helper()
	reg := &queue.JobHandlerRegistry{}
	appfederation.NewBlockSync(appfederation.BlockSyncDeps{
		Lists: w.lists(), Blocks: w, Accounts: w, Actors: w, Fetcher: w, KV: &blockKV{clock: w.clock, entries: map[string]blockEntry{}}, Clock: w.clock, Host: blockHost,
		Logger: slog.New(slog.NewTextHandler(&w.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	}).RegisterJobs(reg)
	h, _, ok := reg.Lookup(appfederation.JobSyncBlocks)
	if !ok {
		t.Fatal("no handler for " + appfederation.JobSyncBlocks)
	}
	return func(digest string) queue.Result {
		payload, err := json.Marshal(map[string]string{"url": peerList, "digest": digest})
		if err != nil {
			t.Fatal(err)
		}
		return h(t.Context(), queue.Job{ID: "job", Type: appfederation.JobSyncBlocks, Payload: payload, Attempt: 1})
	}
}

func pair(blocker, blocked string) federation.BlockPair {
	return federation.BlockPair{Actor: federation.IRI(blocker), Object: federation.IRI(blocked)}
}

func digestOfBlocks(pairs ...federation.BlockPair) federation.SetDigest {
	var d federation.SetDigest
	for _, p := range pairs {
		d.Add(p.DigestMember())
	}
	return d
}

// blockListDoc is the document at id of a list ("") or a page (its next), with its digest when it is
// not "", and the raw extra items.
func blockListDoc(t *testing.T, id, digest, first, next string, pairs []federation.BlockPair, extra ...string) string {
	t.Helper()
	items := []json.RawMessage{}
	for _, p := range pairs {
		b, err := json.Marshal(p.Document())
		if err != nil {
			t.Fatal(err)
		}
		items = append(items, b)
	}
	for _, x := range extra {
		items = append(items, json.RawMessage(x))
	}
	doc := map[string]any{"@context": "https://www.w3.org/ns/activitystreams", "id": id, "type": "OrderedCollection"}
	if digest != "" {
		doc["blockSynchronizationDigest"] = digest
	}
	if first != "" {
		doc["first"] = first
	} else {
		doc["orderedItems"] = items
	}
	if next != "" {
		doc["next"] = next
	}
	if strings.Contains(id, "?") {
		doc["type"] = "OrderedCollectionPage"
	}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// servePaged serves pairs at peerList over pages, the first one named by the list.
func (w *blockWorld) servePaged(t *testing.T, pages int, pairs []federation.BlockPair) {
	t.Helper()
	page := func(n int) string { return peerList + "?page=" + strconv.Itoa(n) }
	w.docs[peerList] = blockListDoc(t, peerList, digestOfBlocks(pairs...).String(), page(1), "", nil)
	each := (len(pairs) + pages - 1) / pages
	for n := 1; n <= pages; n++ {
		next := ""
		if n < pages {
			next = page(n + 1)
		}
		w.docs[page(n)] = blockListDoc(t, page(n), "", "", next, pairs[min((n-1)*each, len(pairs)):min(n*each, len(pairs))])
	}
}

// The accounts of the receiving tests: the server a.example has recorded that gone blocks alice and
// that kept does, and lists only the second and a block of bob that is not recorded.
const (
	gone = "https://a.example/users/gone"
	kept = "https://a.example/users/kept"
)

func recordedWorld() *blockWorld {
	w := newBlockWorld()
	w.block(gone, localURI("alice"))
	w.block(kept, localURI("alice"))
	return w
}

func listedBlocks() []federation.BlockPair {
	return []federation.BlockPair{pair(kept, localURI("alice")), pair(kept, localURI("bob"))}
}

// blockRepairs are the lists of a.example and whether the block that they leave out is lifted.
var blockRepairs = []struct {
	name string
	// edit changes the world in which the list is served whole in one document; it returns the
	// digest of the header, "" for the list's.
	edit   func(t *testing.T, w *blockWorld) string
	lifted bool
	// added says that the block that is listed and not recorded is recorded.
	added bool
}{
	{"one document", func(*testing.T, *blockWorld) string { return "" }, true, true},
	{"pages", func(t *testing.T, w *blockWorld) string { w.servePaged(t, 2, listedBlocks()); return "" }, true, true},
	{"as many documents as are read", func(t *testing.T, w *blockWorld) string {
		w.servePaged(t, federation.BlockSyncMaxPages, listedBlocks())
		return ""
	}, true, true},
	// The most items, on the pages of BlockSyncPageSize that this server would list them on.
	{"as many items as are read", func(t *testing.T, w *blockWorld) string {
		return w.serveMany(t, federation.BlockSyncMaxItems, federation.BlockSyncMaxPages)
	}, true, true},

	{"the list is missing", func(_ *testing.T, w *blockWorld) string { delete(w.docs, peerList); return "" }, false, false},
	{"the list is another document", func(_ *testing.T, w *blockWorld) string {
		w.docs[peerList] = `{"id":"` + peerList + `","type":"Person"}`
		return ""
	}, false, false},
	{"a page is missing", func(t *testing.T, w *blockWorld) string {
		w.servePaged(t, 2, listedBlocks())
		delete(w.docs, peerList+"?page=2")
		return ""
	}, false, false},
	{"a page is on another host", func(t *testing.T, w *blockWorld) string {
		const other = "https://elsewhere.example/blocks?page=2"
		w.docs[peerList] = blockListDoc(t, peerList, digestOfBlocks(listedBlocks()...).String(), peerList+"?page=1", "", nil)
		w.docs[peerList+"?page=1"] = blockListDoc(t, peerList+"?page=1", "", "", other, listedBlocks()[:1])
		w.docs[other] = blockListDoc(t, other, "", "", "", listedBlocks()[1:])
		return ""
	}, false, false},
	{"an item is not a block", func(t *testing.T, w *blockWorld) string {
		w.docs[peerList] = blockListDoc(t, peerList, digestOfBlocks(listedBlocks()...).String(), "", "", listedBlocks(), `"https://a.example/blocks/3"`)
		return ""
	}, false, true},
	{"an item is by another server", func(t *testing.T, w *blockWorld) string {
		pairs := append(listedBlocks(), pair("https://b.example/users/1", localURI("alice")))
		w.docs[peerList] = blockListDoc(t, peerList, digestOfBlocks(pairs...).String(), "", "", pairs)
		return ""
	}, false, true},
	{"an item is of another server's account", func(t *testing.T, w *blockWorld) string {
		pairs := append(listedBlocks(), pair(kept, "https://b.example/users/1"))
		w.docs[peerList] = blockListDoc(t, peerList, digestOfBlocks(pairs...).String(), "", "", pairs)
		return ""
	}, false, true},
	{"the digest is not the list's", func(t *testing.T, w *blockWorld) string {
		w.docs[peerList] = blockListDoc(t, peerList, digestOfBlocks(pair(gone, localURI("bob"))).String(), "", "", listedBlocks())
		return digestOfBlocks(listedBlocks()...).String()
	}, false, true},
	{"the list has no digest", func(t *testing.T, w *blockWorld) string {
		w.docs[peerList] = blockListDoc(t, peerList, "", "", "", listedBlocks())
		return digestOfBlocks(listedBlocks()...).String()
	}, false, true},
	{"too many pages", func(t *testing.T, w *blockWorld) string {
		w.servePaged(t, federation.BlockSyncMaxPages+1, listedBlocks())
		return ""
	}, false, false},
	{"too many items", func(t *testing.T, w *blockWorld) string {
		return w.serveMany(t, federation.BlockSyncMaxItems+1, 10)
	}, false, false},
	{"the digest agrees", func(*testing.T, *blockWorld) string {
		return digestOfBlocks(pair(gone, localURI("alice")), pair(kept, localURI("alice"))).String()
	}, false, false},
}

// serveMany serves n blocks, the listed ones and others of known blockers, which are recorded too.
func (w *blockWorld) serveMany(t *testing.T, n, pages int) string {
	t.Helper()
	pairs := listedBlocks()
	for i := len(pairs); i < n; i++ {
		blocker := "https://a.example/users/" + strconv.Itoa(i)
		w.block(blocker, localURI("alice"))
		pairs = append(pairs, pair(blocker, localURI("alice")))
	}
	w.servePaged(t, pages, pairs)
	return digestOfBlocks(pairs...).String()
}

// TestBlockSyncRepairs checks the repairs from a server's list (FEP-070c, ADR-0006 §34): a block that
// is listed and not recorded is recorded, and one that is recorded and not listed is lifted only for
// a list that was read whole, without an item left out, and whose digest is its own. Nothing of the
// list, the header or a digest is logged.
func TestBlockSyncRepairs(t *testing.T) {
	for _, tc := range blockRepairs {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := recordedWorld()
			w.docs[peerList] = blockListDoc(t, peerList, digestOfBlocks(listedBlocks()...).String(), "", "", listedBlocks())
			digest := tc.edit(t, w)
			if digest == "" {
				digest = digestOfBlocks(listedBlocks()...).String()
			}
			w.clock.Advance(federation.BlockSyncGrace + time.Second)
			w.job(t)(digest)
			if got := w.inForce(gone, localURI("alice")) == nil; got != tc.lifted {
				t.Errorf("the block that is not listed is lifted: %v, want %v", got, tc.lifted)
			}
			if w.inForce(kept, localURI("alice")) == nil {
				t.Error("the block that is listed was lifted")
			}
			if tc.added && w.inForce(kept, localURI("bob")) == nil {
				t.Error("the block that is listed was not recorded")
			}
			if tc.name == "the digest agrees" && len(w.fetched) != 0 {
				t.Errorf("fetched %v although the digests agree", w.fetched)
			}
			for _, u := range w.fetched {
				if !strings.HasPrefix(u, "https://a.example/") {
					t.Errorf("fetched %s, a page on another host", u)
				}
			}
			checkNothingLogged(t, w.logs.String(), digest)
		})
	}
}

// checkNothingLogged checks that logs tell neither a digest nor who blocks whom.
func checkNothingLogged(t *testing.T, logs, digest string) {
	t.Helper()
	for _, secret := range []string{digest, "/users/", localURI(""), "Block-Synchronization:"} {
		if strings.Contains(logs, secret) {
			t.Errorf("the logs tell %q: %s", secret, logs)
		}
	}
}

// TestBlockSyncGrace checks the grace period at its limit: a block recorded BlockSyncGrace ago stays,
// and a millisecond later it is lifted.
func TestBlockSyncGrace(t *testing.T) {
	for _, tc := range []struct {
		age    time.Duration
		lifted bool
	}{{0, false}, {federation.BlockSyncGrace - time.Millisecond, false}, {federation.BlockSyncGrace, false}, {federation.BlockSyncGrace + time.Millisecond, true}} {
		w := recordedWorld()
		w.docs[peerList] = blockListDoc(t, peerList, digestOfBlocks(listedBlocks()...).String(), "", "", listedBlocks())
		w.clock.Advance(tc.age)
		w.job(t)(digestOfBlocks(listedBlocks()...).String())
		if got := w.inForce(gone, localURI("alice")) == nil; got != tc.lifted {
			t.Errorf("a block of %v is lifted: %v, want %v", tc.age, got, tc.lifted)
		}
		if w.inForce(kept, localURI("bob")) == nil {
			t.Errorf("the missing block was not recorded at %v", tc.age)
		}
	}
}

// TestBlockSyncThrottle checks that the list of a server is fetched at most once per
// BlockSyncFetchEvery, whatever the first fetch gave.
func TestBlockSyncThrottle(t *testing.T) {
	for _, served := range []bool{true, false} {
		w := recordedWorld()
		digest := digestOfBlocks(listedBlocks()...).String()
		if served {
			w.docs[peerList] = blockListDoc(t, peerList, digest, "", "", listedBlocks())
		}
		run := w.job(t)
		// The digest of another list keeps differing from what is recorded.
		other := digestOfBlocks(pair(gone, localURI("carol"))).String()
		for _, step := range []struct {
			wait time.Duration
			want int
		}{{0, 1}, {0, 1}, {appfederation.BlockSyncFetchEvery - time.Millisecond, 1}, {time.Millisecond, 2}} {
			w.clock.Advance(step.wait)
			run(other)
			if got := len(w.fetched); got != step.want {
				t.Errorf("served %v: after another %v the list was fetched %d times, want %d", served, step.wait, got, step.want)
			}
		}
	}
}

// TestBlockSyncUnknownBlockers checks the blockers that are not stored: each is fetched, at most
// BlockSyncMaxActorFetches in a job, and one that cannot be fetched is skipped.
func TestBlockSyncUnknownBlockers(t *testing.T) {
	w := newBlockWorld()
	var pairs []federation.BlockPair
	for i := range appfederation.BlockSyncMaxActorFetches + 20 {
		uri := "https://a.example/users/" + strconv.Itoa(i)
		w.unknown[uri] = true
		pairs = append(pairs, pair(uri, localURI("alice")))
	}
	failures := []error{
		appfederation.ErrFetchNotFound, appfederation.ErrFetchGone, appfederation.ErrFetchFailed, appfederation.ErrFetchUnavailable, appfederation.ErrFetchRefused,
	}
	for i, err := range failures {
		w.unreachable["https://a.example/users/"+strconv.Itoa(i)] = err
	}
	digest := digestOfBlocks(pairs...).String()
	w.docs[peerList] = blockListDoc(t, peerList, digest, "", "", pairs)
	run := w.job(t)
	recorded := func() (n int) {
		for _, p := range pairs {
			if w.inForce(string(p.Actor), string(p.Object)) != nil {
				n++
			}
		}
		return n
	}
	run(digest)
	if got, resolved := recorded(), len(w.resolved); resolved != appfederation.BlockSyncMaxActorFetches || got < resolved-len(failures) || got > resolved {
		t.Errorf("the first job fetched %d actors and recorded %d blocks, want %d fetched", resolved, got, appfederation.BlockSyncMaxActorFetches)
	}
	w.clock.Advance(appfederation.BlockSyncFetchEvery)
	run(digest)
	if got, want := recorded(), len(pairs)-len(failures); got != want {
		t.Errorf("%d blocks recorded after two jobs, want %d, all but those of the actors that cannot be fetched", got, want)
	}
}

// TestBlockSyncReadsAPagedList checks that a list that this server pages, over the most blocks of one
// document, is read whole by the receiving side: it adds every block and lifts the one left out.
func TestBlockSyncReadsAPagedList(t *testing.T) {
	const n = federation.BlockSyncMaxDocument + 1
	// The sender is the list of a.example, whose accounts are local to it.
	sender, receiver := newBlockWorld(), newBlockWorld()
	receiver.block(gone, localURI("alice"))
	var pairs []federation.BlockPair
	for i := range n {
		p := pair("https://a.example/users/"+strconv.Itoa(i%100), localURI(strconv.Itoa(i)))
		sender.block(string(p.Actor), string(p.Object))
		pairs = append(pairs, p)
	}
	sender.host = "a.example"
	l := sender.lists()
	whole, err := l.List(t.Context(), "https://"+blockHost, false, "")
	if err != nil || !whole.Paged {
		t.Fatalf("List = paged %v, %v; want pages", whole.Paged, err)
	}
	pageURL := func(after string) string { return peerList + "?page=true&after=" + url.QueryEscape(after) }
	receiver.docs[peerList] = blockListDoc(t, peerList, whole.Digest.String(), pageURL(""), "", nil)
	after := ""
	for range n {
		page, err := l.List(t.Context(), "https://"+blockHost, true, after)
		if err != nil {
			t.Fatal(err)
		}
		next := ""
		if page.Next != "" {
			next = pageURL(page.Next)
		}
		receiver.docs[pageURL(after)] = blockListDoc(t, pageURL(after), "", "", next, page.Items)
		if after = page.Next; after == "" {
			break
		}
	}
	receiver.clock.Advance(federation.BlockSyncGrace + time.Second)
	receiver.job(t)(whole.Digest.String())
	if receiver.inForce(gone, localURI("alice")) != nil {
		t.Error("the block that is not listed stays")
	}
	inForce := map[federation.BlockPair]bool{}
	for _, h := range receiver.histories {
		if h.Retraction == nil {
			inForce[pair(receiver.uriOf(h.Block.BlockerAccountID), receiver.uriOf(h.Block.BlockedAccountID))] = true
		}
	}
	for _, p := range pairs {
		if !inForce[p] {
			t.Fatalf("the listed block %v was not recorded; %d of %d were", p, len(inForce), n)
		}
	}
}

// syncOf returns the header of a delivery to inbox.
func syncOf(t *testing.T, l *appfederation.BlockLists, inbox string) (federation.BlockSynchronization, bool) {
	t.Helper()
	v, err := l.Synchronization(t.Context(), federation.IRI(inbox))
	if err != nil {
		t.Fatalf("Synchronization(%s): %v", inbox, err)
	}
	if v == "" {
		return federation.BlockSynchronization{}, false
	}
	s, err := federation.ParseBlockSynchronization(v, appfederation.CanonicalHost)
	if err != nil {
		t.Fatalf("the header %q: %v", v, err)
	}
	return s, true
}

// TestBlockListsHeader checks the header that each server gets, told apart by scheme, host, and port:
// the digest of the blocks in force that local accounts made of its accounts, the digest of none once
// they are lifted, and no header for a server never blocked. A block that is made or lifted shows
// in the next header.
func TestBlockListsHeader(t *testing.T) {
	w := newBlockWorld()
	l := w.lists()
	check := func(when, inbox string, want ...federation.BlockPair) {
		t.Helper()
		s, ok := syncOf(t, l, inbox)
		if !ok || s.Digest != digestOfBlocks(want...) || s.URL != federation.IRI(appfederation.BlockSyncURI(blockHost)) {
			t.Errorf("%s: the header for %s = %+v (%v), want the digest of %v", when, inbox, s, ok, want)
		}
	}
	none := func(when, inbox string) {
		t.Helper()
		if s, ok := syncOf(t, l, inbox); ok {
			t.Errorf("%s: the header for %s = %+v, want none", when, inbox, s)
		}
	}
	alice, bob := localURI("alice"), localURI("bob")
	none("at first", "https://a.example/inbox")
	w.block(alice, "https://a.example/users/1")
	check("after a block", "https://a.example/inbox", pair(alice, "https://a.example/users/1"))
	w.block(bob, "https://a.example/users/1")
	w.block(alice, "https://a.example:8443/users/2")
	w.block(alice, bob)
	w.block("https://c.example/users/3", alice) // a received block is not of this server's accounts
	check("after another", "https://a.example/users/1/inbox", pair(alice, "https://a.example/users/1"), pair(bob, "https://a.example/users/1"))
	check("on another port", "https://a.example:8443/inbox", pair(alice, "https://a.example:8443/users/2"))
	none("a server that blocks", "https://c.example/inbox")
	none("another scheme", "http://a.example/inbox")
	w.lift(alice, "https://a.example/users/1")
	check("after an unblock", "https://a.example/inbox", pair(bob, "https://a.example/users/1"))
	w.lift(bob, "https://a.example/users/1")
	check("after the last unblock", "https://a.example/inbox")

	// The blocks of a deleted account are not listed.
	w.block(alice, "https://a.example/users/1")
	w.block(bob, "https://a.example/users/1")
	w.deleted[bob] = true
	l = w.lists()
	check("after bob was deleted", "https://a.example/inbox", pair(alice, "https://a.example/users/1"))
}

// TestBlockListsList checks that List gives each server the blocks of its own accounts alone, with
// the digest of the header.
func TestBlockListsList(t *testing.T) {
	w := newBlockWorld()
	alice := localURI("alice")
	for _, blocked := range []string{"https://a.example/users/2", "https://a.example/users/1", "https://b.example/users/1", "https://a.example.b.example/users/1"} {
		w.block(alice, blocked)
	}
	w.block(localURI("bob"), alice)
	w.block("https://a.example/users/9", alice)
	l := w.lists()
	for origin, want := range map[string][]federation.BlockPair{
		"https://a.example": {pair(alice, "https://a.example/users/1"), pair(alice, "https://a.example/users/2")},
		"https://b.example": {pair(alice, "https://b.example/users/1")},
		"http://a.example":  nil, "https://a.example:8443": nil, "https://c.example": nil,
	} {
		got, err := l.List(t.Context(), origin, false, "")
		if err != nil {
			t.Fatalf("List(%s) = %v", origin, err)
		}
		slices.SortFunc(got.Items, federation.BlockPair.Compare)
		if got.Paged || got.Total != len(want) || got.Digest != digestOfBlocks(want...) || !slices.Equal(got.Items, want) {
			t.Errorf("List(%s) = %+v, want %v", origin, got, want)
		}
	}
}

// TestBlockListsPages checks a list over each limit of one document: its pages are ordered by actor
// and object, have every block once, and give a block of no other server; a cursor that is not of
// a block of the server fails.
func TestBlockListsPages(t *testing.T) {
	for _, tc := range []struct {
		name  string
		n, id int // blocks, and the length that their ids are filled to
		paged bool
	}{
		{"the most in one document", federation.BlockSyncMaxDocument, 0, false},
		{"one block more", federation.BlockSyncMaxDocument + 1, 0, true},
		{"fewer long ids", 1500, 1000, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := newBlockWorld()
			var want []federation.BlockPair
			for i := range tc.n {
				blocker := localURI([]string{"alice", "bob"}[i%2])
				uri := fmt.Sprintf("https://a.example/users/%d", (i*7919)%tc.n)
				uri += "-" + strings.Repeat("x", max(0, tc.id-len(uri)))
				w.block(blocker, uri)
				want = append(want, pair(blocker, uri))
			}
			w.block(localURI("alice"), "https://b.example/users/1")
			slices.SortFunc(want, federation.BlockPair.Compare)
			l := w.lists()
			whole, err := l.List(t.Context(), "https://a.example", false, "")
			if err != nil || whole.Paged != tc.paged || whole.Total != tc.n || whole.Digest != digestOfBlocks(want...) {
				t.Fatalf("List = paged %v, %d blocks, %v; want paged %v, %d", whole.Paged, whole.Total, err, tc.paged, tc.n)
			}
			if !tc.paged {
				if len(whole.Items) != tc.n {
					t.Errorf("the document has %d blocks, want %d", len(whole.Items), tc.n)
				}
				return
			}
			if len(whole.Items) != 0 {
				t.Errorf("the paged list itself has %d blocks, want none", len(whole.Items))
			}
			var got []federation.BlockPair
			after := ""
			for range tc.n {
				page, err := l.List(t.Context(), "https://a.example", true, after)
				if err != nil {
					t.Fatalf("List(after %q) = %v", after, err)
				}
				if len(page.Items) > federation.BlockSyncPageSize || page.Digest != whole.Digest {
					t.Fatalf("a page has %d blocks and the digest %s", len(page.Items), page.Digest)
				}
				got = append(got, page.Items...)
				if after == "" {
					if _, err := l.List(t.Context(), "https://b.example", true, page.Next); !errors.Is(err, appfederation.ErrNotFound) {
						t.Errorf("List of another server after a cursor of this one = %v, want ErrNotFound", err)
					}
				}
				if after = page.Next; after == "" {
					break
				}
			}
			if after != "" || !slices.Equal(got, want) {
				t.Errorf("the pages have %d blocks, want the %d in order", len(got), len(want))
			}
			if _, err := l.List(t.Context(), "https://a.example", true, "unknown"); !errors.Is(err, appfederation.ErrNotFound) {
				t.Errorf("List after an unknown cursor = %v, want ErrNotFound", err)
			}
		})
	}
}
