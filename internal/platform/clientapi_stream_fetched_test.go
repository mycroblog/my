// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"context"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/account"
	domcontent "github.com/mycroblog/my/internal/domain/content"
)

// TestStreamsLeaveOutOldFetchedPosts checks that the federated stream sends the remote posts that
// were delivered, however old, and the fetched ones that are new, and not an old post that was
// fetched, such as from the outbox of a profile, which the timeline lists all the same.
func TestStreamsLeaveOutOldFetchedPosts(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	e := newTimelineAPI(t)
	alice := e.user(t, "alice")
	const actor = "https://remote.example/users/carol"
	var carol account.Account
	err := e.app.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		var err error
		carol, err = e.app.Accounts.UpsertRemoteActor(ctx, tx, appaccount.RemoteActorInput{
			URI: actor, Domain: "remote.example", Type: "Person", PreferredUsername: "carol", Name: "Carol",
			ProfileURL: "https://remote.example/@carol", InboxURL: actor + "/inbox", FollowersURL: actor + "/followers",
			Document: []byte(`{"id":"` + actor + `"}`),
			Handle:   appaccount.HandleCheck{Outcome: account.HandleVerified, Username: "carol", Domain: "remote.example"},
		})
		return err
	})
	if err != nil {
		t.Fatalf("UpsertRemoteActor: %v", err)
	}
	ingest := func(name, activity string, age time.Duration) string {
		t.Helper()
		at := time.Now().UTC().Add(-age)
		var id string
		err := e.app.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
			p, err := e.app.Content.IngestRemoteStatus(ctx, tx, appcontent.RemoteStatusInput{
				URI: actor + "/statuses/" + name, ActivityURI: activity, AuthorAccountID: carol.ID, AuthorDomain: "remote.example",
				Visibility: domcontent.VisibilityPublic, PublishedAt: at, RevisedAt: at,
				Bodies: []appcontent.RemoteBody{{Language: "en", HTML: "<p>" + name + "</p>"}},
			})
			id = p.Status.ID
			return err
		})
		if err != nil {
			t.Fatalf("IngestRemoteStatus(%s): %v", name, err)
		}
		return id
	}

	srv := httptest.NewServer(e.h)
	t.Cleanup(srv.Close)
	streamCtx, disconnect := context.WithCancel(ctx)
	defer disconnect()
	events := openTimelineStream(streamCtx, t, e, srv, alice, "/streaming/timelines/federated")
	e.subscribe(t, 1)

	oldFetched := ingest("old-fetched", "", time.Hour)
	late := ingest("late", actor+"/activities/late", 2*time.Hour)
	newFetched := ingest("new-fetched", "", time.Minute)
	want := []string{late, newFetched}
	var got []string
	for range want {
		got = append(got, nextUpdate(t, e, "the federated stream", events, 5*time.Second))
	}
	if !slices.Equal(got, want) {
		t.Errorf("the federated stream sent %v, want %v without the old fetched %s", got, want, oldFetched)
	}
	if listed := itemIDs(e.page(t, &alice, "/timelines/federated")); !slices.Equal(listed, []string{newFetched, oldFetched, late}) {
		t.Errorf("the federated timeline lists %v, want all three posts, newest first", listed)
	}
}
