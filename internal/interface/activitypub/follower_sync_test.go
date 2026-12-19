// SPDX-License-Identifier: AGPL-3.0-only

package activitypub_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	appfederation "github.com/mycroblog/my/internal/app/federation"
	"github.com/mycroblog/my/internal/domain/federation"
	"github.com/mycroblog/my/internal/interface/activitypub"
)

// fakeFollowerLists are the followers of alice and Botty; tooMany says that they have more than are
// synchronized. asked are the origins that List was given.
type fakeFollowerLists struct {
	tooMany bool
	asked   []string
}

func (f *fakeFollowerLists) List(_ context.Context, accountID, origin string) ([]string, error) {
	f.asked = append(f.asked, origin)
	if f.tooMany {
		return nil, appfederation.ErrNotFound
	}
	if accountID != aliceID && accountID != botID {
		return nil, nil
	}
	out := []string{}
	for _, uri := range []string{"https://" + followerDomain + "/users/2", "https://" + strangerDomain + "/users/3", "https://" + followerDomain + "/users/1"} {
		if strings.HasPrefix(uri, origin+"/") {
			out = append(out, uri)
		}
	}
	return out, nil
}

// newListServer is a server that serves lists.
func newListServer(t *testing.T, lists activitypub.FollowerLists) *server {
	t.Helper()
	s := &server{mux: http.NewServeMux(), accounts: newAccounts(t), objects: newObjects(), graph: &fakeGraph{}, suspended: fakeSuspensions{}, mode: federation.ModeBoth}
	activitypub.New(activitypub.Options{
		Host: host, AccountDomain: accountDomain, Accounts: s.accounts, Objects: s.objects, Graph: s.graph,
		FollowerLists: lists, Suspensions: s.suspended, Modes: serverModes{s}, Problem: problem,
	}).Register(s.mux)
	return s
}

// TestFollowersSynchronization checks the list of FEP-8fcf: each server sees its own followers
// alone, whatever it asks for and also when the account hides its followers, in one document that no
// cache keeps, and a request without a verified signature gets 401 whether or not authorized fetch
// is on.
func TestFollowersSynchronization(t *testing.T) {
	path := func(id string) string { return "/ap/actors/" + id + "/followers_synchronization" }
	mine := []string{"https://" + followerDomain + "/users/2", "https://" + followerDomain + "/users/1"}
	for _, authorizedFetch := range []bool{false, true} {
		lists := &fakeFollowerLists{}
		s := newListServer(t, lists)
		s.objects.authorizedFetch = authorizedFetch
		for _, tc := range []struct {
			name, target, signer string
			want                 []string
		}{
			{"a server with followers", path(aliceID), followerDomain, mine},
			{"another server", path(aliceID), strangerDomain, []string{"https://" + strangerDomain + "/users/3"}},
			{"a server without followers", path(aliceID), "nobody.example", []string{}},
			{"a server that asks for another", path(aliceID) + "?origin=https://" + followerDomain + "&domain=" + followerDomain, strangerDomain, []string{"https://" + strangerDomain + "/users/3"}},
			{"an account that hides its followers", path(botID), followerDomain, mine},
		} {
			rec := s.getSigned(t, tc.target, acceptMastodon, tc.signer)
			if rec.Code != http.StatusOK {
				t.Errorf("authorized fetch %v, %s = %d %s, want 200", authorizedFetch, tc.name, rec.Code, rec.Body)
				continue
			}
			doc := decode(t, rec.Body.Bytes())
			items, ok := doc["orderedItems"].([]any)
			got := []string{}
			for _, i := range items {
				uri, _ := i.(string)
				got = append(got, uri)
			}
			if !ok || !slices.Equal(got, tc.want) || doc["type"] != "OrderedCollection" || doc["first"] != nil || doc["next"] != nil {
				t.Errorf("authorized fetch %v, %s = %v, want one OrderedCollection of %v", authorizedFetch, tc.name, doc, tc.want)
			}
			if got := rec.Header().Get("Cache-Control"); got != "private, no-store" {
				t.Errorf("authorized fetch %v, %s: Cache-Control = %q", authorizedFetch, tc.name, got)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/activity+json" {
				t.Errorf("authorized fetch %v, %s: Content-Type = %q", authorizedFetch, tc.name, got)
			}
		}
		asked := len(lists.asked)
		rec := s.get(t, path(aliceID), acceptMastodon)
		if rec.Code != http.StatusUnauthorized || rec.Header().Get("Accept-Signature") == "" || rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("authorized fetch %v, unsigned = %d %v, want 401 with Accept-Signature", authorizedFetch, rec.Code, rec.Header())
		}
		if strings.Contains(rec.Body.String(), "/users/") || len(lists.asked) != asked {
			t.Errorf("authorized fetch %v, unsigned: the followers were read: %s", authorizedFetch, rec.Body)
		}
	}
}

// TestFollowersSynchronizationNotServed checks who has no list: an actor that is not an active local
// user, an author with too many followers, a mode that serves no collections, and a server that has
// no lists.
func TestFollowersSynchronizationNotServed(t *testing.T) {
	path := func(id string) string { return "/ap/actors/" + id + "/followers_synchronization" }
	s := newListServer(t, &fakeFollowerLists{})
	for _, id := range []string{missingID, carolID, daveID, remoteID, "not-a-uuid"} {
		if rec := s.getSigned(t, path(id), acceptMastodon, followerDomain); rec.Code != http.StatusNotFound {
			t.Errorf("GET of %s = %d %s, want 404", id, rec.Code, rec.Body)
		}
	}
	for _, mode := range federation.Modes() {
		s.mode = mode
		want := s.getSigned(t, "/ap/actors/"+aliceID+"/followers", acceptMastodon, followerDomain).Code
		if rec := s.getSigned(t, path(aliceID), acceptMastodon, followerDomain); rec.Code != want {
			t.Errorf("mode %s: GET = %d, want %d as followers", mode, rec.Code, want)
		}
	}
	if rec := newListServer(t, &fakeFollowerLists{tooMany: true}).getSigned(t, path(aliceID), acceptMastodon, followerDomain); rec.Code != http.StatusNotFound {
		t.Errorf("GET of an author with too many followers = %d, want 404", rec.Code)
	}
	if rec := newListServer(t, nil).getSigned(t, path(aliceID), acceptMastodon, followerDomain); rec.Code != http.StatusNotFound {
		t.Errorf("GET without lists = %d, want 404", rec.Code)
	}
}
