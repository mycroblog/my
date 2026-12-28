// SPDX-License-Identifier: AGPL-3.0-only

package federation_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	appcontent "github.com/mycroblog/my/internal/app/content"
	appfederation "github.com/mycroblog/my/internal/app/federation"
	"github.com/mycroblog/my/pkg/testkit"
)

const cachedID = "0192f3b0-0000-7000-8000-000000000500"

var (
	anonymous     = appfederation.Requester{}
	aFollower     = appfederation.Requester{Domain: "follower.example", AccountID: followerID}
	aMentioned    = appfederation.Requester{Domain: "mentioned.example", AccountID: mentionedID}
	aBlocked      = appfederation.Requester{Domain: "follower.example", AccountID: blockedID}
	aStranger     = appfederation.Requester{Domain: "stranger.example"}
	errParts      = errors.New("the database is down")
	cachedVisible = []appcontent.Visibility{appcontent.VisibilityPublic, appcontent.VisibilityUnlisted}
)

// cacheWorld is an objWorld that counts what Objects reads, and can hold or fail the builds of
// documents: Parts runs once for each.
type cacheWorld struct {
	*objWorld
	clock                        *testkit.Clock
	builds, reads, restrictReads atomic.Int64
	// hold, when set, keeps every build open until it is closed or the context of the build ends.
	hold chan struct{}
	// err, when set, is the end of every build.
	err error
}

func newCacheWorld() *cacheWorld {
	return &cacheWorld{objWorld: newObjWorld(), clock: testkit.NewClock(objNow)}
}

func (w *cacheWorld) ObjectStatus(ctx context.Context, id string) (appcontent.Status, appcontent.Revision, bool, error) {
	w.reads.Add(1)
	return w.objWorld.ObjectStatus(ctx, id)
}

func (w *cacheWorld) AuthorRestrictions(ctx context.Context, id string) (appcontent.AuthorRestrictions, error) {
	w.restrictReads.Add(1)
	return w.objWorld.AuthorRestrictions(ctx, id)
}

func (w *cacheWorld) Parts(ctx context.Context, rev appcontent.Revision) (appcontent.RevisionParts, error) {
	w.builds.Add(1)
	if w.hold != nil {
		select {
		case <-w.hold:
		case <-ctx.Done():
			return appcontent.RevisionParts{}, ctx.Err()
		}
	}
	if w.err != nil {
		return appcontent.RevisionParts{}, w.err
	}
	return w.objWorld.Parts(ctx, rev)
}

// objects returns Objects on w that keep documents, asking graph for the blocks.
func (w *cacheWorld) objects(graph appfederation.ObjectGraph) *appfederation.Objects {
	return appfederation.NewObjects(appfederation.ObjectsDeps{
		Statuses: w, Accounts: w, Graph: graph, Timeline: w, Reader: w, Boosts: w, Domains: w, Host: objHost, Clock: w.clock,
	})
}

// checkBuilds fails t unless want documents were built since the start of the test.
func (w *cacheWorld) checkBuilds(t *testing.T, when string, want int64) {
	t.Helper()
	if got := w.builds.Load(); got != want {
		t.Errorf("%s: %d documents built, want %d", when, got, want)
	}
}

// blockGraph is a cacheWorld that also tells only the blocks between two accounts.
type blockGraph struct{ *cacheWorld }

func (g blockGraph) BlocksEitherWay(_ context.Context, accountID, otherID string) (blocking, blockedBy bool, err error) {
	return g.blocks[[2]string{accountID, otherID}], g.blocks[[2]string{otherID, accountID}], nil
}

type getObject func(context.Context, appfederation.Requester, string) (appfederation.Object, error)

// gets are the two GETs of a status, by the type of the object they serve.
func gets(o *appfederation.Objects) map[string]getObject {
	return map[string]getObject{"Note": o.Status, "Create": o.StatusActivity}
}

// mustGet returns the document that get serves to req.
func mustGet(t *testing.T, get getObject, req appfederation.Requester, id string) appfederation.Object {
	t.Helper()
	obj, err := get(t.Context(), req, id)
	if err != nil || obj.Gone {
		t.Fatalf("GET %s as %+v = %+v, %v; want the document", id, req, obj, err)
	}
	return obj
}

func checkNotFound(t *testing.T, when string, get getObject, req appfederation.Requester, id string) {
	t.Helper()
	if obj, err := get(t.Context(), req, id); !errors.Is(err, appfederation.ErrNotFound) {
		t.Errorf("%s: GET as %+v = %s, %v; want ErrNotFound", when, req, obj.Document, err)
	}
}

// answer is the end of one request that ask started.
type answer struct {
	obj appfederation.Object
	err error
}

// ask sends n requests at once and returns the channel of their answers.
func ask(ctx context.Context, get getObject, n int) <-chan answer {
	out := make(chan answer, n)
	for i := range n {
		req := []appfederation.Requester{anonymous, aFollower, aStranger}[i%3]
		go func() {
			obj, err := get(ctx, req, cachedID)
			out <- answer{obj, err}
		}()
	}
	return out
}

// TestConcurrentRequestsBuildOneDocument checks that the requests that arrive while the document of
// a public post is being built wait for that build and share it, each after its own access checks.
func TestConcurrentRequestsBuildOneDocument(t *testing.T) {
	for _, name := range []string{"Note", "Create"} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				const n = 24
				w := newCacheWorld()
				w.post(cachedID, appcontent.VisibilityPublic)
				w.hold = make(chan struct{})
				get := gets(w.objects(w))[name]
				answers := ask(t.Context(), get, n)
				synctest.Wait()
				w.checkBuilds(t, "while they wait", 1)
				if len(answers) != 0 {
					t.Errorf("%d requests were answered before the document was built", len(answers))
				}
				close(w.hold)
				var first []byte
				for range n {
					a := <-answers
					if a.err != nil || !a.obj.Public {
						t.Fatalf("answer = %+v, %v", a.obj, a.err)
					}
					if first == nil {
						first = a.obj.Document
					}
					if !bytes.Equal(a.obj.Document, first) {
						t.Errorf("documents differ:\n%s\n%s", a.obj.Document, first)
					}
				}
				if doc := decodeDoc(t, first); doc["type"] != name {
					t.Errorf("type = %v, want %s", doc["type"], name)
				}
				mustGet(t, get, anonymous, cachedID)
				w.checkBuilds(t, "after them", 1)
				if r, a := w.reads.Load(), w.restrictReads.Load(); r < n+1 || a < n+1 {
					t.Errorf("%d reads of the status and %d of the restrictions for %d requests, want one of each for every request", r, a, n+1)
				}
			})
		})
	}
}

// TestCancelledRequestFailsNoOther checks that a client that goes away while the document is built,
// also the one whose request started the build, takes the document from nobody else.
func TestCancelledRequestFailsNoOther(t *testing.T) {
	for _, starter := range []bool{true, false} {
		t.Run(fmt.Sprintf("starter=%t", starter), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				w := newCacheWorld()
				w.post(cachedID, appcontent.VisibilityPublic)
				w.hold = make(chan struct{})
				o := w.objects(w)
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				firstCtx, secondCtx := t.Context(), ctx
				if starter {
					firstCtx, secondCtx = ctx, t.Context()
				}
				first := ask(firstCtx, o.Status, 1)
				synctest.Wait()
				second := ask(secondCtx, o.Status, 3)
				synctest.Wait()
				cancel()
				synctest.Wait()
				close(w.hold)
				check := func(answers <-chan answer, n int, cancelled bool) {
					t.Helper()
					for range n {
						if a := <-answers; a.err != nil && (!cancelled || !errors.Is(a.err, context.Canceled)) {
							t.Errorf("cancelled=%t: %v", cancelled, a.err)
						}
					}
				}
				check(first, 1, starter)
				check(second, 3, !starter)
				mustGet(t, o.Status, anonymous, cachedID)
				w.checkBuilds(t, "in all", 1)
			})
		})
	}
}

// TestCachedDocumentIsRefusedToBlockedSigner checks that a block in either direction, also one made
// after the document was cached, hides it from that signer, whichever way the graph tells blocks.
func TestCachedDocumentIsRefusedToBlockedSigner(t *testing.T) {
	for name, graph := range map[string]func(*cacheWorld) appfederation.ObjectGraph{
		"Relationship":    func(w *cacheWorld) appfederation.ObjectGraph { return w },
		"BlocksEitherWay": func(w *cacheWorld) appfederation.ObjectGraph { return blockGraph{w} },
	} {
		for _, v := range cachedVisible {
			t.Run(name+"/"+string(v), func(t *testing.T) {
				w := newCacheWorld()
				w.post(cachedID, v)
				o := w.objects(graph(w))
				for _, get := range gets(o) {
					mustGet(t, get, anonymous, cachedID)
					mustGet(t, get, aFollower, cachedID)
					mustGet(t, get, aMentioned, cachedID)
					checkNotFound(t, "blocked before", get, aBlocked, cachedID)
				}
				w.blocks[[2]string{authorID, followerID}] = true
				w.blocks[[2]string{mentionedID, authorID}] = true
				for _, get := range gets(o) {
					checkNotFound(t, "blocked by the author since", get, aFollower, cachedID)
					checkNotFound(t, "blocks the author since", get, aMentioned, cachedID)
					mustGet(t, get, aStranger, cachedID)
				}
				w.checkBuilds(t, "the Note and the Create", 2)
			})
		}
	}
}

// TestNarrowPostsAreNotCached checks that a followers, direct, or local post is built for every
// request that may see it, and served to no other.
func TestNarrowPostsAreNotCached(t *testing.T) {
	for v, tc := range map[appcontent.Visibility]struct {
		visible appfederation.Requester
		hidden  []appfederation.Requester
	}{
		appcontent.VisibilityPrivate: {aFollower, []appfederation.Requester{anonymous, aStranger, aBlocked}},
		appcontent.VisibilityLocal:   {aFollower, []appfederation.Requester{anonymous, aStranger, aBlocked, aMentioned}},
		appcontent.VisibilityDirect:  {aMentioned, []appfederation.Requester{anonymous, aStranger, aBlocked, aFollower}},
	} {
		t.Run(string(v), func(t *testing.T) {
			w := newCacheWorld()
			w.post(cachedID, v)
			var want int64
			for _, get := range gets(w.objects(w)) {
				for range 3 {
					if obj := mustGet(t, get, tc.visible, cachedID); obj.Public {
						t.Error("the document is Public")
					}
					want++
					w.checkBuilds(t, "a request that may see it", want)
				}
				for _, req := range tc.hidden {
					checkNotFound(t, "after one that may see it", get, req, cachedID)
				}
				w.checkBuilds(t, "requests that may not see it", want)
			}
		})
	}
}

// TestRestrictedAuthorLeavesTheCache checks that a visibility ceiling on the author hides a cached
// public post at once, and that the document made for the followers does not outlive the ceiling.
func TestRestrictedAuthorLeavesTheCache(t *testing.T) {
	followers := []string{"https://" + objHost + "/ap/actors/" + authorID + "/followers"}
	for _, v := range cachedVisible {
		t.Run(string(v), func(t *testing.T) {
			w := newCacheWorld()
			w.post(cachedID, v)
			for name, get := range gets(w.objects(w)) {
				w.ceiling = false
				before := mustGet(t, get, anonymous, cachedID)
				w.ceiling = true
				checkNotFound(t, name+" under a ceiling", get, anonymous, cachedID)
				checkNotFound(t, name+" under a ceiling", get, aStranger, cachedID)
				obj := mustGet(t, get, aFollower, cachedID)
				if to := strs(decodeDoc(t, obj.Document)["to"]); obj.Public || !slices.Equal(to, followers) {
					t.Errorf("%s for a follower under a ceiling: Public = %t, to = %v; want the followers only", name, obj.Public, to)
				}
				w.ceiling = false
				if after := mustGet(t, get, anonymous, cachedID); !after.Public || !bytes.Equal(after.Document, before.Document) {
					t.Errorf("%s once the ceiling is gone = %s, want %s", name, after.Document, before.Document)
				}
			}
		})
	}
}

// TestDeletedPostLeavesTheCache checks that a deletion shows at once.
func TestDeletedPostLeavesTheCache(t *testing.T) {
	for _, v := range cachedVisible {
		t.Run(string(v), func(t *testing.T) {
			w := newCacheWorld()
			w.post(cachedID, v)
			o := w.objects(w)
			for _, get := range gets(o) {
				mustGet(t, get, anonymous, cachedID)
			}
			w.deleted[cachedID] = true
			for name, get := range gets(o) {
				obj, err := get(t.Context(), anonymous, cachedID)
				if err != nil || !obj.Gone {
					t.Fatalf("the deleted %s = %+v, %v; want Gone", name, obj, err)
				}
				if doc := decodeDoc(t, obj.Document); doc["type"] != "Tombstone" {
					t.Errorf("the deleted %s = %v, want a Tombstone", name, doc)
				}
				checkNotFound(t, "deleted "+name, get, aBlocked, cachedID)
			}
		})
	}
}

// edit gives the post a second revision, of objNow.
func (w *cacheWorld) edit(id string) {
	rev := w.revs[id]
	rev.ID, rev.Seq, rev.RevisedAt = id+"-r2", 2, objNow
	w.revs[id] = rev
}

const editedAt = "2026-10-17T12:00:00Z"

// TestEditShowsAtOnce checks that a new revision is served with no wait.
func TestEditShowsAtOnce(t *testing.T) {
	w := newCacheWorld()
	w.post(cachedID, appcontent.VisibilityPublic)
	o := w.objects(w)
	if doc := decodeDoc(t, mustGet(t, o.Status, anonymous, cachedID).Document); doc["updated"] != nil {
		t.Errorf("updated before the edit = %v", doc["updated"])
	}
	mustGet(t, o.StatusActivity, anonymous, cachedID)
	w.edit(cachedID)
	for range 2 {
		if doc := decodeDoc(t, mustGet(t, o.Status, anonymous, cachedID).Document); doc["updated"] != editedAt {
			t.Errorf("updated of the Note = %v, want %s", doc["updated"], editedAt)
		}
		create := decodeDoc(t, mustGet(t, o.StatusActivity, anonymous, cachedID).Document)
		if got := create["object"].(map[string]any)["updated"]; got != editedAt {
			t.Errorf("updated of the Create's Note = %v, want %s", got, editedAt)
		}
	}
	w.checkBuilds(t, "two documents of two revisions", 4)
}

// TestEditDuringABuild checks that a request after an edit does not get the document of the earlier
// revision that is still being built.
func TestEditDuringABuild(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := newCacheWorld()
		w.post(cachedID, appcontent.VisibilityPublic)
		w.hold = make(chan struct{})
		o := w.objects(w)
		before := ask(t.Context(), o.Status, 1)
		synctest.Wait()
		w.edit(cachedID)
		after := ask(t.Context(), o.Status, 1)
		synctest.Wait()
		close(w.hold)
		if a := <-before; a.err != nil {
			t.Errorf("the request before the edit: %v", a.err)
		}
		a := <-after
		if a.err != nil {
			t.Fatal(a.err)
		}
		for _, b := range [][]byte{a.obj.Document, mustGet(t, o.Status, anonymous, cachedID).Document} {
			if doc := decodeDoc(t, b); doc["updated"] != editedAt {
				t.Errorf("updated after the edit = %v, want %s", doc["updated"], editedAt)
			}
		}
	})
}

// TestCachedDocumentExpires checks that a change that makes no new revision, here of the IRI of a
// mentioned account, shows once the document is DocumentCacheTTL old, however often it is asked for.
func TestCachedDocumentExpires(t *testing.T) {
	if appfederation.DocumentCacheTTL > time.Minute {
		t.Errorf("DocumentCacheTTL = %s, want at most the 60 s of ADR-0018 §5", appfederation.DocumentCacheTTL)
	}
	const moved = "https://mentioned.example/users/moved"
	for _, name := range []string{"Note", "Create"} {
		t.Run(name, func(t *testing.T) {
			w := newCacheWorld()
			w.post(cachedID, appcontent.VisibilityPublic)
			get := gets(w.objects(w))[name]
			first := mustGet(t, get, anonymous, cachedID)
			w.actors[mentionedID] = actorOn(mentionedID, moved, "mentioned.example")
			w.clock.Advance(appfederation.DocumentCacheTTL / 2)
			mustGet(t, get, anonymous, cachedID)
			w.clock.Advance(appfederation.DocumentCacheTTL/2 - time.Millisecond)
			if obj := mustGet(t, get, anonymous, cachedID); !bytes.Equal(obj.Document, first.Document) {
				t.Errorf("before the TTL = %s, want %s", obj.Document, first.Document)
			}
			w.checkBuilds(t, "before the TTL", 1)
			w.clock.Advance(time.Millisecond)
			if cc := strs(decodeDoc(t, mustGet(t, get, anonymous, cachedID).Document)["cc"]); !slices.Contains(cc, moved) {
				t.Errorf("cc at the TTL = %v, want %s in it", cc, moved)
			}
			w.checkBuilds(t, "at the TTL", 2)
		})
	}
}

// TestCachedNoteAndCreateAreApart checks that neither document of a post is served for the other.
func TestCachedNoteAndCreateAreApart(t *testing.T) {
	for _, order := range [][]string{{"Note", "Create"}, {"Create", "Note"}} {
		t.Run(order[0]+" first", func(t *testing.T) {
			w := newCacheWorld()
			w.post(cachedID, appcontent.VisibilityPublic)
			get := gets(w.objects(w))
			for _, name := range slices.Concat(order, order) {
				if doc := decodeDoc(t, mustGet(t, get[name], anonymous, cachedID).Document); doc["type"] != name {
					t.Errorf("type = %v, want %s", doc["type"], name)
				}
			}
			w.checkBuilds(t, "both, twice", 2)
		})
	}
}

// TestFailedBuildIsNotKept checks that the error of a build reaches the requests that waited for it
// and no later one.
func TestFailedBuildIsNotKept(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const n = 3
		w := newCacheWorld()
		w.post(cachedID, appcontent.VisibilityPublic)
		w.hold, w.err = make(chan struct{}), errParts
		o := w.objects(w)
		answers := ask(t.Context(), o.Status, n)
		synctest.Wait()
		close(w.hold)
		for range n {
			if a := <-answers; !errors.Is(a.err, errParts) {
				t.Errorf("err = %v, want %v", a.err, errParts)
			}
		}
		w.err = nil
		mustGet(t, o.Status, anonymous, cachedID)
	})
}

// TestDocumentCacheIsBounded checks that the cache keeps DocumentCacheEntries documents and lets the
// least recently used go first.
func TestDocumentCacheIsBounded(t *testing.T) {
	w := newCacheWorld()
	o := w.objects(w)
	id := func(i int) string { return fmt.Sprintf("0192f3b0-0000-7000-8000-%012d", 600000+i) }
	const n = appfederation.DocumentCacheEntries
	for i := range n + 1 {
		w.post(id(i), appcontent.VisibilityPublic)
	}
	for i := range n {
		mustGet(t, o.Status, anonymous, id(i))
	}
	mustGet(t, o.Status, anonymous, id(0)) // the second is now the least recently used
	w.checkBuilds(t, "a full cache", n)
	mustGet(t, o.Status, anonymous, id(n))
	for _, i := range []int{0, 2, n - 1, n} {
		mustGet(t, o.Status, anonymous, id(i))
	}
	w.checkBuilds(t, "one more", n+1)
	mustGet(t, o.Status, anonymous, id(1))
	w.checkBuilds(t, "the one that went", n+2)
}
