// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit"
)

// maxInboundPostQueries is the most queries that the federation.inbox job may make to take in a
// new public post of a remote account that a local account follows.
const maxInboundPostQueries = 25

// TestInboundPostQueries counts the database round trips of the federation.inbox job that takes
// in a new public post of a followed remote account, with the inline queue, after a first post
// that warmed the caches. Every query is one round trip (one call in pg_stat_statements).
func TestInboundPostQueries(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	tracer := testkit.NewTracer()
	network := &relayNet{docs: map[string][]byte{}}
	c := newStatusesClientWith(t, map[string]string{"MY_QUEUE": "inline"}, platform.AppOptions{HTTPClient: network, Tracer: tracer}, "alice")
	carol := newRemoteActor(t, network, "https://remote.example/users/carol", "Person", "https://remote.example/users/carol/inbox")
	at := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	send := func(i int) string {
		t.Helper()
		id := fmt.Sprintf("%s/statuses/%d", carol.id, i)
		note := map[string]any{
			"id": id, "type": "Note", "attributedTo": carol.id, "content": "<p>hello</p>",
			"published": at.Format(time.RFC3339), "to": []string{asPublic}, "cc": []string{carol.id + "/followers"},
		}
		activity := map[string]any{"id": id + "/activity", "type": "Create", "actor": carol.id, "object": note}
		if code := inboxCode(t, c, carol, activity); code != http.StatusAccepted {
			t.Fatalf("Create = %d", code)
		}
		return id
	}

	// carol becomes known, alice follows her, and a first post warms the caches.
	send(0)
	account, err := c.app.Accounts.FindByURI(ctx, carol.id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.app.Graph.Follow(ctx, c.ids["alice"], account.Account.ID); err != nil {
		t.Fatal(err)
	}
	var follow any
	for _, post := range network.taken()[carol.id+"/inbox"] {
		if post["type"] == "Follow" {
			follow = post["id"]
		}
	}
	postInbox(t, c, carol, map[string]any{"id": carol.id + "/accepts/1", "type": "Accept", "actor": carol.id, "object": follow})
	send(1)

	was := len(tracer.Spans())
	uri := send(2)
	if _, err := c.app.Content.FindStatusByURI(ctx, uri); err != nil {
		t.Fatalf("the post is not taken in: %v", err)
	}
	spans := tracer.Spans()
	byID := map[string]testkit.RecordedSpan{}
	for _, sp := range spans {
		byID[sp.SpanID] = sp
	}
	var names []string
	for _, sp := range spans[was:] {
		op := sp.Attrs["db.operation.name"]
		if op == "" {
			continue
		}
		root := sp
		for p, ok := byID[root.ParentID]; ok; p, ok = byID[root.ParentID] {
			root = p
		}
		if root.Name == "federation.inbox" {
			names = append(names, op)
		}
	}
	slices.Sort(names)
	t.Logf("taking in a post of a followed account: %d queries: %v", len(names), names)
	if len(names) == 0 {
		t.Fatal("no query under the federation.inbox job")
	}
	if len(names) > maxInboundPostQueries {
		t.Errorf("taking in a post of a followed account makes %d queries, want at most %d", len(names), maxInboundPostQueries)
	}
}
