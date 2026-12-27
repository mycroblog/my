// SPDX-License-Identifier: AGPL-3.0-only

package graph

import (
	"context"
	"errors"
	"time"

	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/graph"
)

var (
	// ErrNotFound reports that no row matches a lookup, or that a command finds no follow or
	// follow request to act on.
	ErrNotFound = kernel.NotFound("graph: not found")
	// ErrAlreadyRecorded reports a second acceptance, rejection, or termination of one follow, or
	// a second retraction of one block.
	ErrAlreadyRecorded = errors.New("graph: the follow or block already has this event")
)

// Repository is the persistence port of the graph module: follows, blocks, mutes, and domain
// mutes. The database adapters implement it and pass graphtest.FollowRepositoryContract
// and graphtest.BlockRepositoryContract.
//
// Methods that take a uow.Tx run inside that transaction; the others read committed data outside
// any transaction. Lookups that find nothing return an error wrapping ErrNotFound.
type Repository interface {
	// Resources, events, and current values, written by commands.

	InsertFollow(ctx context.Context, tx uow.Tx, f graph.Follow) error
	// InsertAcceptance, InsertRejection, and InsertTermination fail with ErrAlreadyRecorded when
	// the follow already has an event of the same kind.
	InsertAcceptance(ctx context.Context, tx uow.Tx, a graph.Acceptance) error
	InsertRejection(ctx context.Context, tx uow.Tx, r graph.Rejection) error
	InsertTermination(ctx context.Context, tx uow.Tx, t graph.Termination) error
	UpsertPreferences(ctx context.Context, tx uow.Tx, p graph.Preferences) error
	// Follow returns a follow by ID.
	Follow(ctx context.Context, tx uow.Tx, id string) (graph.Follow, error)
	// FollowByURI returns the follow whose Follow activity has the IRI uri.
	FollowByURI(ctx context.Context, tx uow.Tx, uri string) (graph.Follow, error)
	// InsertResend records a Follow received again for an active follow, and reports false,
	// writing nothing, when its URI is already recorded.
	InsertResend(ctx context.Context, tx uow.Tx, r graph.Resend) (bool, error)
	// FollowByResendURI returns the follow that a Follow received again with the IRI uri names.
	FollowByResendURI(ctx context.Context, tx uow.Tx, uri string) (graph.Follow, error)
	// Preferences returns the preferences of a follow.
	Preferences(ctx context.Context, tx uow.Tx, followID string) (graph.Preferences, error)
	// LockPair serializes the transactions that follow or block between accountA and accountB
	// (in either order) until tx ends, so that a follow and a block of one pair never both
	// commit having missed each other. Adapters whose write transactions already serialize may
	// do nothing.
	LockPair(ctx context.Context, tx uow.Tx, accountA, accountB string) error
	InsertBlock(ctx context.Context, tx uow.Tx, b graph.Block) error
	// InsertBlocks is InsertBlock of each of bs, which share their CreatedAt, with one statement.
	InsertBlocks(ctx context.Context, tx uow.Tx, bs []graph.Block) error
	// InsertBlockRetraction fails with ErrAlreadyRecorded when the block is already retracted.
	InsertBlockRetraction(ctx context.Context, tx uow.Tx, r graph.BlockRetraction) error
	// Block returns a block by ID.
	Block(ctx context.Context, tx uow.Tx, id string) (graph.Block, error)
	// BlockByURI returns the block with an activity URI and its retraction, if any.
	BlockByURI(ctx context.Context, tx uow.Tx, uri string) (graph.BlockHistory, error)
	UpsertMute(ctx context.Context, tx uow.Tx, m graph.Mute) error
	// UpsertMutes is UpsertMute of each of ms, which share their target and CreatedAt, with one
	// statement.
	UpsertMutes(ctx context.Context, tx uow.Tx, ms []graph.Mute) error
	// ActiveMutesOfTargetTx returns, inside tx, the mutes of targetID by those of accountIDs that
	// have not expired at now, by account, as Mute reads one.
	ActiveMutesOfTargetTx(ctx context.Context, tx uow.Tx, targetID string, accountIDs []string, now time.Time) (map[string]graph.Mute, error)
	// DeleteMute deletes accountID's mute of targetAccountID and reports whether there was one.
	DeleteMute(ctx context.Context, tx uow.Tx, accountID, targetAccountID string) (bool, error)
	// DeleteExpiredMutes deletes at most limit mutes that have expired at now and returns them.
	DeleteExpiredMutes(ctx context.Context, tx uow.Tx, now time.Time, limit int) ([]graph.Mute, error)
	// Mute is FindMute inside tx.
	Mute(ctx context.Context, tx uow.Tx, accountID, targetAccountID string, now time.Time) (graph.Mute, error)
	// InsertDomainMute inserts a domain mute and reports false, writing nothing, when the
	// account already mutes the domain.
	InsertDomainMute(ctx context.Context, tx uow.Tx, m graph.DomainMute) (bool, error)
	// DeleteDomainMute deletes accountID's mute of domain and reports whether there was one.
	DeleteDomainMute(ctx context.Context, tx uow.Tx, accountID, domain string) (bool, error)
	// CountDomainMutes returns how many domains accountID mutes.
	CountDomainMutes(ctx context.Context, tx uow.Tx, accountID string) (int, error)
	// UpsertNote writes accountID's private note on n.TargetAccountID, replacing the one it had.
	UpsertNote(ctx context.Context, tx uow.Tx, n graph.Note) error
	// DeleteNote deletes accountID's note on targetAccountID and reports whether there was one.
	DeleteNote(ctx context.Context, tx uow.Tx, accountID, targetAccountID string) (bool, error)

	// Projections, written only by this module's projectors and rebuild.

	// Edge returns the edge from follower to followee.
	Edge(ctx context.Context, tx uow.Tx, followerAccountID, followeeAccountID string) (graph.Edge, error)
	// ListEdgesOf returns the edges into and out of an account, ordered by follower and followee.
	ListEdgesOf(ctx context.Context, tx uow.Tx, accountID string) ([]graph.Edge, error)
	// InsertEdge inserts an edge and reports false, writing nothing, when the pair already has one.
	InsertEdge(ctx context.Context, tx uow.Tx, e graph.Edge) (bool, error)
	// UpdateEdge replaces the state and since of the pair's edge when it belongs to e.FollowID
	// and is in state from, and reports whether it did.
	UpdateEdge(ctx context.Context, tx uow.Tx, e graph.Edge, from graph.State) (bool, error)
	// DeleteEdge deletes the pair's edge when it belongs to followID and is in state, and
	// reports whether it did.
	DeleteEdge(ctx context.Context, tx uow.Tx, followerAccountID, followeeAccountID, followID string, state graph.State) (bool, error)
	DeleteAllEdges(ctx context.Context, tx uow.Tx) error
	// AddCounters adds the deltas to an account's counters, creating the row from zero, and
	// deletes the row when both counters reach zero: no row means zero.
	AddCounters(ctx context.Context, tx uow.Tx, accountID string, followersDelta, followingDelta int64) error

	// The writes that end many follows at once (Service.SeverDirected), each as the write of one
	// follow above does for every follow it names, with one statement.

	// LockPairs is LockPair of each pair (as[i], bs[i]).
	LockPairs(ctx context.Context, tx uow.Tx, as, bs []string) error
	// ListEdgesOfAccounts is ListEdgesOf of each of ids, each edge once.
	ListEdgesOfAccounts(ctx context.Context, tx uow.Tx, ids []string) ([]graph.Edge, error)
	// ListEdgesBetween returns the edges between as[i] and bs[i], in either direction, ordered by
	// follower and followee.
	ListEdgesBetween(ctx context.Context, tx uow.Tx, as, bs []string) ([]graph.Edge, error)
	// FollowsByIDs returns the follows of ids that exist, by ID, as Follow returns one.
	FollowsByIDs(ctx context.Context, tx uow.Tx, ids []string) (map[string]graph.Follow, error)
	// InsertTerminations records the ends of the follows of followIDs with one reason and time.
	// It fails with ErrAlreadyRecorded when one of them has ended.
	InsertTerminations(ctx context.Context, tx uow.Tx, followIDs []string, reason graph.TerminationReason, at time.Time) error
	// DeleteEdgesOfFollows deletes the edge of each follow of edges, when it is in the state of
	// the edge given, and returns how many it deleted.
	DeleteEdgesOfFollows(ctx context.Context, tx uow.Tx, edges []graph.Edge) (int, error)
	// AddManyCounters is AddCounters of the deltas of many accounts, by account.
	AddManyCounters(ctx context.Context, tx uow.Tx, deltas map[string]CounterDelta) error

	// The writes and reads that start many follows at once (the migration of a moved account's
	// followers), each as those of one follow do for every follow it names, with one statement.

	// InsertFollows is InsertFollow of each of fs.
	InsertFollows(ctx context.Context, tx uow.Tx, fs []graph.Follow) error
	// UpsertManyPreferences is UpsertPreferences of each of ps.
	UpsertManyPreferences(ctx context.Context, tx uow.Tx, ps []graph.Preferences) error
	// InsertAutoAcceptances is InsertAcceptance of an automatic acceptance at at of each follow
	// of followIDs; it fails with ErrAlreadyRecorded when one is accepted.
	InsertAutoAcceptances(ctx context.Context, tx uow.Tx, followIDs []string, at time.Time) error
	// InsertEdges is InsertEdge of each of es, and returns how many it inserted.
	InsertEdges(ctx context.Context, tx uow.Tx, es []graph.Edge) (int, error)
	// PreferencesOf is Preferences of each follow of followIDs that has them, by follow.
	PreferencesOf(ctx context.Context, tx uow.Tx, followIDs []string) (map[string]graph.Preferences, error)
	// DomainMutersAmong returns those of accountIDs that mute any of domains, as MutesAnyDomain
	// tells of one.
	DomainMutersAmong(ctx context.Context, accountIDs, domains []string) (map[string]bool, error)
	// BlockEdgesWithTx reads inside tx the blocks between accountID and each of others: by other,
	// whether accountID blocks it (blocking) and whether it blocks accountID (blockedBy).
	BlockEdgesWithTx(ctx context.Context, tx uow.Tx, accountID string, others []string) (blocking, blockedBy map[string]bool, err error)
	// NotificationRelationsFromTx is NotificationRelationsTx of one recipient and many sources,
	// by source.
	NotificationRelationsFromTx(ctx context.Context, tx uow.Tx, recipientID string, sourceIDs []string, now time.Time) (NotificationRelations, error)
	UpsertCounters(ctx context.Context, tx uow.Tx, c graph.Counters) error
	DeleteAllCounters(ctx context.Context, tx uow.Tx) error
	// BlockEdge returns the edge from blocker to blocked.
	BlockEdge(ctx context.Context, tx uow.Tx, blockerAccountID, blockedAccountID string) (graph.BlockEdge, error)
	// InsertBlockEdge inserts an edge and reports false, writing nothing, when the pair already has one.
	InsertBlockEdge(ctx context.Context, tx uow.Tx, e graph.BlockEdge) (bool, error)
	// InsertBlockEdges is InsertBlockEdge of the edge of each of bs, and returns how many it
	// inserted.
	InsertBlockEdges(ctx context.Context, tx uow.Tx, bs []graph.Block) (int, error)
	// DeleteBlockEdge deletes the pair's edge when it belongs to blockID.
	DeleteBlockEdge(ctx context.Context, tx uow.Tx, blockerAccountID, blockedAccountID, blockID string) error
	DeleteAllBlockEdges(ctx context.Context, tx uow.Tx) error

	// Projection sources, in a stable order, for rebuilding the projections.

	// ListHistories returns every follow with its acceptance, rejection, and termination,
	// ordered by follow ID.
	ListHistories(ctx context.Context, tx uow.Tx) ([]graph.History, error)
	// ListBlockHistories returns every block with its retraction, ordered by block ID.
	ListBlockHistories(ctx context.Context, tx uow.Tx) ([]graph.BlockHistory, error)
	// ListAllMutes returns every mute, expired ones included, ordered by account and target, as
	// a source of other modules' projections (ReplayEvents).
	ListAllMutes(ctx context.Context, tx uow.Tx) ([]graph.Mute, error)
	// ListAllDomainMutes returns every domain mute, ordered by account and domain, as a source
	// of other modules' projections (ReplayEvents).
	ListAllDomainMutes(ctx context.Context, tx uow.Tx) ([]graph.DomainMute, error)

	// Projection contents, for verifying the projections.

	// ListEdges returns every edge, ordered by follower and followee.
	ListEdges(ctx context.Context) ([]graph.Edge, error)
	// ListCounters returns every counters row, ordered by account ID.
	ListCounters(ctx context.Context) ([]graph.Counters, error)
	// ListBlockEdges returns every block edge, ordered by blocker and blocked account.
	ListBlockEdges(ctx context.Context) ([]graph.BlockEdge, error)

	// Lookups.

	// FindFollow returns a follow by ID.
	FindFollow(ctx context.Context, id string) (graph.Follow, error)
	FindEdge(ctx context.Context, followerAccountID, followeeAccountID string) (graph.Edge, error)
	FindPreferences(ctx context.Context, followID string) (graph.Preferences, error)
	// FindCounters returns an account's counters; ErrNotFound means both are zero.
	FindCounters(ctx context.Context, accountID string) (graph.Counters, error)
	// CountFollowers returns the number of edges into followeeAccountID in state.
	CountFollowers(ctx context.Context, followeeAccountID string, state graph.State) (int64, error)
	// ListFollowers returns the edges into followeeAccountID in state, newest follow first,
	// starting after the follow ID before ("" for the newest) and returning at most limit edges.
	ListFollowers(ctx context.Context, followeeAccountID string, state graph.State, before string, limit int) ([]graph.Edge, error)
	// ListFollowEdgesFromAmong returns the edges into accountID from those of followerIDs that
	// have one, in follower order, with one query.
	ListFollowEdgesFromAmong(ctx context.Context, accountID string, followerIDs []string) ([]graph.Edge, error)
	// ListFolloweesAmong returns the accounts among accountIDs that an edge in state goes into,
	// each once, with one query.
	ListFolloweesAmong(ctx context.Context, accountIDs []string, state graph.State) ([]string, error)
	// ListFolloweeIDs returns the accounts that the edges out of followerAccountID in state go into.
	ListFolloweeIDs(ctx context.Context, followerAccountID string, state graph.State) ([]string, error)
	// ListFollowing is ListFollowers for the edges out of followerAccountID.
	ListFollowing(ctx context.Context, followerAccountID string, state graph.State, before string, limit int) ([]graph.Edge, error)
	FindBlockEdge(ctx context.Context, blockerAccountID, blockedAccountID string) (graph.BlockEdge, error)
	// ListBlockHistoriesPage returns every block, whoever made it, with its retraction in block ID
	// order, starting after the block ID after ("" for the first) and returning at most limit.
	ListBlockHistoriesPage(ctx context.Context, after string, limit int) ([]graph.BlockHistory, error)
	// FindBlocksVersion returns the version of the blocks, with a read that does not grow with them.
	FindBlocksVersion(ctx context.Context) (BlocksVersion, error)
	// FindBlock returns a block by ID, retracted or not.
	FindBlock(ctx context.Context, id string) (graph.Block, error)
	// ListBlocking returns the block edges out of blockerAccountID, newest block first, starting
	// after the block ID before ("" for the newest) and returning at most limit edges.
	ListBlocking(ctx context.Context, blockerAccountID, before string, limit int) ([]graph.BlockEdge, error)
	// ListBlockers returns the block edges into blockedAccountID in block ID order, starting
	// after the block ID after ("" for the first) and returning at most limit edges.
	ListBlockers(ctx context.Context, blockedAccountID, after string, limit int) ([]graph.BlockEdge, error)
	// ListMuters returns the mutes of targetAccountID that have not expired at now, in the order
	// of the muting accounts, starting after the account ID after ("" for the first) and
	// returning at most limit mutes.
	ListMuters(ctx context.Context, targetAccountID string, now time.Time, after string, limit int) ([]graph.Mute, error)
	// FindMute returns accountID's mute of targetAccountID; ErrNotFound means none, or one that
	// has expired at now.
	FindMute(ctx context.Context, accountID, targetAccountID string, now time.Time) (graph.Mute, error)
	// FindRelationshipParts reads, of accountID and each of targetIDs, what FindEdge (both ways),
	// FindPreferences of the edge out of accountID, FindBlockEdge (both ways), and FindMute read
	// of one pair, with one query per part whatever the number of targets.
	FindRelationshipParts(ctx context.Context, accountID string, targetIDs []string, now time.Time) (RelationshipParts, error)
	// FindPreferencesOf is FindPreferences of each follow of followIDs that has them, by follow.
	FindPreferencesOf(ctx context.Context, followIDs []string) (map[string]graph.Preferences, error)
	// FindMutesOn returns the mutes of targetID by those of accountIDs that have not expired at
	// now, by account, as FindMute reads one.
	FindMutesOn(ctx context.Context, targetID string, accountIDs []string, now time.Time) (map[string]graph.Mute, error)
	// ListMutes returns accountID's mutes that have not expired at now, newest first by creation
	// and then target account ID, starting after before (the zero cursor for the newest) and
	// returning at most limit mutes.
	ListMutes(ctx context.Context, accountID string, now time.Time, before MuteCursor, limit int) ([]graph.Mute, error)
	// ListDomainMutes returns accountID's domain mutes in the order of their domains, starting
	// after the domain after ("" for the first) and returning at most limit mutes.
	ListDomainMutes(ctx context.Context, accountID, after string, limit int) ([]graph.DomainMute, error)
	// FindNote returns accountID's private note on targetAccountID; ErrNotFound when it has none.
	FindNote(ctx context.Context, accountID, targetAccountID string) (graph.Note, error)
	// FindNotesOn returns accountID's notes on those of targetIDs that it keeps one on, by target.
	FindNotesOn(ctx context.Context, accountID string, targetIDs []string) (map[string]graph.Note, error)
	// ListNotesBy returns every note of accountID, oldest first by update and then target.
	ListNotesBy(ctx context.Context, accountID string) ([]graph.Note, error)
	// MutesAnyDomain reports whether accountID mutes one of domains.
	MutesAnyDomain(ctx context.Context, accountID string, domains []string) (bool, error)
	// MutedDomainsAmong returns those of domains that accountID mutes.
	MutedDomainsAmong(ctx context.Context, accountID string, domains []string) ([]string, error)
	// RelationsAmong returns the relations of accountID with the accounts among ids, with the
	// mutes that have not expired at now.
	RelationsAmong(ctx context.Context, accountID string, ids []string, now time.Time) (RelationsAmong, error)
	// BlocksBetween returns the blocks in force of an account of blockers on an account of blocked,
	// ordered by the blocked account, with one query; in tx, or outside any transaction when tx is
	// nil.
	BlocksBetween(ctx context.Context, tx uow.Tx, blockers, blocked []string) ([]graph.BlockEdge, error)
	// NotificationRelationsTx reads inside tx, of sourceID and each of recipientIDs, what
	// HidesNotifications and Follows read of one recipient: the blocks between them either way,
	// the recipient's mute of the source that has not expired at now, and the recipient's follow
	// edge to the source, with one query per part.
	NotificationRelationsTx(ctx context.Context, tx uow.Tx, sourceID string, recipientIDs []string, now time.Time) (NotificationRelations, error)
}

// RelationsAmong are the relations of one account with some others, each list in ID order: the
// accounts it blocks, those that block it, those it mutes, those it actively follows, and the
// counters of those that have them.
type RelationsAmong struct {
	Blocked, BlockedBy, Muted, Following []string
	Counters                             []graph.Counters
}

// NotificationRelations are the relations of the recipients of a notification with its source,
// by recipient (Repository.NotificationRelationsTx): whether a block stands between them either
// way, the recipient's mute of the source, and the recipient's follow edge to the source.
type NotificationRelations struct {
	Blocked map[string]bool
	Mutes   map[string]graph.Mute
	Follows map[string]graph.Edge
}

// BlocksVersion changes with every block that is recorded and every one that is lifted. An erasure
// does not change it.
type BlocksVersion struct {
	NewestBlocks      string // the IDs of the blocks recorded last, "" for none
	NewestRetractions string // the IDs of the blocks lifted last, "" for none
}

// MuteCursor is the position of a mute in a list of mutes: its creation and target account.
// The zero cursor is the start of the list.
type MuteCursor struct {
	CreatedAt       time.Time
	TargetAccountID string
}

// MuteCursorOf returns the position of m, to continue a list after it.
func MuteCursorOf(m graph.Mute) MuteCursor {
	return MuteCursor{CreatedAt: m.CreatedAt, TargetAccountID: m.TargetAccountID}
}

// RelationshipParts are the parts of the relationships of one account with others, by the other
// account's ID (Repository.FindRelationshipParts). Preferences are by follow ID.
type RelationshipParts struct {
	Following   map[string]graph.Edge
	FollowedBy  map[string]graph.Edge
	Preferences map[string]graph.Preferences
	Blocking    map[string]graph.BlockEdge
	BlockedBy   map[string]graph.BlockEdge
	Mutes       map[string]graph.Mute
}

// CounterDelta is what Repository.AddManyCounters adds to the counters of one account.
type CounterDelta struct {
	Followers, Following int64
}
