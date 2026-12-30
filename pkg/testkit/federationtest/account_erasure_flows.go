// SPDX-License-Identifier: AGPL-3.0-only

package federationtest

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appcontent "github.com/mycroblog/my/internal/app/content"
	appfederation "github.com/mycroblog/my/internal/app/federation"
	appgraph "github.com/mycroblog/my/internal/app/graph"
	appidentity "github.com/mycroblog/my/internal/app/identity"
	"github.com/mycroblog/my/internal/app/media"
	appnotification "github.com/mycroblog/my/internal/app/notification"
	apptimeline "github.com/mycroblog/my/internal/app/timeline"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/account"
	"github.com/mycroblog/my/internal/domain/content"
	"github.com/mycroblog/my/internal/domain/identity"
	"github.com/mycroblog/my/internal/domain/timeline"
	"github.com/mycroblog/my/pkg/testkit"
	"github.com/mycroblog/my/pkg/testkit/contenttest"
)

// AccountErasureHarness is one database under test for the erasure of deleted accounts: the
// harness of the retention contract, with its Rows, and the modules' erasure repositories on the
// same database.
type AccountErasureHarness struct {
	RetentionHarness
	AccountErasure      appaccount.ErasureRepository
	IdentityErasure     appidentity.ErasureRepository
	ContentErasure      appcontent.ErasureRepository
	GraphErasure        appgraph.ErasureRepository
	TimelineErasure     apptimeline.ErasureRepository
	NotificationErasure appnotification.ErasureRepository
}

// AccountErasureFactory returns a harness on a new, empty database whose UnitOfWork uses opts.
// The factory registers the cleanup of everything it creates with t.Cleanup.
type AccountErasureFactory func(t *testing.T, opts uow.Options) AccountErasureHarness

// AccountErasureFlows verifies the erasure of deleted local accounts with the real
// modules, the flows of ADR-0153 §1, which internal/flowtest/federation runs once on SQLite
// (AccountErasureContract checks the erasure repositories' methods on every adapter): an account deleted longer than the delay ago, without
// a retention hold, loses its personal data (profile, keys, email addresses, credentials,
// sessions, preferences, statuses, favourites, bookmarks, boosts, follows, mutes, domain mutes, uploads,
// notifications, timeline rows, lists and their membership in others' lists) while its row, URI, domain, username, and lifecycle stay; its
// statuses become deletions with origin account_deletion, the other accounts' counters lose it,
// and a status that the moderation records need keeps its rows until they are gone, after which
// the account is recorded as erased once. A remote account deleted on its server is erased the same
// way, with the statuses that local accounts bookmarked or replied to, and does not come back.
func AccountErasureFlows(t *testing.T, newHarness AccountErasureFactory) {
	t.Helper()
	cases := []struct {
		name string
		run  func(t *testing.T, e *erasureEnv)
	}{
		{"ErasesDeletedAccounts", erasureErasesDeletedAccounts},
		{"WaitsForTheDelayAndHolds", erasureWaits},
		{"ErasesDeletedRemoteActors", erasureErasesRemoteActors},
		{"RemoteActorsWaitForTheDelayAndHolds", erasureRemoteActorsWait},
		{"ErasedRemoteActorsDoNotComeBack", erasureRemoteActorsStayErased},
		{"DisablesAndBlanksOwnedOAuthClients", erasureBlanksOwnedOAuthClients},
		{"PurgesSensitivityOverrides", erasurePurgesSensitivityOverrides},
		{"ErasesTheLastUseOfTokenFamilies", erasureErasesTokenFamilyLastUse},
		{"PurgesExpiredAuthRecords", authRecordsPurged},
		{"PurgesExpiredUserTokensInBatches", authRecordsPurgedInBatches},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { tc.run(t, newErasureEnv(t, newHarness)) })
	}
}

type erasureEnv struct {
	*retentionEnv
	eh    AccountErasureHarness
	blobs *testkit.MemoryBlobStore
	media *appcontent.MediaService
}

func newErasureEnv(t *testing.T, newHarness AccountErasureFactory) *erasureEnv {
	t.Helper()
	var eh AccountErasureHarness
	re := newRetentionEnv(t, func(t *testing.T, opts uow.Options) RetentionHarness {
		eh = newHarness(t, opts)
		return eh.RetentionHarness
	})
	blobs := testkit.NewMemoryBlobStore(re.Clock)
	svc := appcontent.NewMediaService(appcontent.MediaDeps{
		UnitOfWork: eh.UnitOfWork, Repository: eh.Media, Blobs: blobs, Processor: testkit.FakeMediaProcessor{},
		Jobs: &contenttest.RecordingJobs{}, Clock: re.Clock, IDs: re.IDs, Limits: media.Limits{MaxBytes: 1 << 20},
	})
	return &erasureEnv{retentionEnv: re, eh: eh, blobs: blobs, media: svc}
}

// upload uploads and processes an image of the account and returns its media file ID.
func (e *erasureEnv) upload(t *testing.T, accountID string) string {
	t.Helper()
	m, err := e.media.Upload(t.Context(), appcontent.UploadInput{OwnerAccountID: accountID, Content: bytes.NewReader(testkit.FixturePNG(4, 3, false))})
	if err != nil {
		t.Fatalf("Upload = %v", err)
	}
	if res := e.media.Process(t.Context(), m.File.ID, ""); !res.IsDone() {
		t.Fatalf("Process = %+v, want Done", res)
	}
	return m.File.ID
}

// blobsOf returns the number of blobs of a media file.
func (e *erasureEnv) blobsOf(mediaID string) int {
	n := 0
	for _, k := range e.blobs.Keys() {
		if strings.Contains(k, mediaID) {
			n++
		}
	}
	return n
}

// stubHolds stands in for the moderation module's retention holds.
type stubHolds []string

// HeldAccountIDs implements appaccount.HeldAccounts.
func (s stubHolds) HeldAccountIDs(context.Context) ([]string, error) { return s, nil }

// eraser returns the erasure with the evidence and holds of moderation, batch rows per
// statement.
func (e *erasureEnv) eraser(evidence appcontent.RetainedStatuses, holds appaccount.HeldAccounts, batch int) *appaccount.Eraser {
	u := e.eh.UnitOfWork
	notifications := appnotification.NewEraser(u, e.eh.NotificationErasure)
	return appaccount.NewEraser(appaccount.ErasureDeps{
		UnitOfWork: u, Repository: e.eh.AccountErasure, Holds: holds, Clock: e.Clock, Batch: batch,
		Erasers: []appaccount.DataEraser{
			appcontent.NewStatusEraser(appcontent.ErasureDeps{
				UnitOfWork: u, Repository: e.eh.Statuses, Erasure: e.eh.ContentErasure, Notifications: notifications,
				Evidence: evidence, Clock: e.Clock,
			}),
			appcontent.NewInteractionEraser(u, e.eh.ContentErasure),
			appgraph.NewEraser(u, e.eh.Graph, e.eh.GraphErasure, e.Clock),
			apptimeline.NewEraser(u, e.eh.TimelineErasure),
			notifications,
			appcontent.NewMediaEraser(appcontent.MediaErasureDeps{UnitOfWork: u, Repository: e.eh.Media, Blobs: e.blobs}),
			appidentity.NewEraser(u, e.eh.IdentityErasure, e.Clock, e.IDs),
		},
	})
}

// run runs the erasure to the end of its run and returns how many accounts it erased.
func (e *erasureEnv) run(t *testing.T, er *appaccount.Eraser) int {
	t.Helper()
	total, after := 0, appaccount.ErasureCursor{}
	for range 100 {
		res, err := er.Run(t.Context(), after)
		if err != nil {
			t.Fatalf("Run(%+v) = %v", after, err)
		}
		total += res.Erased
		if !res.More {
			return total
		}
		after = res.Next
	}
	t.Fatal("the erasure did not reach the end")
	return total
}

// deleteAccount schedules the deletion of the account now and runs the deletion job.
func (e *erasureEnv) deleteAccount(t *testing.T, accountID string) {
	t.Helper()
	ctx := t.Context()
	err := e.h.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		return e.Accounts.ScheduleDeletionByModeration(ctx, tx, accountID, testkit.NamedID("action-ban"), e.Clock.Now())
	})
	if err != nil {
		t.Fatalf("ScheduleDeletionByModeration = %v", err)
	}
	if n, err := e.Accounts.ExecuteDueDeletions(ctx); err != nil || n != 1 {
		t.Fatalf("ExecuteDueDeletions = %d, %v; want 1", n, err)
	}
}

// rows fails unless the table has want rows whose column is value.
func (e *erasureEnv) rows(t *testing.T, table, column, value string, want int) {
	t.Helper()
	if got := e.eh.Rows(t, table, column, value); got != want {
		t.Errorf("%s rows with %s = %s: %d, want %d", table, column, value, got, want)
	}
}

func (e *erasureEnv) postAs(t *testing.T, authorID, text string) content.Status {
	t.Helper()
	p, err := e.content.Create(t.Context(), appcontent.CreateInput{
		AuthorAccountID: authorID, TextInput: appcontent.TextInput{Text: text}, Visibility: content.VisibilityPublic,
	})
	if err != nil {
		t.Fatalf("Create(%q) = %v", text, err)
	}
	return p.Status
}

func erasureErasesDeletedAccounts(t *testing.T, e *erasureEnv) {
	ctx := t.Context()
	alice := e.SessionUser(t)
	aliceID, userID := alice.AccountID, alice.User.ID
	e.SignIn(t, appidentity.SignInInput{})
	e.EnableTOTP(t, alice)
	e.RegisterPasskey(t, userID, "phone")
	bob := e.user(t, "bob")
	carol := e.actor(t, "https://remote.example/users/carol")

	plain := e.postAs(t, aliceID, "plain")
	reported := e.postAs(t, aliceID, "reported")
	gone := e.postAs(t, aliceID, "deleted by alice")
	if _, err := e.content.Delete(ctx, aliceID, gone.ID); err != nil {
		t.Fatalf("Delete = %v", err)
	}
	bobs := e.postAs(t, bob, "bob's")
	aliceUpload, bobUpload := e.upload(t, aliceID), e.upload(t, bob)
	// Bob interacts with alice's statuses, alice with bob's.
	if _, err := e.interactions.Favourite(ctx, bob, plain.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.interactions.Bookmark(ctx, bob, plain.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.interactions.Boost(ctx, bob, plain.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.interactions.Favourite(ctx, aliceID, bobs.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.interactions.Boost(ctx, aliceID, bobs.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.interactions.Bookmark(ctx, aliceID, bobs.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.interactions.Pin(ctx, aliceID, plain.ID); err != nil {
		t.Fatal(err)
	}
	// Carol reacts to alice's status, alice to bob's (as the reaction command of a local account
	// records it: the row and its event).
	if _, err := e.interactions.RecordRemoteReaction(ctx, appcontent.RemoteReactionInput{
		URI: "https://remote.example/users/carol/reactions/1", AccountID: carol, StatusID: plain.ID,
		Emoji: appcontent.RemoteReactionEmoji{Unicode: "👍"},
	}); err != nil {
		t.Fatal(err)
	}
	err := e.h.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		r := content.Reaction{
			ID: e.IDs.NewID(), AccountID: aliceID, StatusID: bobs.ID, Emoji: content.ReactionEmoji{Unicode: "🎉"},
			URI: "https://" + testkit.ContractHost + "/ap/activities/alice-reaction", CreatedAt: e.Clock.Now(),
		}
		if _, err := e.rh.Interactions.InsertReaction(ctx, tx, r); err != nil {
			return err
		}
		return tx.Emit(ctx, appcontent.Reacted{Reaction: r, Status: appcontent.RefOf(bobs)})
	})
	if err != nil {
		t.Fatal(err)
	}
	e.rows(t, "status_reaction_counts", "status_id", bobs.ID, 1)
	if _, err := e.graph.Follow(ctx, bob, aliceID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.graph.Follow(ctx, aliceID, bob); err != nil {
		t.Fatal(err)
	}
	e.follow(t, aliceID, carol)
	if _, err := e.graph.Mute(ctx, aliceID, bob, appgraph.MuteInput{}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.graph.MuteDomain(ctx, aliceID, "muted.example"); err != nil {
		t.Fatal(err)
	}
	e.rows(t, "feed_domain_mutes", "viewer_account_id", aliceID, 1)
	e.rows(t, "notification_domain_exclusions", "viewer_account_id", aliceID, 1)
	if c, _ := e.graph.Counters(ctx, bob); c.FollowersCount != 1 || c.FollowingCount != 1 {
		t.Fatalf("bob's counters before = %+v", c)
	}
	e.rows(t, "notifications", "recipient_account_id", aliceID, 4) // bob's follow, favourite, boost; carol's reaction
	e.rows(t, "notifications", "source_account_id", aliceID, 4)    // alice's follow, favourite, boost, reaction
	carolActor, err := e.Accounts.FindByID(ctx, carol)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.Accounts.AddAlias(ctx, aliceID, carolActor); err != nil {
		t.Fatal(err)
	}
	e.rows(t, "account_aliases", "account_id", aliceID, 1)
	err = e.h.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		return e.h.Accounts.UpsertLinkVerification(ctx, tx, account.LinkVerification{AccountID: aliceID, URL: "https://alice.example", CheckedAt: e.Clock.Now()})
	})
	if err != nil {
		t.Fatal(err)
	}
	e.rows(t, "account_link_verifications", "account_id", aliceID, 1)
	// Alice lists bob, and bob lists alice (rows as the commands of lists write them).
	aliceList, bobList := e.IDs.NewID(), e.IDs.NewID()
	if feeds, ok := e.eh.TimelineErasure.(apptimeline.Repository); ok {
		err := e.h.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
			for _, m := range []apptimeline.ListMember{
				{ListID: aliceList, OwnerAccountID: aliceID, MemberAccountID: bob},
				{ListID: bobList, OwnerAccountID: bob, MemberAccountID: aliceID},
			} {
				l := apptimeline.List{ID: m.ListID, OwnerAccountID: m.OwnerAccountID, Name: "friends", CreatedAt: e.Clock.Now()}
				if err := feeds.InsertList(ctx, tx, l); err != nil {
					return err
				}
				m.AddedAt = e.Clock.Now()
				if _, err := feeds.InsertListMember(ctx, tx, m); err != nil {
					return err
				}
			}
			// Alice follows two hashtags.
			for range 2 {
				if _, err := feeds.InsertTagFollow(ctx, tx, apptimeline.TagFollow{AccountID: aliceID, TagID: e.IDs.NewID(), FollowedAt: e.Clock.Now()}); err != nil {
					return err
				}
			}
			// Alice keeps two keyword filters.
			for range 2 {
				f := timeline.KeywordFilter{
					ID: e.IDs.NewID(), AccountID: aliceID, Title: "spoilers", Action: timeline.FilterWarn,
					Contexts: []timeline.FilterContext{timeline.FilterContextHome},
					Words:    []timeline.FilterWord{{Word: "Spoiler", Normalized: "spoiler"}}, CreatedAt: e.Clock.Now(),
				}
				if err := feeds.InsertKeywordFilter(ctx, tx, f); err != nil {
					return err
				}
			}
			// Alice features two hashtags.
			return feeds.ReplaceFeaturedTags(ctx, tx, aliceID, []apptimeline.FeaturedTagRow{
				{AccountID: aliceID, TagID: e.IDs.NewID(), Ordinal: 1, FeaturedAt: e.Clock.Now()},
				{AccountID: aliceID, TagID: e.IDs.NewID(), Ordinal: 2, FeaturedAt: e.Clock.Now()},
			})
		})
		if err != nil {
			t.Fatal(err)
		}
	} else {
		t.Fatal("the timeline erasure repository is no timeline.Repository")
	}
	e.rows(t, "lists", "owner_account_id", aliceID, 1)
	e.rows(t, "list_members", "member_account_id", aliceID, 1)
	e.rows(t, "feed_tag_follows", "account_id", aliceID, 2)
	e.rows(t, "keyword_filters", "account_id", aliceID, 2)
	e.rows(t, "featured_tags", "account_id", aliceID, 2)

	e.deleteAccount(t, aliceID)
	e.Clock.Advance(appaccount.ErasureDelay)
	evidence := stubEvidence{statuses: map[string]bool{reported.ID: true}}
	// Batches of one row exercise the continuation of every eraser.
	if n := e.run(t, e.eraser(evidence, nil, 1)); n != 0 {
		t.Errorf("erased %d accounts while evidence stays, want 0", n)
	}

	// The account itself stays, without a profile or keys.
	actor, err := e.Accounts.FindByID(ctx, aliceID)
	if err != nil {
		t.Fatalf("FindByID = %v", err)
	}
	if actor.Profile != nil || len(actor.Keys) != 0 || actor.Local == nil || actor.Local.Username != "alice" ||
		actor.Lifecycle.State != account.StateDeleted || actor.Account.URI == "" {
		t.Errorf("erased actor = %+v, want the account, its username, and its lifecycle only", actor)
	}
	for _, table := range []string{"account_profile_revisions", "account_profile_heads", "account_keys", "account_aliases", "account_link_verifications", "follow_counters",
		"account_post_counters", "local_post_counters", "mutes", "account_domain_mutes", "favourites", "reactions", "bookmarks", "status_pins",
		"notification_read_markers"} {
		e.rows(t, table, "account_id", aliceID, 0)
	}
	for _, table := range []string{"user_email_addresses", "user_primary_emails", "password_credentials", "sessions",
		"user_preferences", "user_role_badge_displays", "user_time_zones", "user_registration_states", "registration_applications", "totp_enrollments", "passkey_credentials"} {
		e.rows(t, table, "user_id", userID, 0)
	}
	e.rows(t, "local_accounts", "account_id", aliceID, 1)
	e.rows(t, "accounts", "id", aliceID, 1)
	e.rows(t, "users", "id", userID, 1)
	e.rows(t, "account_lifecycle_events", "account_id", aliceID, 2)
	e.rows(t, "follows", "follower_account_id", aliceID, 0)
	e.rows(t, "follows", "followee_account_id", aliceID, 0)
	e.rows(t, "follow_edges", "follower_account_id", aliceID, 0)
	e.rows(t, "follow_edges", "followee_account_id", aliceID, 0)
	e.rows(t, "feed_follow_edges", "follower_account_id", aliceID, 0)
	e.rows(t, "feed_follow_edges", "followee_account_id", aliceID, 0)
	e.rows(t, "feed_tag_follows", "account_id", aliceID, 0)
	e.rows(t, "keyword_filters", "account_id", aliceID, 0)
	e.rows(t, "featured_tags", "account_id", aliceID, 0)
	e.rows(t, "mutes", "target_account_id", aliceID, 0)
	e.rows(t, "feed_exclusions", "viewer_account_id", aliceID, 0)
	e.rows(t, "feed_domain_mutes", "viewer_account_id", aliceID, 0)
	// Alice's list goes with its name and members, and she leaves bob's list, which stays.
	e.rows(t, "lists", "owner_account_id", aliceID, 0)
	e.rows(t, "list_names", "list_id", aliceList, 0)
	e.rows(t, "list_members", "owner_account_id", aliceID, 0)
	e.rows(t, "list_members", "member_account_id", aliceID, 0)
	e.rows(t, "lists", "owner_account_id", bob, 1)
	e.rows(t, "list_names", "list_id", bobList, 1)
	e.rows(t, "notification_domain_exclusions", "viewer_account_id", aliceID, 0)
	e.rows(t, "boosts", "booster_account_id", aliceID, 0)
	e.rows(t, "boost_edges", "booster_account_id", aliceID, 0)
	e.rows(t, "feed_entries", "author_account_id", aliceID, 0)
	e.rows(t, "notifications", "recipient_account_id", aliceID, 0)
	e.rows(t, "notifications", "source_account_id", aliceID, 0)
	e.rows(t, "notifications", "status_id", plain.ID, 0)
	e.rows(t, "local_statuses", "author_account_id", aliceID, 1) // the reported one
	// Alice's uploads go with their blobs; bob's stay.
	e.rows(t, "media_files", "owner_account_id", aliceID, 0)
	for _, table := range []string{"uploaded_media", "media_processing_results"} {
		e.rows(t, table, "media_id", aliceUpload, 0)
	}
	if n := e.blobsOf(aliceUpload); n != 0 {
		t.Errorf("alice's upload kept %d blobs", n)
	}
	e.rows(t, "media_files", "owner_account_id", bob, 1)
	if n := e.blobsOf(bobUpload); n != 3 {
		t.Errorf("bob's upload has %d blobs, want its 3 variants", n)
	}

	// The statuses are deletions; the reported one keeps its rows for now.
	for _, st := range []content.Status{plain, gone} {
		if e.stored(t, st.URI) {
			t.Errorf("status %q is still stored", st.URI)
		}
		e.rows(t, "status_revisions", "status_id", st.ID, 0)
		e.rows(t, "boosts", "status_id", st.ID, 0)
		e.rows(t, "favourites", "status_id", st.ID, 0)
		e.rows(t, "reactions", "status_id", st.ID, 0)
		e.rows(t, "status_reaction_counts", "status_id", st.ID, 0)
		e.rows(t, "bookmarks", "status_id", st.ID, 0)
	}
	if d, err := e.eh.Statuses.FindDeletion(ctx, plain.ID); err != nil || d.Origin != content.DeletedByAccountDeletion {
		t.Errorf("FindDeletion(plain) = %+v, %v; want origin account_deletion", d, err)
	}
	if d, err := e.eh.Statuses.FindDeletion(ctx, gone.ID); err != nil || d.Origin != content.DeletedByAuthor {
		t.Errorf("FindDeletion(gone) = %+v, %v; want the author's deletion", d, err)
	}
	if !e.stored(t, reported.URI) {
		t.Errorf("reported status is gone, want its rows kept")
	}
	if d, err := e.eh.Statuses.FindDeletion(ctx, reported.ID); err != nil || d.Origin != content.DeletedByAccountDeletion {
		t.Errorf("FindDeletion(reported) = %+v, %v; want origin account_deletion", d, err)
	}

	// Bob loses alice's follows and interactions.
	if c, _ := e.graph.Counters(ctx, bob); c.FollowersCount != 0 || c.FollowingCount != 0 {
		t.Errorf("bob's follow counters = %+v, want none", c)
	}
	if c, _ := e.interactions.Counters(ctx, bobs.ID); c.FavouritesCount != 0 || c.BoostsCount != 0 {
		t.Errorf("bob's status counters = %+v, want none", c)
	}
	e.rows(t, "status_reaction_counts", "status_id", bobs.ID, 0)
	if erased, err := e.eh.AccountErasure.AccountErased(ctx, aliceID); err != nil || erased {
		t.Errorf("AccountErased while evidence stays = %v, %v; want false", erased, err)
	}

	// Once the records are gone, so is the reported status, and the account is erased once.
	if n := e.run(t, e.eraser(stubEvidence{}, nil, 0)); n != 1 {
		t.Errorf("erased %d accounts, want 1", n)
	}
	if e.stored(t, reported.URI) {
		t.Errorf("reported status is still stored")
	}
	e.rows(t, "local_statuses", "author_account_id", aliceID, 0)
	if erased, err := e.eh.AccountErasure.AccountErased(ctx, aliceID); err != nil || !erased {
		t.Errorf("AccountErased = %v, %v; want true", erased, err)
	}
	if n := e.run(t, e.eraser(stubEvidence{}, nil, 0)); n != 0 {
		t.Errorf("erased %d accounts again, want 0", n)
	}
	// Bob is untouched.
	if _, err := e.Accounts.FindByID(ctx, bob); err != nil {
		t.Errorf("FindByID(bob) = %v", err)
	}
	if !e.stored(t, bobs.URI) {
		t.Errorf("bob's status is gone")
	}
}

func erasureWaits(t *testing.T, e *erasureEnv) {
	ctx := t.Context()
	alice, bob := e.user(t, "alice"), e.user(t, "bob")
	e.postAs(t, alice, "alice's")
	e.postAs(t, bob, "bob's")
	e.deleteAccount(t, alice)
	profile := func(id string) bool {
		t.Helper()
		a, err := e.Accounts.FindByID(ctx, id)
		if err != nil {
			t.Fatalf("FindByID = %v", err)
		}
		return a.Profile != nil
	}
	// Within the delay, the Delete of the actor still needs the account's keys and follows.
	e.Clock.Advance(appaccount.ErasureDelay - time.Minute)
	if n := e.run(t, e.eraser(nil, nil, 0)); n != 0 || !profile(alice) {
		t.Errorf("erased %d accounts within the delay, want 0", n)
	}
	e.Clock.Advance(time.Minute)
	// A retention hold stops the erasure.
	if n := e.run(t, e.eraser(nil, stubHolds{alice}, 0)); n != 0 || !profile(alice) {
		t.Errorf("erased %d held accounts, want 0", n)
	}
	if n := e.run(t, e.eraser(nil, nil, 0)); n != 1 || profile(alice) {
		t.Errorf("erased %d accounts, want 1", n)
	}
	// An account that is not deleted is never erased.
	if !profile(bob) {
		t.Error("bob's profile is gone")
	}
}

// markRemoteDeleted records that the remote account was deleted on its server.
func (e *erasureEnv) markRemoteDeleted(t *testing.T, accountID string) {
	t.Helper()
	ctx := t.Context()
	if err := e.h.UnitOfWork.Tx(ctx, func(tx uow.Tx) error { return e.Accounts.MarkRemoteDeleted(ctx, tx, accountID) }); err != nil {
		t.Fatalf("MarkRemoteDeleted = %v", err)
	}
}

func erasureErasesRemoteActors(t *testing.T, e *erasureEnv) {
	ctx := t.Context()
	const alice = "https://remote.example/users/alice"
	statuses, reader, _ := e.referencedStatuses(t)
	aliceID := statuses["unrelated"].AuthorAccountID
	own := e.postAs(t, reader, "the reader's")
	attached := e.note(t, alice, alice+"/notes/attached", time.Hour, map[string]any{
		"attachment": []any{map[string]any{"type": "Document", "mediaType": "image/png", "url": "https://remote.example/files/a.png"}},
	})
	reported := e.note(t, alice, alice+"/notes/reported", time.Hour, map[string]any{
		"attachment": []any{map[string]any{"type": "Document", "mediaType": "image/png", "url": "https://remote.example/files/reported.png"}},
	})
	statuses["attached"] = attached
	// She favourites a status of the reader and follows them.
	if _, err := e.interactions.RecordRemoteReaction(ctx, appcontent.RemoteReactionInput{
		URI: alice + "/reactions/1", AccountID: aliceID, StatusID: own.ID, Emoji: appcontent.RemoteReactionEmoji{Unicode: "👍"},
	}); err != nil {
		t.Fatalf("RecordRemoteReaction = %v", err)
	}
	e.follow(t, aliceID, reader)
	if err := e.h.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		return e.h.Accounts.UpsertHandle(ctx, tx, account.Handle{AccountID: aliceID, Username: "alice", UsernameNormalized: "alice", Domain: "remote.example"})
	}); err != nil {
		t.Fatalf("UpsertHandle = %v", err)
	}
	e.rows(t, "remote_account_heads", "account_id", aliceID, 1)
	e.rows(t, "remote_media", "owner_account_id", aliceID, 2)

	e.markRemoteDeleted(t, aliceID)
	e.Clock.Advance(appaccount.ErasureDelay)

	// A status that the moderation records need keeps its rows and its attachment until they go.
	if n := e.run(t, e.eraser(stubEvidence{statuses: map[string]bool{reported.ID: true}}, nil, 2)); n != 0 {
		t.Errorf("erased %d accounts while evidence stays, want 0", n)
	}
	if !e.stored(t, reported.URI) {
		t.Errorf("the reported status is gone, want its rows kept")
	}
	e.rows(t, "remote_media", "owner_account_id", aliceID, 1)
	if erased, err := e.eh.AccountErasure.AccountErased(ctx, aliceID); err != nil || erased {
		t.Errorf("AccountErased while evidence stays = %v, %v; want false", erased, err)
	}

	if n := e.run(t, e.eraser(stubEvidence{}, nil, 2)); n != 1 {
		t.Errorf("erased %d accounts, want 1", n)
	}
	statuses["reported"] = reported
	for name, st := range statuses {
		if e.stored(t, st.URI) {
			t.Errorf("status %q is still stored", name)
		}
		e.rows(t, "status_revisions", "status_id", st.ID, 0)
		e.rows(t, "boosts", "status_id", st.ID, 0)
		e.rows(t, "favourites", "status_id", st.ID, 0)
		e.rows(t, "bookmarks", "status_id", st.ID, 0)
		if d, err := e.eh.Statuses.FindDeletion(ctx, st.ID); err != nil || d.Origin != content.DeletedByAccountDeletion {
			t.Errorf("FindDeletion(%s) = %+v, %v; want origin account_deletion", name, d, err)
		}
	}
	for _, table := range []string{"account_profile_revisions", "account_profile_heads", "account_keys", "account_handles",
		"remote_account_snapshots", "remote_account_heads", "remote_account_handle_verifications", "reactions", "follow_counters", "account_post_counters"} {
		e.rows(t, table, "account_id", aliceID, 0)
	}
	e.rows(t, "remote_media", "owner_account_id", aliceID, 0)
	e.rows(t, "media_files", "owner_account_id", aliceID, 0)
	e.rows(t, "follows", "follower_account_id", aliceID, 0)
	e.rows(t, "follows", "followee_account_id", aliceID, 0)
	e.rows(t, "feed_entries", "author_account_id", aliceID, 0)
	e.rows(t, "feed_entries", "original_author_account_id", aliceID, 0)
	e.rows(t, "notifications", "source_account_id", aliceID, 0)

	// The row, its URI, and the lifecycle stay; the actor reads as deleted.
	e.rows(t, "accounts", "id", aliceID, 1)
	e.rows(t, "remote_accounts", "account_id", aliceID, 1)
	e.rows(t, "account_lifecycle_events", "account_id", aliceID, 1)
	actor, err := e.Accounts.FindByURI(ctx, alice)
	if err != nil || !actor.Deleted() || actor.Profile != nil || len(actor.Keys) != 0 || actor.Handle != nil {
		t.Errorf("erased actor = %+v, %v; want the account and its lifecycle only", actor, err)
	}

	// The reader keeps their own and loses the counts of hers.
	if !e.stored(t, own.URI) {
		t.Errorf("the reader's status is gone")
	}
	e.rows(t, "status_reaction_counts", "status_id", own.ID, 0)
	if c, _ := e.graph.Counters(ctx, reader); c.FollowersCount != 0 || c.FollowingCount != 0 {
		t.Errorf("the reader's follow counters = %+v, want none", c)
	}
	if erased, err := e.eh.AccountErasure.AccountErased(ctx, aliceID); err != nil || !erased {
		t.Errorf("AccountErased = %v, %v; want true", erased, err)
	}
	if n := e.run(t, e.eraser(stubEvidence{}, nil, 2)); n != 0 {
		t.Errorf("erased %d accounts again, want 0", n)
	}
	// The reader's own account is untouched.
	if a, err := e.Accounts.FindByID(ctx, reader); err != nil || a.Profile == nil || a.Handle == nil {
		t.Errorf("FindByID(reader) = %+v, %v", a, err)
	}
}

func erasureRemoteActorsWait(t *testing.T, e *erasureEnv) {
	ctx := t.Context()
	const alice = "https://remote.example/users/alice"
	aliceID := e.actor(t, alice)
	reader := e.user(t, "reader")
	e.follow(t, reader, aliceID)
	note := e.note(t, alice, alice+"/notes/1", time.Hour, nil)
	profile := func() bool {
		t.Helper()
		a, err := e.Accounts.FindByID(ctx, aliceID)
		if err != nil {
			t.Fatalf("FindByID = %v", err)
		}
		return a.Profile != nil
	}
	// A remote account that is not deleted is never erased.
	e.Clock.Advance(2 * appaccount.ErasureDelay)
	if n := e.run(t, e.eraser(nil, nil, 0)); n != 0 || !profile() {
		t.Errorf("erased %d accounts that are not deleted, want 0", n)
	}
	e.markRemoteDeleted(t, aliceID)
	e.Clock.Advance(appaccount.ErasureDelay - time.Minute)
	if n := e.run(t, e.eraser(nil, nil, 0)); n != 0 || !profile() || !e.stored(t, note.URI) {
		t.Errorf("erased %d accounts within the delay, want 0", n)
	}
	e.Clock.Advance(time.Minute)
	if n := e.run(t, e.eraser(nil, stubHolds{aliceID}, 0)); n != 0 || !profile() || !e.stored(t, note.URI) {
		t.Errorf("erased %d held accounts, want 0", n)
	}
	if n := e.run(t, e.eraser(nil, nil, 0)); n != 1 || profile() || e.stored(t, note.URI) {
		t.Errorf("erased %d accounts, want 1", n)
	}
}

func erasureRemoteActorsStayErased(t *testing.T, e *erasureEnv) {
	ctx := t.Context()
	const alice = "https://remote.example/users/alice"
	aliceID := e.actor(t, alice)
	reader := e.user(t, "reader")
	e.follow(t, reader, aliceID)
	e.note(t, alice, alice+"/notes/1", time.Hour, nil)
	create := func(id string) []byte {
		return remoteActivity(t, "Create", id+"/activity", alice, remoteNote(id, alice, remoteNow.Add(-time.Hour), nil))
	}
	e.markRemoteDeleted(t, aliceID)

	// Before the erasure, nothing new of the actor is stored.
	e.expect(t, create(alice+"/notes/2"), appfederation.InboxDropped)
	if e.stored(t, alice+"/notes/2") {
		t.Errorf("a post of the deleted actor was stored")
	}
	e.Clock.Advance(appaccount.ErasureDelay)
	if n := e.run(t, e.eraser(nil, nil, 0)); n != 1 {
		t.Fatalf("erased %d accounts, want 1", n)
	}

	// After it, its activities bring nothing back.
	e.expect(t, create(alice+"/notes/3"), appfederation.InboxDropped)
	e.rows(t, "statuses", "author_account_id", aliceID, 0)
	for _, table := range []string{"account_profile_revisions", "account_handles", "remote_account_snapshots", "remote_account_heads"} {
		e.rows(t, table, "account_id", aliceID, 0)
	}
	if erased, err := e.eh.AccountErasure.AccountErased(ctx, aliceID); err != nil || !erased {
		t.Errorf("AccountErased = %v, %v; want true", erased, err)
	}
}

// erasureBlanksOwnedOAuthClients checks that the erasure of a client's owner removes its name and
// website, with those of its revisions, and disables it, which stops the tokens other users gave it.
func erasureBlanksOwnedOAuthClients(t *testing.T, e *erasureEnv) {
	ctx := t.Context()
	client := e.ThirdPartyApp(t)
	tokens := e.AppTokensFor(t, e.Register(t, "user").User.ID)
	revision := identity.OAuthClientRevision{
		ID: e.IDs.NewID(), ClientID: client.ID, Name: "Renamed", Website: "https://renamed.example/", Scope: client.Scope, RevisedAt: e.Clock.Now(),
	}
	err := e.eh.UnitOfWork.Tx(ctx, func(tx uow.Tx) error { return e.H.Identity.InsertOAuthClientRevision(ctx, tx, revision) })
	if err != nil {
		t.Fatal(err)
	}
	eraser := appidentity.NewEraser(e.eh.UnitOfWork, e.eh.IdentityErasure, e.Clock, e.IDs)
	for range 2 { // safe to repeat
		if _, err := eraser.EraseAccountData(ctx, appaccount.ErasureTarget{UserID: client.OwnerUserID}, "", 0); err != nil {
			t.Fatalf("EraseAccountData = %v", err)
		}
	}
	got, err := e.H.Identity.FindOAuthClientByID(ctx, client.ID)
	if err != nil || got.Name != "" || got.Website != "" {
		t.Errorf("the erased owner's client = %+v, %v; want no name or website", got, err)
	}
	e.rows(t, "oauth_client_revisions", "name", "Renamed", 0)
	e.rows(t, "oauth_client_revisions", "website", "https://renamed.example/", 0)
	e.rows(t, "oauth_client_revisions", "oauth_client_id", client.ID, 1)
	e.rows(t, "oauth_client_disablements", "oauth_client_id", client.ID, 1)
	e.WantAccess(t, tokens.AccessToken, false, "a token given to the client of an erased owner")
}

// erasurePurgesSensitivityOverrides checks that a purged status leaves no sensitivity override.
func erasurePurgesSensitivityOverrides(t *testing.T, e *erasureEnv) {
	ctx := t.Context()
	st := e.postAs(t, e.user(t, "author"), "marked")
	err := e.eh.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		if err := e.eh.Statuses.InsertSensitivityOverride(ctx, tx, st.ID, e.IDs.NewID()); err != nil {
			return err
		}
		return e.rh.Retention.PurgeStatuses(ctx, tx, []string{st.ID})
	})
	if err != nil {
		t.Fatal(err)
	}
	e.rows(t, "status_sensitivity_overrides", "status_id", st.ID, 0)
}
