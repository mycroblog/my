// SPDX-License-Identifier: AGPL-3.0-only

//go:build federationlive

package federationlive

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
)

// TestCompletesAThread posts, as ivan, whom no other server follows, an unlisted post and an
// unlisted reply to it, which are delivered to no one. judy@mastodon.test then searches the URI of
// the post alone; Mastodon fetches it, reads its replies (ADR-0018 §16), and shows the reply, which
// it had not received, in the thread.
func TestCompletesAThread(t *testing.T) {
	e := stack(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	ivan, err := signInLocalAs(ctx, e.http.Transport, relayUser, os.Getenv("FEDERATION_LIVE_MY_PASSWORD"))
	if err != nil {
		t.Fatalf("signing in as %s: %v", relayUser, err)
	}
	judy := &mastodonAPI{host: mastodonHost, token: os.Getenv("FEDERATION_LIVE_MASTODON_TOKEN_JUDY"), http: e.http}

	root, err := ivan.post(ctx, unique("a thread to complete"), "unlisted")
	if err != nil {
		t.Fatal(err)
	}
	reply, err := ivan.reply(ctx, unique("a reply never delivered"), "unlisted", root.ID)
	if err != nil {
		t.Fatal(err)
	}
	var found status
	eventually(t, deliveryTimeout, "Mastodon fetches the post", func() (bool, string) {
		s, err := judy.resolveStatus(ctx, root.URI)
		found = s
		return err == nil, fmt.Sprint(err)
	})
	eventually(t, deliveryTimeout, reply.URI+" in the thread of "+root.URI+" on Mastodon", func() (bool, string) {
		th, err := judy.context(ctx, found.ID)
		s, ok := findStatus(th.Descendants, reply.URI)
		return ok && s.InReplyToID == found.ID, fmt.Sprintf("%+v %v", th.Descendants, err)
	})
}
