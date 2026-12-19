// SPDX-License-Identifier: AGPL-3.0-only

package activitypub_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"testing"

	appfederation "github.com/mycroblog/my/internal/app/federation"
	"github.com/mycroblog/my/internal/domain/federation"
)

// TestActorAttributionDomains checks the actor's attributionDomains (FEP-2345): the list with its
// term in the @context, read back by this server as the same list, and left out when it is empty,
// when the actor is suspended, and in the minimal actor of Authorized Fetch.
func TestActorAttributionDomains(t *testing.T) {
	s := newServer(t, accountDomain)
	want := []string{"www.example.com", "blog.example", "xn--bcher-kva.example"}
	s.accounts.actors[aliceID].Profile.AttributionDomains = want

	rec := s.get(t, "/ap/actors/"+aliceID, acceptMastodon)
	var doc struct {
		Context            []any    `json:"@context"`
		AttributionDomains []string `json:"attributionDomains"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	if rec.Code != http.StatusOK || !slices.Equal(doc.AttributionDomains, want) {
		t.Errorf("GET alice = %d, attributionDomains %q; want %q", rec.Code, doc.AttributionDomains, want)
	}
	if !slices.ContainsFunc(doc.Context, func(c any) bool {
		terms, _ := c.(map[string]any)
		return terms["toot"] == "http://joinmastodon.org/ns#" &&
			reflect.DeepEqual(terms["attributionDomains"], map[string]any{"@id": "toot:attributionDomains", "@container": "@set"})
	}) {
		t.Errorf("@context = %v, want the term toot:attributionDomains", doc.Context)
	}
	read, err := federation.Normalize(rec.Body.Bytes(), created, appfederation.CanonicalHost)
	if err != nil || read.Actor == nil || !slices.Equal(read.Actor.AttributionDomains, want) {
		t.Errorf("Normalize(alice) = %+v, %v; want the attribution domains %q", read, err, want)
	}

	absent := func(what, id string) {
		t.Helper()
		rec := s.getSigned(t, "/ap/actors/"+id, acceptMastodon, "")
		if got, ok := decode(t, rec.Body.Bytes())["attributionDomains"]; rec.Code != http.StatusOK || ok {
			t.Errorf("%s = %d with attributionDomains %v, want 200 without them", what, rec.Code, got)
		}
	}
	absent("an actor without domains", botID)
	s.objects.authorizedFetch = true
	absent("the minimal actor of alice", aliceID)
	s.objects.authorizedFetch = false
	s.suspended[aliceID] = true
	absent("the suspended alice", aliceID)
}
