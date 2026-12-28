// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	appcontent "github.com/mycroblog/my/internal/app/content"
	appfederation "github.com/mycroblog/my/internal/app/federation"
	domcontent "github.com/mycroblog/my/internal/domain/content"
	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit"
)

// The most queries that a signed GET of a public post may make while its document is cached: those
// that decide who asks and whether they may see it. A reply takes one more.
const (
	maxCachedObjectQueries = 12
	maxCachedReplyQueries  = maxCachedObjectQueries + 1
)

// signedObjectGet GETs a path of this server as an ActivityPub document, signed by signer.
func (e *syncEnv) signedObjectGet(t *testing.T, signer remoteActor, path string) *httptest.ResponseRecorder {
	t.Helper()
	return e.serve(t, signer, http.MethodGet, path, http.Header{"Accept": {"application/activity+json"}}, nil, appfederation.SignOptions{
		Scheme: appfederation.SchemeCavage, Algorithm: appfederation.AlgRSAPKCS1SHA256, Components: []string{"(request-target)", "host", "date"},
	})
}

// objectGet GETs a path of this server as an ActivityPub document, unsigned.
func (c *statusesClient) objectGet(path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "https://example.test"+path, nil)
	req.Header.Set("Accept", "application/activity+json")
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	return rec
}

// publicPost posts as user, in reply to a status or to none ("").
func (c *statusesClient) publicPost(t *testing.T, user, text, inReplyTo string) appcontent.Status {
	t.Helper()
	p, err := c.app.Content.Create(t.Context(), appcontent.CreateInput{
		AuthorAccountID: c.ids[user], TextInput: appcontent.TextInput{Text: text}, Visibility: domcontent.VisibilityPublic, InReplyToID: inReplyTo,
	})
	if err != nil {
		t.Fatalf("Create as %s: %v", user, err)
	}
	return p.Status
}

// TestCachedObjectQueries counts the database round trips of a signed GET of a public post whose
// document is cached. Every query is one round trip (one call in pg_stat_statements).
func TestCachedObjectQueries(t *testing.T) {
	t.Parallel()
	tracer := testkit.NewTracer()
	e := &syncEnv{
		net:   &syncNet{relayNet: &relayNet{docs: map[string][]byte{}}, refuse: map[string]bool{}, moved: map[string]string{}},
		clock: testkit.NewClock(time.Now().UTC().Truncate(time.Millisecond)),
	}
	clock := newHeldClock(e.clock)
	e.statusesClient = newStatusesClientWith(t, nil, platform.AppOptions{HTTPClient: e.net, Clock: clock, Tracer: tracer}, "alice", "bob")
	carol := e.remote(t, "https://remote.example/users/carol")
	post := e.publicPost(t, "alice", "hello", "")
	reply := e.publicPost(t, "bob", "hello alice", post.ID)
	for _, tc := range []struct {
		name string
		id   string
		most int
	}{{"a post", post.ID, maxCachedObjectQueries}, {"a reply", reply.ID, maxCachedReplyQueries}} {
		for _, suffix := range []string{"", "/activity"} {
			get := func() {
				if rec := e.signedObjectGet(t, carol, "/ap/objects/"+tc.id+suffix); rec.Code != http.StatusOK {
					t.Fatalf("GET %s%s = %d %s", tc.name, suffix, rec.Code, rec.Body)
				}
			}
			built := queriesIn(tracer, serverTraces(tracer, get), 0)
			cached := requestQueries(tracer, clock, get)
			t.Logf("a signed GET of %s%s: %d queries, %d with the document cached", tc.name, suffix, built, cached)
			if cached == 0 || cached > tc.most {
				t.Errorf("a signed GET of %s%s makes %d queries with the document cached, want 1 to %d", tc.name, suffix, cached, tc.most)
			}
			if built <= cached {
				t.Errorf("a signed GET of %s%s that builds the document makes %d queries, want more than the %d of a cached one", tc.name, suffix, built, cached)
			}
		}
	}
}

// TestCachedObjectFollowsThePost checks on the App, with the clock standing still, that a block, an
// edit, and a deletion decide the answer of a post whose document is cached.
func TestCachedObjectFollowsThePost(t *testing.T) {
	t.Parallel()
	syncOnBothDialects(t, nil, func(t *testing.T, e *syncEnv) {
		ctx := t.Context()
		carol := e.remote(t, "https://remote.example/users/carol")
		dave := e.remote(t, "https://other.example/users/dave")
		post := e.publicPost(t, "alice", "the first text", "")
		paths := []string{"/ap/objects/" + post.ID, "/ap/objects/" + post.ID + "/activity"}
		check := func(when string, rec *httptest.ResponseRecorder, code int, text string) {
			t.Helper()
			if rec.Code != code || !strings.Contains(rec.Body.String(), text) {
				t.Errorf("%s = %d %s, want %d with %q", when, rec.Code, rec.Body, code, text)
			}
		}
		for _, path := range paths {
			check("GET "+path, e.objectGet(path), http.StatusOK, "the first text")
			check("carol's GET "+path, e.signedObjectGet(t, carol, path), http.StatusOK, "the first text")
		}

		if _, err := e.app.Graph.Block(ctx, e.ids["alice"], e.accountID(t, carol)); err != nil {
			t.Fatal(err)
		}
		for _, path := range paths {
			check("the blocked carol's GET "+path, e.signedObjectGet(t, carol, path), http.StatusNotFound, "")
			check("dave's GET "+path, e.signedObjectGet(t, dave, path), http.StatusOK, "the first text")
		}

		if _, err := e.app.Content.Edit(ctx, appcontent.EditInput{
			AccountID: e.ids["alice"], StatusID: post.ID, TextInput: appcontent.TextInput{Text: "the second text"},
		}); err != nil {
			t.Fatal(err)
		}
		for _, path := range paths {
			check("after the edit, GET "+path, e.objectGet(path), http.StatusOK, "the second text")
			check("after the edit, carol's GET "+path, e.signedObjectGet(t, carol, path), http.StatusNotFound, "")
		}

		if _, err := e.app.Content.Delete(ctx, e.ids["alice"], post.ID); err != nil {
			t.Fatal(err)
		}
		for _, path := range paths {
			check("after the deletion, GET "+path, e.objectGet(path), http.StatusGone, `"Tombstone"`)
		}
	})
}

// TestConcurrentAnswersShareADocument checks that answers sent at once from one cached document are
// each the bytes of the first; the race detector sees an answer that writes into it.
func TestConcurrentAnswersShareADocument(t *testing.T) {
	t.Parallel()
	c := newStatusesClientWith(t, nil, platform.AppOptions{Clock: testkit.NewClock(time.Now().UTC().Truncate(time.Millisecond))}, "alice")
	post := c.publicPost(t, "alice", "hello <everyone> & all", "")
	want := map[string]string{}
	for _, path := range []string{"/ap/objects/" + post.ID, "/ap/objects/" + post.ID + "/activity"} {
		rec := c.objectGet(path)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d %s", path, rec.Code, rec.Body)
		}
		want[path] = rec.Body.String()
	}
	var wg sync.WaitGroup
	for path, body := range want {
		for range 8 {
			wg.Go(func() {
				for range 5 {
					if rec := c.objectGet(path); rec.Code != http.StatusOK || rec.Body.String() != body {
						t.Errorf("GET %s = %d %s, want %s", path, rec.Code, rec.Body, body)
					}
				}
			})
		}
	}
	wg.Wait()
}
