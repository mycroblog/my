// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/platform"
)

// TestLookupResolvesAStoredActorWithoutAConfirmedHandle checks FR-305 for an actor stored while
// its server's WebFinger did not answer: once WebFinger answers, a lookup of its handle fetches it
// again and finds it, and a handle that WebFinger does not confirm for it stays a 404 (#4093).
func TestLookupResolvesAStoredActorWithoutAConfirmedHandle(t *testing.T) {
	t.Parallel()
	network := &relayNet{docs: map[string][]byte{}}
	c := newStatusesClientWith(t, map[string]string{"MY_QUEUE": "inline"}, platform.AppOptions{HTTPClient: network}, "alice")
	const dave = "https://remote.example/users/dave"
	newRemoteActorWith(t, network, dave, "Person", func(doc map[string]any) {
		doc["preferredUsername"] = "dave"
		doc["inbox"] = dave + "/inbox"
	})
	lookup := func(acct string, out *clientapi.Account) int {
		t.Helper()
		return c.do("alice", http.MethodGet, "/accounts/lookup?resolve=true&acct="+url.QueryEscape(acct), nil, out).StatusCode
	}

	// WebFinger does not answer: the actor is stored, without a handle.
	if got := lookup(dave, nil); got != http.StatusNotFound {
		t.Fatalf("lookup of the actor while WebFinger does not answer = %d, want 404", got)
	}
	if a, err := c.app.Accounts.FindByURI(t.Context(), dave); err != nil || a.Handle != nil {
		t.Fatalf("the stored actor = %+v, %v; want it stored without a handle", a.Handle, err)
	}

	finger := func(acct string) {
		network.serve(t, "https://remote.example/.well-known/webfinger?resource="+url.QueryEscape("acct:"+acct), map[string]any{
			"subject": "acct:" + acct,
			"links":   []map[string]string{{"rel": "self", "type": "application/activity+json", "href": dave}},
		})
	}
	// Another handle that names the actor is not its handle: WebFinger confirms dave only.
	finger("david@remote.example")
	if got := lookup("david@remote.example", nil); got != http.StatusNotFound {
		t.Errorf("lookup of a handle the actor does not hold = %d, want 404", got)
	}

	finger("dave@remote.example")
	var got clientapi.Account
	if status := lookup("dave@remote.example", &got); status != http.StatusOK {
		t.Fatalf("lookup of the handle once WebFinger answers = %d, want 200", status)
	}
	if got.Acct != "dave@remote.example" || got.Url == "" {
		t.Errorf("lookup = %s (%s), want dave@remote.example", got.Acct, got.Url)
	}
}
