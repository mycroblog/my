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

const (
	// syncKeeper is the local user whose follow of bob both servers agree on, so that Mastodon
	// delivers bob's followers-only posts to this server after it lost alice's follow.
	syncKeeper = "ivan"
	// syncGrace is how long a follow is active before its absence from the followee's list ends it,
	// with a minute to spare (federation.FollowerSyncGrace is 10 minutes). It is also longer than
	// the 10 minutes between two fetches of one actor's list.
	syncGrace = 11 * time.Minute
)

// TestFollowerSynchronization repairs, with the Collection-Synchronization of followers-only posts
// (FEP-8fcf, ADR-0006 §33), follows that this server and Mastodon disagree about, in both
// directions. Rails code changes the follows in Mastodon's database alone, as a lost activity or a
// restored backup does:
//
//   - to Mastodon: Mastodon has a follow of alice by judy that this server never saw; alice's
//     private post makes Mastodon fetch the list from this server and end the follow.
//   - from Mastodon: Mastodon has a follow of bob by alice that this server does not, and lost
//     the one of bob that alice made; bob's private post makes this server fetch his list, send
//     the Undo in the first case, and end alice's follow in the second.
//
// The last part waits for the grace period of alice's follow in real time.
func TestFollowerSynchronization(t *testing.T) {
	e := stack(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	var bob *peerClient
	for _, p := range e.peers {
		if p.name == "mastodon" {
			bob = p
		}
	}
	if bob == nil {
		t.Fatal("no Mastodon peer")
	}
	judy := &peerClient{name: "mastodon", host: mastodonHost, user: mastodonJudy,
		peerAPI: &mastodonAPI{host: mastodonHost, token: os.Getenv("FEDERATION_LIVE_MASTODON_TOKEN_JUDY"), http: e.http}}
	ivan, err := signInLocalAs(ctx, e.http.Transport, syncKeeper, os.Getenv("FEDERATION_LIVE_MY_PASSWORD"))
	if err != nil {
		t.Fatalf("signing in as %s: %v", syncKeeper, err)
	}

	t.Run("to mastodon", func(t *testing.T) {
		followPeerToLocal(t, bob)
		alice, err := judy.resolve(ctx, localHandle)
		if err != nil {
			t.Fatal(err)
		}
		if err := mastodonRunner(ctx, `
			Account.find_local!(ARGV[0]).follow!(Account.find_remote!(ARGV[1], ARGV[2]))
		`, mastodonJudy, localUser, localHost); err != nil {
			t.Fatal(err)
		}
		if r, err := judy.relationship(ctx, alice.ID); err != nil || !r.Following {
			t.Fatalf("judy's follow in Mastodon's database alone = %+v, %v", r, err)
		}
		posted, err := e.local.post(ctx, unique("synchronizes to mastodon"), "private")
		if err != nil {
			t.Fatal(err)
		}
		peerSees(t, bob, posted.URI)
		eventually(t, deliveryTimeout, "Mastodon ends the follow of "+localHandle+" that this server does not have", func() (bool, string) {
			r, err := judy.relationship(ctx, alice.ID)
			return err == nil && !r.Following, fmt.Sprintf("%+v %v", r, err)
		})
		if r, err := bob.relationship(ctx, alice.ID); err != nil || !r.Following {
			t.Errorf("bob's follow, which both servers have = %+v, %v; want it kept", r, err)
		}
	})

	t.Run("from mastodon", func(t *testing.T) {
		// ivan's follow comes first: Mastodon then delivers bob's posts to this server.
		actor, err := ivan.resolve(ctx, bob.handle())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ivan.follow(ctx, actor.ID); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := ivan.unfollow(context.Background(), actor.ID); err != nil {
				t.Errorf("%s unfollows %s: %v", syncKeeper, bob.handle(), err)
			}
		})
		eventually(t, deliveryTimeout, syncKeeper+" follows "+bob.handle(), func() (bool, string) {
			r, err := ivan.relationship(ctx, actor.ID)
			return err == nil && r.Following, fmt.Sprintf("%+v %v", r, err)
		})
		alice, err := bob.resolve(ctx, localHandle)
		if err != nil {
			t.Fatal(err)
		}
		onMastodon := func(want bool) func() (bool, string) {
			return func() (bool, string) {
				r, err := bob.relationship(ctx, alice.ID)
				return err == nil && r.FollowedBy == want, fmt.Sprintf("%+v %v", r, err)
			}
		}

		// Mastodon has a follow of bob that alice does not.
		if r, err := e.local.relationship(ctx, actor.ID); err != nil {
			t.Fatal(err)
		} else if r.Following || r.Requested {
			if err := e.local.unfollow(ctx, actor.ID); err != nil {
				t.Fatal(err)
			}
		}
		eventually(t, deliveryTimeout, "alice does not follow bob on Mastodon", onMastodon(false))
		if err := mastodonRunner(ctx, `
			Account.find_remote!(ARGV[0], ARGV[1]).follow!(Account.find_local!(ARGV[2]))
		`, localUser, localHost, mastodonUser); err != nil {
			t.Fatal(err)
		}
		if _, err := bob.post(ctx, unique("lists a follow that is gone"), "private"); err != nil {
			t.Fatal(err)
		}
		eventually(t, deliveryTimeout, "this server takes back the follow that alice does not have", onMastodon(false))

		// Mastodon loses the follow of bob that alice has.
		followLocalToPeer(t, e, bob)
		eventually(t, deliveryTimeout, "alice follows bob on Mastodon", onMastodon(true))
		t.Logf("waiting %s for the grace period of alice's follow", syncGrace)
		select {
		case <-time.After(syncGrace):
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		if err := mastodonRunner(ctx, `
			Account.find_remote!(ARGV[0], ARGV[1]).unfollow!(Account.find_local!(ARGV[2]))
		`, localUser, localHost, mastodonUser); err != nil {
			t.Fatal(err)
		}
		if ok, state := onMastodon(false)(); !ok {
			t.Fatalf("Mastodon still has alice's follow: %s", state)
		}
		if r, err := e.local.relationship(ctx, actor.ID); err != nil || !r.Following {
			t.Fatalf("alice's follow before the post = %+v, %v; want it here alone", r, err)
		}
		if _, err := bob.post(ctx, unique("leaves a follow out"), "private"); err != nil {
			t.Fatal(err)
		}
		eventually(t, deliveryTimeout, "this server ends alice's follow, which Mastodon does not list", func() (bool, string) {
			r, err := e.local.relationship(ctx, actor.ID)
			return err == nil && !r.Following && !r.Requested, fmt.Sprintf("%+v %v", r, err)
		})
		if r, err := ivan.relationship(ctx, actor.ID); err != nil || !r.Following {
			t.Errorf("ivan's follow, which Mastodon lists = %+v, %v; want it kept", r, err)
		}
	})
}
