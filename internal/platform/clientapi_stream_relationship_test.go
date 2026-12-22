// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/stream"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/pkg/testkit"
)

// TestStreamsSendTheChangesOfBlocksAndMutes checks that a block, a mute, and a mute of a domain
// made, changed, or undone with one token of alice arrive in the streams of her other tokens that
// see them, and in no stream of another account.
func TestStreamsSendTheChangesOfBlocksAndMutes(t *testing.T) {
	t.Parallel()
	c := newStatusesClient(t, "alice", "bob")
	bob := c.ids["bob"]
	srv := httptest.NewServer(c.h)
	t.Cleanup(srv.Close)

	const streamScopes = "read:statuses read:notifications"
	viewers := []string{
		"alice",
		c.appToken("alice", streamScopes+" read:blocks"),
		c.appToken("alice", streamScopes+" write:mutes"),
		c.appToken("alice", streamScopes),
		"bob",
	}
	streams := make([]<-chan sseEvent, len(viewers))
	for i, name := range viewers {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+clientapi.BasePath+"/streaming", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+c.tokens[name])
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatalf("GET /streaming as %s: %v", name, err)
		}
		t.Cleanup(func() { _ = res.Body.Close() })
		if res.StatusCode != http.StatusOK {
			t.Fatalf("GET /streaming as %s = %d", name, res.StatusCode)
		}
		streams[i] = readEvents(bufio.NewReader(res.Body))
	}
	if !testkit.Eventually(t, 5*time.Second, func() bool { return c.app.Streams.Len() >= len(streams) }) {
		t.Fatalf("%d of %d streams subscribed", c.app.Streams.Len(), len(streams))
	}

	// next returns the next event of a stream in short, as the token of the stream sees it.
	next := func(i int) string {
		t.Helper()
		select {
		case ev, ok := <-streams[i]:
			if !ok {
				t.Fatalf("the stream of %s ended", viewers[i])
			}
			switch ev.name {
			case "relationship":
				c.spec.ValidateSchema(t, "Relationship", ev.data)
				var r clientapi.Relationship
				if err := json.Unmarshal(ev.data, &r); err != nil {
					t.Fatal(err)
				}
				if r.Id != bob {
					t.Errorf("%s: relationship with %s, want %s", viewers[i], r.Id, bob)
				}
				show := func(b *bool) string {
					if b == nil {
						return "-"
					}
					return fmt.Sprint(*b)
				}
				return fmt.Sprintf("relationship blocking=%s muting=%s timed=%v", show(r.Blocking), show(r.Muting), r.MutingExpiresAt != nil)
			case "announcement_removed":
				return ev.name
			}
			return ev.name + " " + string(ev.data)
		case <-time.After(5 * time.Second):
			t.Fatalf("no event for %s within 5 seconds", viewers[i])
			return ""
		}
	}
	for _, change := range []struct {
		method, path string
		body         any
		want         []string // for alice's first-party, blocks and mutes tokens; "" for no event
	}{
		{http.MethodPost, "/accounts/" + bob + "/mute", map[string]any{"duration": 3600}, []string{
			"relationship blocking=false muting=true timed=true", "", "relationship blocking=- muting=true timed=true",
		}},
		{http.MethodPost, "/accounts/" + bob + "/mute", map[string]any{}, []string{
			"relationship blocking=false muting=true timed=false", "", "relationship blocking=- muting=true timed=false",
		}},
		{http.MethodDelete, "/accounts/" + bob + "/mute", nil, []string{
			"relationship blocking=false muting=false timed=false", "", "relationship blocking=- muting=false timed=false",
		}},
		{http.MethodPost, "/accounts/" + bob + "/block", nil, []string{
			"relationship blocking=true muting=false timed=false", "relationship blocking=true muting=- timed=false", "",
		}},
		{http.MethodDelete, "/accounts/" + bob + "/block", nil, []string{
			"relationship blocking=false muting=false timed=false", "relationship blocking=false muting=- timed=false", "",
		}},
		{http.MethodPost, "/domain_mutes", map[string]any{"domain": "remote.example"}, []string{
			`domain_mute {"domain":"remote.example","muting":true}`, "", `domain_mute {"domain":"remote.example","muting":true}`,
		}},
		{http.MethodDelete, "/domain_mutes/remote.example", nil, []string{
			`domain_mute {"domain":"remote.example","muting":false}`, "", `domain_mute {"domain":"remote.example","muting":false}`,
		}},
	} {
		if res := c.do("alice", change.method, change.path, change.body, nil); res.StatusCode >= 300 {
			t.Fatalf("%s %s = %d", change.method, change.path, res.StatusCode)
		}
		for i, want := range change.want {
			if want == "" {
				continue
			}
			if got := next(i); got != want {
				t.Errorf("%s %s: %s got %q, want %q", change.method, change.path, viewers[i], got, want)
			}
		}
	}

	// The next event of every stream is one that all of them take: none sent a change that its
	// token does not see, nor alice's changes to bob.
	c.app.Streams.Publish(stream.Event{Kind: stream.KindAnnouncement, AnnouncementID: "0199f0a8-0000-7000-8000-000000000001"})
	got := make([]string, len(streams))
	for i := range streams {
		got[i] = next(i)
	}
	if want := slices.Repeat([]string{"announcement_removed"}, len(streams)); !slices.Equal(got, want) {
		t.Errorf("the events after the changes = %q, want %q", got, want)
	}
}
