// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"net/http"
	"testing"
	"time"

	appfederation "github.com/mycroblog/my/internal/app/federation"
	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit"
)

// TestQuoteRequestWaitsForTheCreate checks that the QuoteRequest of a local quote of a remote post
// goes out QuoteRequestDelay after the quoting post's Create: Mastodon drops one that it processes
// together with the Create.
func TestQuoteRequestWaitsForTheCreate(t *testing.T) {
	t.Parallel()
	network := &relayNet{docs: map[string][]byte{}}
	clock := testkit.NewClock(time.Now())
	c := newStatusesClientWith(t, nil, platform.AppOptions{HTTPClient: network, Clock: clock}, "alice")
	ctx := t.Context()
	drain := func() []string {
		t.Helper()
		if _, err := c.app.Runner.Drain(ctx); err != nil {
			t.Fatal(err)
		}
		var types []string
		for _, posts := range network.taken() {
			for _, p := range posts {
				types = append(types, p["type"].(string))
			}
		}
		return types
	}

	const public = "https://www.w3.org/ns/activitystreams#Public"
	dave := newRemoteActor(t, network, "https://remote.example/users/dave", "Person", "https://remote.example/users/dave/inbox")
	noteID := dave.id + "/statuses/1"
	note := map[string]any{
		"id": noteID, "type": "Note", "attributedTo": dave.id, "content": "<p>quote me</p>",
		"published": clock.Now().UTC().Format(time.RFC3339), "to": []string{public}, "cc": []string{"https://example.test/ap/actors/" + c.ids["alice"]},
		"tag":               []any{map[string]any{"type": "Mention", "href": "https://example.test/ap/actors/" + c.ids["alice"]}},
		"interactionPolicy": map[string]any{"canQuote": map[string]any{"automaticApproval": []string{public}}},
	}
	create := map[string]any{
		"id": noteID + "/activity", "type": "Create", "actor": dave.id, "to": note["to"], "cc": note["cc"], "object": note,
	}
	if code := inboxCode(t, c, dave, create); code != http.StatusAccepted {
		t.Fatalf("Create = %d", code)
	}
	follow := map[string]any{
		"id": dave.id + "/activities/follow", "type": "Follow", "actor": dave.id, "object": "https://example.test/ap/actors/" + c.ids["alice"],
	}
	if code := inboxCode(t, c, dave, follow); code != http.StatusAccepted {
		t.Fatalf("Follow = %d", code)
	}
	drain()
	quoted, err := c.app.Content.FindStatusByURI(ctx, noteID)
	if err != nil {
		t.Fatal(err)
	}

	c.post("alice", map[string]any{"text": "a quote", "visibility": "public", "quoted_status_id": quoted.ID})
	if got := drain(); len(got) != 1 || got[0] != "Create" {
		t.Fatalf("sent at once = %v, want the Create alone", got)
	}
	clock.Advance(appfederation.QuoteRequestDelay - time.Millisecond)
	if got := drain(); len(got) != 0 {
		t.Fatalf("sent before the delay = %v, want nothing", got)
	}
	clock.Advance(time.Millisecond)
	if got := drain(); len(got) != 1 || got[0] != "QuoteRequest" {
		t.Errorf("sent after the delay = %v, want the QuoteRequest", got)
	}
}
