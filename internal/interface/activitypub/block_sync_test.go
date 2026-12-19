// SPDX-License-Identifier: AGPL-3.0-only

package activitypub_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	appfederation "github.com/mycroblog/my/internal/app/federation"
	"github.com/mycroblog/my/internal/domain/federation"
	"github.com/mycroblog/my/internal/domain/instance"
	"github.com/mycroblog/my/internal/interface/activitypub"
)

// blocksPath is the list of FEP-070c, which the instance actor names.
const blocksPath = "/ap/block_synchronization"

// fakeBlockLists gives every origin the lists of its blocks: the block of /users/1 and /users/2 of
// the origin, on two pages when paged. The cursor of the second page is "cursor one".
type fakeBlockLists struct {
	paged bool
	asked []string
}

func blocksOf(origin string) []federation.BlockPair {
	alice := federation.IRI("https://" + host + "/ap/actors/" + aliceID)
	return []federation.BlockPair{{Actor: alice, Object: federation.IRI(origin + "/users/1")}, {Actor: alice, Object: federation.IRI(origin + "/users/2")}}
}

func blocksDigest(pairs []federation.BlockPair) federation.SetDigest {
	var d federation.SetDigest
	for _, p := range pairs {
		d.Add(p.DigestMember())
	}
	return d
}

func (f *fakeBlockLists) List(_ context.Context, origin string, page bool, after string) (appfederation.BlockList, error) {
	f.asked = append(f.asked, origin)
	pairs := blocksOf(origin)
	if origin == "https://nobody.example" {
		pairs = nil
	}
	l := appfederation.BlockList{Total: len(pairs), Digest: blocksDigest(pairs), Paged: f.paged}
	switch {
	case after != "" && after != "cursor one":
		return appfederation.BlockList{}, appfederation.ErrNotFound
	case !f.paged:
		l.Items = pairs
	case page && after == "":
		l.Items, l.Next = pairs[:1], "cursor one"
	case page:
		l.Items = pairs[1:]
	}
	return l, nil
}

func newBlocksServer(t *testing.T, lists activitypub.BlockLists) *server {
	t.Helper()
	s := &server{mux: http.NewServeMux(), accounts: newAccounts(t), objects: newObjects(), graph: &fakeGraph{}, suspended: fakeSuspensions{}, mode: federation.ModeBoth, closure: instance.ClosureNone}
	activitypub.New(activitypub.Options{
		Host: host, AccountDomain: accountDomain, Accounts: s.accounts, Objects: s.objects, Graph: s.graph,
		BlockLists: lists, Suspensions: s.suspended, Modes: serverModes{s}, Problem: problem,
		Closure: func(context.Context) (instance.ClosureState, error) { return s.closure, nil },
	}).Register(s.mux)
	return s
}

// items reads the blocks of a document as the receiving side does.
func blockItems(t *testing.T, rec *httptest.ResponseRecorder) federation.BlockListPage {
	t.Helper()
	p, err := federation.ReadBlockListPage(rec.Body.Bytes())
	if err != nil || p.Unreadable != 0 {
		t.Fatalf("ReadBlockListPage(%s) = %+v, %v", rec.Body, p, err)
	}
	return p
}

// TestBlockSynchronization checks the list of FEP-070c in one document: each server sees the blocks
// of its own accounts alone, whatever it asks for, with their digest, and no cache keeps them; a
// request without a verified signature gets 401 whether or not authorized fetch is on.
func TestBlockSynchronization(t *testing.T) {
	for _, authorizedFetch := range []bool{false, true} {
		lists := &fakeBlockLists{}
		s := newBlocksServer(t, lists)
		s.objects.authorizedFetch = authorizedFetch
		for _, tc := range []struct{ name, target, signer string }{
			{"a server with blocks", blocksPath, followerDomain},
			{"another server", blocksPath, strangerDomain},
			{"a server that asks for another", blocksPath + "?origin=https://" + followerDomain + "&domain=" + followerDomain, strangerDomain},
			{"a server without blocks", blocksPath, "nobody.example"},
		} {
			rec := s.getSigned(t, tc.target, acceptMastodon, tc.signer)
			if rec.Code != http.StatusOK {
				t.Errorf("authorized fetch %v, %s = %d %s, want 200", authorizedFetch, tc.name, rec.Code, rec.Body)
				continue
			}
			want := blocksOf("https://" + tc.signer)
			if tc.signer == "nobody.example" {
				want = nil
			}
			doc, p := decode(t, rec.Body.Bytes()), blockItems(t, rec)
			if !slices.Equal(p.Items, want) || p.Digest == nil || *p.Digest != blocksDigest(want) || p.First != "" || p.Embedded != nil || p.Next != "" {
				t.Errorf("authorized fetch %v, %s = %s, want one document of %v", authorizedFetch, tc.name, rec.Body, want)
			}
			if doc["id"] != "https://"+host+blocksPath || doc["totalItems"] != float64(len(want)) {
				t.Errorf("authorized fetch %v, %s: id = %v, totalItems = %v", authorizedFetch, tc.name, doc["id"], doc["totalItems"])
			}
			for name, value := range map[string]string{
				"Cache-Control": "private, no-store", "Content-Type": "application/activity+json", "ETag": `"` + blocksDigest(want).String() + `"`,
			} {
				if got := rec.Header().Get(name); got != value {
					t.Errorf("authorized fetch %v, %s: %s = %q, want %q", authorizedFetch, tc.name, name, got, value)
				}
			}
		}
		asked := len(lists.asked)
		for _, target := range []string{blocksPath, blocksPath + "?page=true"} {
			rec := s.get(t, target, acceptMastodon)
			if rec.Code != http.StatusUnauthorized || rec.Header().Get("Accept-Signature") == "" || rec.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("authorized fetch %v, unsigned GET %s = %d %v, want 401 with Accept-Signature", authorizedFetch, target, rec.Code, rec.Header())
			}
			if strings.Contains(rec.Body.String(), "/users/") {
				t.Errorf("authorized fetch %v, unsigned GET %s tells blocks: %s", authorizedFetch, target, rec.Body)
			}
		}
		if len(lists.asked) != asked {
			t.Errorf("authorized fetch %v: the blocks were read for an unsigned request", authorizedFetch)
		}
	}
}

// TestBlockSynchronizationNotModified checks If-None-Match: the digest that the server already has
// gets 304 without a body, another one the list.
func TestBlockSynchronizationNotModified(t *testing.T) {
	s := newBlocksServer(t, &fakeBlockLists{})
	etag := `"` + blocksDigest(blocksOf("https://"+followerDomain)).String() + `"`
	for value, want := range map[string]int{
		etag: http.StatusNotModified, `"other", ` + etag: http.StatusNotModified, `"other"`: http.StatusOK,
		`"` + blocksDigest(nil).String() + `"`: http.StatusOK,
	} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "https://"+host+blocksPath, nil)
		req.Header.Set("Accept", acceptMastodon)
		req.Header.Set("Signature", followerDomain)
		req.Header.Set("If-None-Match", value)
		rec := serve(s, req)
		if rec.Code != want || (rec.Body.Len() == 0) != (want == http.StatusNotModified) {
			t.Errorf("If-None-Match %s = %d with %d bytes, want %d", value, rec.Code, rec.Body.Len(), want)
		}
	}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "https://"+host+blocksPath, nil)
	req.Header.Set("Accept", acceptMastodon)
	req.Header.Set("If-None-Match", etag)
	if rec := serve(s, req); rec.Code != http.StatusUnauthorized {
		t.Errorf("unsigned GET with the digest = %d, want 401", rec.Code)
	}
}

// TestBlockSynchronizationPages checks a list in pages: the list names its first page and has the
// digest of the whole, and following next gives every block once.
func TestBlockSynchronizationPages(t *testing.T) {
	s := newBlocksServer(t, &fakeBlockLists{paged: true})
	want := blocksOf("https://" + followerDomain)
	rec := s.getSigned(t, blocksPath, acceptMastodon, followerDomain)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET = %d %s", rec.Code, rec.Body)
	}
	p := blockItems(t, rec)
	if len(p.Items) != 0 || p.Digest == nil || *p.Digest != blocksDigest(want) || p.First == "" {
		t.Fatalf("the paged list = %s, want its digest and first page alone", rec.Body)
	}
	var got []federation.BlockPair
	next := p.First
	for range 3 {
		u, err := url.Parse(next)
		if err != nil || u.Scheme != "https" || u.Host != host || u.Path != blocksPath {
			t.Fatalf("the page %q, %v is not on the list's URL", next, err)
		}
		rec := s.getSigned(t, u.RequestURI(), acceptMastodon, followerDomain)
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("GET %s = %d %v", next, rec.Code, rec.Header())
		}
		p := blockItems(t, rec)
		got = append(got, p.Items...)
		if next = p.Next; next == "" {
			break
		}
	}
	if next != "" || !slices.Equal(got, want) {
		t.Errorf("the pages have %v (next %q), want %v", got, next, want)
	}
}

// TestBlockSynchronizationNotServed checks who gets no list: a suspended server, which gets 403 and
// never an empty list, a cursor of no block, a server with federation off or without lists, and a
// closed server.
func TestBlockSynchronizationNotServed(t *testing.T) {
	lists := &fakeBlockLists{}
	s := newBlocksServer(t, lists)
	if rec := s.getSigned(t, blocksPath+"?page=true&after=unknown", acceptMastodon, followerDomain); rec.Code != http.StatusNotFound {
		t.Errorf("GET with an unknown cursor = %d, want 404", rec.Code)
	}
	for _, mode := range federation.Modes() {
		s.mode = mode
		want := http.StatusOK
		if mode == federation.ModeOff {
			want = http.StatusNotFound
		}
		if rec := s.getSigned(t, blocksPath, acceptMastodon, followerDomain); rec.Code != want {
			t.Errorf("mode %s: GET = %d, want %d", mode, rec.Code, want)
		}
	}
	s.mode = federation.ModeBoth
	for _, state := range []instance.ClosureState{instance.ClosureClosed, instance.ClosureDeliveryCompleted} {
		s.closure = state
		asked := len(lists.asked)
		if rec := s.getSigned(t, blocksPath, acceptMastodon, followerDomain); rec.Code != http.StatusGone || len(lists.asked) != asked {
			t.Errorf("closure %s: GET = %d, want 410 without reading the blocks", state, rec.Code)
		}
	}
	if rec := newBlocksServer(t, nil).getSigned(t, blocksPath, acceptMastodon, followerDomain); rec.Code != http.StatusNotFound {
		t.Errorf("GET without lists = %d, want 404", rec.Code)
	}
}
