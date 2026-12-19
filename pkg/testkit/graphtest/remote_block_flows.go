// SPDX-License-Identifier: AGPL-3.0-only

package graphtest

import (
	"errors"
	"slices"
	"testing"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appgraph "github.com/mycroblog/my/internal/app/graph"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/account"
	"github.com/mycroblog/my/internal/domain/graph"
	"github.com/mycroblog/my/pkg/testkit"
)

// remoteUser stores a remote actor and returns its account ID.
func (e *followEnv) remoteUser(t *testing.T, username string) string {
	t.Helper()
	uri := "https://remote.example/users/" + username
	remote := appaccount.NewService(appaccount.Deps{
		UnitOfWork: e.H.UnitOfWork, Repository: e.H.Accounts, Clock: e.Clock, IDs: e.IDs,
		Sealer: kernel.NewSealer(testkit.NewKeyManager("remote-block")), Host: testkit.ContractHost, Sanitizer: testkit.RemoteSanitizer{},
	})
	a, err := remote.SaveRemoteActor(t.Context(), appaccount.RemoteActorInput{
		URI: uri, Domain: "remote.example", Type: "Person", PreferredUsername: username, InboxURL: uri + "/inbox",
		Document: []byte(`{"id":"` + uri + `"}`),
		Handle:   appaccount.HandleCheck{Outcome: account.HandleVerified, Username: username, Domain: "remote.example"},
	})
	if err != nil {
		t.Fatalf("SaveRemoteActor(%s) = %v", username, err)
	}
	return a.Account.ID
}

// activeFollow records an active follow from follower to followee as the federation module does
// for remote accounts: the follow, its acceptance, and the Followed event its projectors use.
func (e *followEnv) activeFollow(t *testing.T, follower, followee string) {
	t.Helper()
	ctx := t.Context()
	e.Clock.Advance(time.Second)
	f := graph.Follow{
		ID: e.IDs.NewID(), FollowerAccountID: follower, FolloweeAccountID: followee, RequestedAt: e.Clock.Now(),
	}
	f.URI = "https://remote.example/follows/" + f.ID
	prefs := graph.DefaultPreferences(f.ID)
	acc := graph.Acceptance{FollowID: f.ID, AcceptedBy: graph.AcceptedByRemote, AcceptedAt: f.RequestedAt}
	err := e.H.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		if err := e.repo.InsertFollow(ctx, tx, f); err != nil {
			return err
		}
		if err := e.repo.UpsertPreferences(ctx, tx, prefs); err != nil {
			return err
		}
		if err := e.repo.InsertAcceptance(ctx, tx, acc); err != nil {
			return err
		}
		return tx.Emit(ctx, appgraph.Followed{Follow: f, Acceptance: acc, Preferences: prefs})
	})
	if err != nil {
		t.Fatalf("record follow %s -> %s: %v", follower, followee, err)
	}
}

func (e *followEnv) receiveBlock(t *testing.T, in appgraph.RemoteBlockInput) {
	t.Helper()
	e.Clock.Advance(time.Second)
	if err := e.graph.ReceiveBlock(t.Context(), in); err != nil {
		t.Fatalf("ReceiveBlock(%+v) = %v", in, err)
	}
}

// blockSynchronizesRemote checks what the block synchronization (FEP-070c) asks of the graph module:
// a block that tells the blocker's server nothing about the follows it ends, and a lift that keeps
// a block recorded with a URI or too recently.
func blockSynchronizesRemote(t *testing.T, e *followEnv) {
	alice := e.user(t, "alice", false)
	bob, carol := e.remoteUser(t, "bob"), e.remoteUser(t, "carol")
	for blocker, unannounced := range map[string]bool{bob: false, carol: true} {
		e.activeFollow(t, alice, blocker)
		e.activeFollow(t, blocker, alice)
		e.events.Take()
		e.receiveBlock(t, appgraph.RemoteBlockInput{BlockerAccountID: blocker, BlockedAccountID: alice, Unannounced: unannounced})
		checkBlocks(t, e, alice, blocker, false, true)
		checkRelationship(t, e, alice, blocker, graph.StateNone, graph.StateNone)
		ended := 0
		for _, ev := range e.events.Take() {
			if ft, ok := ev.(appgraph.FollowTerminated); ok {
				ended++
				if ft.Unannounced != unannounced {
					t.Errorf("FollowTerminated of a block with Unannounced %v = %+v", unannounced, ft)
				}
			}
		}
		if ended != 2 {
			t.Errorf("%d follows ended, want 2", ended)
		}
	}

	recorded := e.blockHistories(t, carol, alice)[0].Block.CreatedAt
	lift := func(in appgraph.RemoteUnblockInput) error {
		in.BlockerAccountID, in.BlockedAccountID = carol, alice
		return e.graph.RetractRemoteBlock(t.Context(), in)
	}
	// Recorded at the time given or later, the block stays.
	for _, before := range []time.Time{recorded.Add(-time.Millisecond), recorded} {
		if err := lift(appgraph.RemoteUnblockInput{RecordedBefore: before}); err != nil {
			t.Errorf("RetractRemoteBlock(recorded before %v) = %v, want nothing to change", before, err)
		}
		checkBlocks(t, e, alice, carol, false, true)
	}
	if err := lift(appgraph.RemoteUnblockInput{RecordedBefore: recorded.Add(time.Millisecond)}); err != nil {
		t.Errorf("RetractRemoteBlock of an older block = %v", err)
	}
	checkBlocks(t, e, alice, carol, false, false)

	// WithoutURI keeps a block whose Block had an id; without it the accounts are enough.
	e.receiveBlock(t, appgraph.RemoteBlockInput{URI: "https://remote.example/users/carol#blocks/1", BlockerAccountID: carol, BlockedAccountID: alice})
	if err := lift(appgraph.RemoteUnblockInput{WithoutURI: true}); err != nil && !errors.Is(err, appgraph.ErrNotFound) {
		t.Errorf("RetractRemoteBlock(without a URI) = %v", err)
	}
	checkBlocks(t, e, alice, carol, false, true)
	if err := lift(appgraph.RemoteUnblockInput{}); err != nil {
		t.Errorf("RetractRemoteBlock by the accounts = %v", err)
	}
	checkBlocks(t, e, alice, carol, false, false)
	e.receiveBlock(t, appgraph.RemoteBlockInput{BlockerAccountID: carol, BlockedAccountID: alice})
	if err := lift(appgraph.RemoteUnblockInput{WithoutURI: true}); err != nil {
		t.Errorf("RetractRemoteBlock(without a URI) of a block without one = %v", err)
	}
	checkBlocks(t, e, alice, carol, false, false)
	checkBlocks(t, e, alice, bob, false, true)
}

// blockBatchesHistories checks the batches of every block, local and received, and that their
// version changes when one is made or lifted.
func blockBatchesHistories(t *testing.T, e *followEnv) {
	ctx := t.Context()
	alice, carol, bob := e.user(t, "alice", false), e.user(t, "carol", false), e.remoteUser(t, "bob")
	seen := map[appgraph.BlocksVersion]bool{}
	changed := func(when string) {
		t.Helper()
		v, err := e.graph.BlocksVersion(ctx)
		if err != nil || seen[v] {
			t.Errorf("BlocksVersion %s = %+v, %v; want a new one", when, v, err)
		}
		seen[v] = true
	}
	changed("at first")
	e.block(t, alice, bob)
	changed("after a local block")
	e.receiveBlock(t, appgraph.RemoteBlockInput{BlockerAccountID: bob, BlockedAccountID: carol})
	changed("after a received block")
	e.block(t, carol, alice)
	changed("after a block between local accounts")
	e.unblock(t, alice, bob)
	changed("after an unblock")

	type made struct {
		blocker, blocked string
		lifted           bool
	}
	want := []made{{alice, bob, true}, {bob, carol, false}, {carol, alice, false}}
	for _, limit := range []int{1, 2, 3, 100} {
		var got []made
		after := ""
		for range len(want) + 1 {
			hs, next, err := e.graph.BlockHistories(ctx, after, limit)
			if err != nil || len(hs) > limit {
				t.Fatalf("BlockHistories(limit %d) = %d blocks, %v", limit, len(hs), err)
			}
			for _, h := range hs {
				got = append(got, made{h.Block.BlockerAccountID, h.Block.BlockedAccountID, h.Retraction != nil})
			}
			if after = next; next == "" {
				break
			}
		}
		if after != "" || !slices.Equal(got, want) {
			t.Errorf("BlockHistories in batches of %d = %+v (next %q), want %+v", limit, got, after, want)
		}
	}
}

// blockReceivesRemote checks the blocks of a remote account received from its server and a local
// account's block of a remote one.
func blockReceivesRemote(t *testing.T, e *followEnv) {
	ctx := t.Context()
	alice, carol := e.user(t, "alice", false), e.user(t, "carol", false)
	bob := e.remoteUser(t, "bob")
	e.activeFollow(t, alice, bob)
	e.activeFollow(t, bob, alice)
	e.activeFollow(t, bob, carol)
	checkCounters(t, e, alice, 1, 1)
	e.events.Take()

	uri := "https://remote.example/users/bob#blocks/1"
	e.receiveBlock(t, appgraph.RemoteBlockInput{URI: uri, BlockerAccountID: bob, BlockedAccountID: alice})
	checkBlocks(t, e, alice, bob, false, true)
	checkRelationship(t, e, alice, bob, graph.StateNone, graph.StateNone)
	checkRelationship(t, e, carol, bob, graph.StateNone, graph.StateActive)
	checkCounters(t, e, alice, 0, 0)
	for _, pair := range [][2]string{{alice, bob}, {bob, alice}} {
		hs := e.histories(t, pair[0], pair[1])
		if len(hs) != 1 || hs[0].Termination == nil || hs[0].Termination.Reason != graph.TerminatedBlocked {
			t.Errorf("follow %s -> %s = %+v, want one terminated as blocked", pair[0], pair[1], hs)
		}
	}
	var blocked int
	for _, ev := range e.events.Take() {
		if b, ok := ev.(appgraph.Blocked); ok {
			blocked++
			if b.Block.URI != uri || b.Block.BlockerAccountID != bob {
				t.Errorf("Blocked = %+v, want bob's block %s", b, uri)
			}
		}
	}
	if blocked != 1 {
		t.Errorf("%d Blocked events, want 1", blocked)
	}

	// The same Block again, and another Block while one is in force, change nothing.
	e.receiveBlock(t, appgraph.RemoteBlockInput{URI: uri, BlockerAccountID: bob, BlockedAccountID: alice})
	e.receiveBlock(t, appgraph.RemoteBlockInput{URI: uri + "-again", BlockerAccountID: bob, BlockedAccountID: alice})
	if hs := e.blockHistories(t, bob, alice); len(hs) != 1 {
		t.Errorf("blocks of alice by bob = %+v, want 1", hs)
	}

	// Only the blocker undoes its block; undoing it again changes nothing.
	if err := e.graph.RetractRemoteBlock(ctx, appgraph.RemoteUnblockInput{BlockURI: uri, BlockerAccountID: carol}); !errors.Is(err, appgraph.ErrNotFound) {
		t.Errorf("RetractRemoteBlock by another account = %v, want ErrNotFound", err)
	}
	if err := e.graph.RetractRemoteBlock(ctx, appgraph.RemoteUnblockInput{BlockURI: uri + "-unknown", BlockerAccountID: bob}); !errors.Is(err, appgraph.ErrNotFound) {
		t.Errorf("RetractRemoteBlock of an unknown block = %v, want ErrNotFound", err)
	}
	for range 2 {
		if err := e.graph.RetractRemoteBlock(ctx, appgraph.RemoteUnblockInput{BlockURI: uri, BlockerAccountID: bob}); err != nil {
			t.Fatalf("RetractRemoteBlock = %v", err)
		}
	}
	checkBlocks(t, e, alice, bob, false, false)
	if hs := e.blockHistories(t, bob, alice); len(hs) != 1 || hs[0].Retraction == nil {
		t.Errorf("blocks of alice by bob = %+v, want 1 retracted", hs)
	}
	// A retracted Block received again stays retracted.
	e.receiveBlock(t, appgraph.RemoteBlockInput{URI: uri, BlockerAccountID: bob, BlockedAccountID: alice})
	checkBlocks(t, e, alice, bob, false, false)

	// A Block without an id is undone by its accounts.
	e.receiveBlock(t, appgraph.RemoteBlockInput{BlockerAccountID: bob, BlockedAccountID: alice})
	checkBlocks(t, e, alice, bob, false, true)
	if err := e.graph.RetractRemoteBlock(ctx, appgraph.RemoteUnblockInput{BlockerAccountID: bob, BlockedAccountID: alice}); err != nil {
		t.Fatalf("RetractRemoteBlock without a URI = %v", err)
	}
	checkBlocks(t, e, alice, bob, false, false)

	// Only a remote account blocks a local one through a received Block.
	if err := e.graph.ReceiveBlock(ctx, appgraph.RemoteBlockInput{URI: uri + "-x", BlockerAccountID: carol, BlockedAccountID: alice}); !errors.Is(err, appgraph.ErrLocalAccount) {
		t.Errorf("ReceiveBlock by a local account = %v, want ErrLocalAccount", err)
	}
	other := e.remoteUser(t, "dave")
	if err := e.graph.ReceiveBlock(ctx, appgraph.RemoteBlockInput{URI: uri + "-y", BlockerAccountID: bob, BlockedAccountID: other}); !errors.Is(err, appgraph.ErrRemoteAccount) {
		t.Errorf("ReceiveBlock of a remote account = %v, want ErrRemoteAccount", err)
	}
	if err := e.graph.ReceiveBlock(ctx, appgraph.RemoteBlockInput{URI: uri + "-z", BlockerAccountID: e.IDs.NewID(), BlockedAccountID: alice}); !errors.Is(err, appgraph.ErrAccountUnavailable) {
		t.Errorf("ReceiveBlock by a missing account = %v, want ErrAccountUnavailable", err)
	}

	// A local account blocks a remote one; the block ends their follows.
	if rel := e.block(t, carol, bob); !rel.Blocking || rel.FollowedBy != graph.StateNone {
		t.Errorf("Block(carol, bob) = %+v, want blocking without follows", rel)
	}
	hs := e.blockHistories(t, carol, bob)
	if len(hs) != 1 {
		t.Fatalf("blocks of bob by carol = %+v, want 1", hs)
	}
	got, err := e.graph.FindBlock(ctx, hs[0].Block.ID)
	if err != nil || got != hs[0].Block || got.URI != graph.BlockURI(testkit.ContractHost, got.ID) {
		t.Errorf("FindBlock = %+v, %v; want %+v with its local URI", got, err, hs[0].Block)
	}
	if _, err := e.graph.FindBlock(ctx, e.IDs.NewID()); !errors.Is(err, appgraph.ErrNotFound) {
		t.Errorf("FindBlock(missing) = %v, want ErrNotFound", err)
	}
}
