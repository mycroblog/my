// SPDX-License-Identifier: AGPL-3.0-only

package graph

import (
	"context"
	"errors"
	"fmt"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/graph"
)

var (
	// ErrAccountUnavailable reports a follower or followee that does not exist or is not active.
	ErrAccountUnavailable = errors.New("graph: the account does not exist or is not active")
	// ErrRemoteAccount reports a remote account where a use case needs a local one: the account
	// that follows, blocks, or mutes, and the target of a block. Follows received from remote
	// accounts go through ReceiveFollow.
	ErrRemoteAccount = errors.New("graph: the account is not local")
	// ErrBlocked reports a follow between two accounts when either blocks the other.
	ErrBlocked = errors.New("graph: one of the accounts blocks the other")
	// ErrInteractionRestricted reports a follower whose moderation restrictions forbid
	// following (the interact restriction).
	ErrInteractionRestricted = errors.New("graph: the account may not interact")
)

// InteractionPolicy reads whether moderation forbids an account to interact.
// *moderation.AccountPolicy implements it.
type InteractionPolicy interface {
	InteractionRestricted(ctx context.Context, accountID string) (bool, error)
}

// Accounts is the part of the account module's public API that the graph module reads: an
// account's locality, lifecycle state, and current profile (whose locked flag decides whether a
// follow needs approval). *appaccount.Service implements it.
type Accounts interface {
	FindByID(ctx context.Context, id string) (appaccount.Actor, error)
	// MoveState returns the move in force of an account; appaccount.ErrNotFound when it has none.
	MoveState(ctx context.Context, accountID string) (appaccount.MoveState, error)
}

// Deps are the ports and settings a Service uses.
type Deps struct {
	UnitOfWork uow.UnitOfWork
	Repository Repository
	Accounts   Accounts
	Clock      kernel.Clock
	IDs        kernel.IDGenerator
	// Host is the serving domain of the Follow and Block activity URIs (ADR-0018).
	Host string
	// Interactions forbids following to the accounts that moderation restricts; nil restricts
	// nobody.
	Interactions InteractionPolicy
	// Outbox enqueues the migration of the relationships of a moved account in the transaction
	// of the move, and Jobs its later pages (JobMigrateFollows); with a nil Outbox no move is
	// migrated, and with nil Jobs a migration runs all its pages in one job.
	Outbox queue.Outbox
	Jobs   queue.JobQueue
}

// Service runs the graph module's follow, block, and mute use cases: those of local accounts,
// and the follows with remote accounts that the federation module receives (remote.go).
type Service struct {
	d Deps
}

// NewService returns a Service on d.
func NewService(d Deps) *Service { return &Service{d: d} }

// Relationship is the follow, block, and mute relationship between an account and a target
// account, as the account sees it.
type Relationship struct {
	AccountID       string
	TargetAccountID string
	// Following is the state of the account's follow of the target; StatePending means a
	// follow request awaits the target's approval.
	Following graph.State
	// FollowedBy is the state of the target's follow of the account.
	FollowedBy graph.State
	// ShowBoosts is the preference of the account's follow of the target, or the default when
	// the account does not follow the target.
	ShowBoosts bool
	// Blocking reports that the account blocks the target; BlockedBy that the target blocks
	// the account.
	Blocking  bool
	BlockedBy bool
	// Muting reports that the account mutes the target (a mute that has not expired), and
	// MutingNotifications that the mute also hides the target's notifications.
	Muting              bool
	MutingNotifications bool
	// MutingExpiresAt is when the account's mute of the target ends; nil without a mute, and for
	// one until unmuted.
	MutingExpiresAt *time.Time
	// Note is the account's private note on the target (FR-310), "" without one. Only
	// Relationship and Relationships read it: RelationshipsWith, whose accounts are not the
	// reader, leaves it empty.
	Note string
}

// ActivelyFollowing reports whether the account's follow of the target is active; a pending
// follow request does not count.
func (r Relationship) ActivelyFollowing() bool { return r.Following == graph.StateActive }

// ActivelyFollowedBy reports whether the target's follow of the account is active.
func (r Relationship) ActivelyFollowedBy() bool { return r.FollowedBy == graph.StateActive }

// RequestedFollow reports whether the account's follow of the target awaits approval.
func (r Relationship) RequestedFollow() bool { return r.Following == graph.StatePending }

// Follow makes followerID follow followeeID. The follow is active at once, unless the followee's
// current profile is locked: then it is a follow request, pending until the followee accepts it
// (FR-302). A follow of a remote account is always pending until its server sends an Accept
// (AcceptRemote). Following an account that the follower already follows or has requested to
// follow changes nothing. The follower must be local and active and allowed to interact
// (ErrInteractionRestricted), the followee active (local or remote), and neither may block the
// other (ErrBlocked).
func (s *Service) Follow(ctx context.Context, followerID, followeeID string) (Relationship, error) {
	return s.FollowWith(ctx, followerID, followeeID, FollowOptions{})
}

// FollowOptions are the preferences that a follow asks for; nil fields keep their value, the
// default for a new follow.
type FollowOptions struct {
	ShowBoosts *bool
}

func (o FollowOptions) set() bool { return o.ShowBoosts != nil }

// apply returns p with the preferences that o sets.
func (o FollowOptions) apply(p graph.Preferences) graph.Preferences {
	if o.ShowBoosts != nil {
		p.ShowBoosts = *o.ShowBoosts
	}
	return p
}

// FollowWith is Follow with the preferences that opts sets, recorded in the same transaction: a
// new follow starts with them, and the follow that the follower already has takes them as
// UpdatePreferences does. When any part fails, nothing is recorded.
func (s *Service) FollowWith(ctx context.Context, followerID, followeeID string, opts FollowOptions) (Relationship, error) {
	f := graph.Follow{FollowerAccountID: followerID, FolloweeAccountID: followeeID}
	if err := f.Validate(); err != nil {
		return Relationship{}, err
	}
	if _, err := s.localActive(ctx, followerID); err != nil {
		return Relationship{}, err
	}
	if s.d.Interactions != nil {
		restricted, err := s.d.Interactions.InteractionRestricted(ctx, followerID)
		if err != nil {
			return Relationship{}, err
		}
		if restricted {
			return Relationship{}, fmt.Errorf("account %s: %w", followerID, ErrInteractionRestricted)
		}
	}
	followee, err := s.active(ctx, followeeID)
	if err != nil {
		return Relationship{}, err
	}
	locked := !followee.Account.IsLocal() || (followee.Profile != nil && followee.Profile.Locked)

	f.ID = s.d.IDs.NewID()
	f.URI = graph.FollowURI(s.d.Host, f.ID)
	f.RequestedAt = s.d.Clock.Now()
	prefs := opts.apply(graph.DefaultPreferences(f.ID))
	acceptance := graph.Acceptance{FollowID: f.ID, AcceptedBy: graph.AcceptedByAuto, AcceptedAt: f.RequestedAt}

	repo := s.d.Repository
	err = s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		if err := repo.LockPair(ctx, tx, followerID, followeeID); err != nil {
			return err
		}
		if err := s.checkNotBlocked(ctx, tx, followerID, followeeID); err != nil {
			return err
		}
		switch edge, err := repo.Edge(ctx, tx, followerID, followeeID); {
		case errors.Is(err, ErrNotFound):
		case err != nil || !opts.set():
			return err // nil: already following or requested
		default:
			return s.changePreferencesIn(ctx, tx, edge, opts)
		}
		if err := repo.InsertFollow(ctx, tx, f); err != nil {
			return err
		}
		if err := repo.UpsertPreferences(ctx, tx, prefs); err != nil {
			return err
		}
		if locked {
			return tx.Emit(ctx, FollowRequested{Follow: f, Preferences: prefs})
		}
		if err := repo.InsertAcceptance(ctx, tx, acceptance); err != nil {
			return err
		}
		return tx.Emit(ctx, Followed{Follow: f, Acceptance: acceptance, Preferences: prefs})
	})
	if err != nil {
		return Relationship{}, err
	}
	return s.Relationship(ctx, followerID, followeeID)
}

// localActive returns a local, active account.
func (s *Service) localActive(ctx context.Context, id string) (appaccount.Actor, error) {
	a, err := s.active(ctx, id)
	if err != nil {
		return appaccount.Actor{}, err
	}
	if !a.Account.IsLocal() {
		return appaccount.Actor{}, fmt.Errorf("account %s: %w", id, ErrRemoteAccount)
	}
	return a, nil
}

// active returns an active account, local or remote.
func (s *Service) active(ctx context.Context, id string) (appaccount.Actor, error) {
	a, err := s.d.Accounts.FindByID(ctx, id)
	if errors.Is(err, appaccount.ErrNotFound) {
		return appaccount.Actor{}, fmt.Errorf("account %s: %w", id, ErrAccountUnavailable)
	}
	if err != nil {
		return appaccount.Actor{}, err
	}
	if !a.Lifecycle.Active() {
		return appaccount.Actor{}, fmt.Errorf("account %s: %w", id, ErrAccountUnavailable)
	}
	return a, nil
}

// AcceptFollowRequest accepts the pending follow request from followerID to followeeID, made by
// the followee. Accepting a follow that is already active changes nothing; without a follow it
// fails with ErrNotFound.
func (s *Service) AcceptFollowRequest(ctx context.Context, followeeID, followerID string) (Relationship, error) {
	now := s.d.Clock.Now()
	repo := s.d.Repository
	err := s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		if err := repo.LockPair(ctx, tx, followerID, followeeID); err != nil {
			return err
		}
		edge, f, err := s.liveFollow(ctx, tx, followerID, followeeID)
		if err != nil || edge.State == graph.StateActive {
			return err
		}
		a := graph.Acceptance{FollowID: f.ID, AcceptedBy: graph.AcceptedByFollowee, AcceptedAt: now}
		if err := repo.InsertAcceptance(ctx, tx, a); err != nil {
			return err
		}
		prefs, err := repo.Preferences(ctx, tx, f.ID)
		if err != nil {
			return err
		}
		return tx.Emit(ctx, FollowAccepted{Follow: f, Acceptance: a, Preferences: prefs})
	})
	if err != nil {
		return Relationship{}, err
	}
	return s.Relationship(ctx, followeeID, followerID)
}

// RejectFollowRequest declines the pending follow request from followerID to followeeID, made by
// the followee. Without a pending request it fails with ErrNotFound; to end an active follow,
// use RemoveFollower.
func (s *Service) RejectFollowRequest(ctx context.Context, followeeID, followerID string) (Relationship, error) {
	now := s.d.Clock.Now()
	err := s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		if err := s.d.Repository.LockPair(ctx, tx, followerID, followeeID); err != nil {
			return err
		}
		edge, f, err := s.liveFollow(ctx, tx, followerID, followeeID)
		if err != nil {
			return err
		}
		if edge.State != graph.StatePending {
			return fmt.Errorf("follow request from %s to %s: %w", followerID, followeeID, ErrNotFound)
		}
		r := graph.Rejection{FollowID: f.ID, RejectedBy: graph.RejectedByFollowee, RejectedAt: now}
		if err := s.d.Repository.InsertRejection(ctx, tx, r); err != nil {
			return err
		}
		return tx.Emit(ctx, FollowRejected{Follow: f, Rejection: r})
	})
	if err != nil {
		return Relationship{}, err
	}
	return s.Relationship(ctx, followeeID, followerID)
}

// Unfollow ends followerID's follow of followeeID, or withdraws the pending follow request.
// Without a follow it changes nothing.
func (s *Service) Unfollow(ctx context.Context, followerID, followeeID string) (Relationship, error) {
	if err := s.terminate(ctx, followerID, followeeID, graph.TerminatedUnfollowed, false); err != nil {
		return Relationship{}, err
	}
	return s.Relationship(ctx, followerID, followeeID)
}

// RemoveFollower ends followerID's active follow of followeeID, made by the followee. Without an
// active follow it changes nothing; to decline a pending request, use RejectFollowRequest.
func (s *Service) RemoveFollower(ctx context.Context, followeeID, followerID string) (Relationship, error) {
	if err := s.terminate(ctx, followerID, followeeID, graph.TerminatedRemovedByFollowee, true); err != nil {
		return Relationship{}, err
	}
	return s.Relationship(ctx, followeeID, followerID)
}

func (s *Service) terminate(ctx context.Context, followerID, followeeID string, reason graph.TerminationReason, activeOnly bool) error {
	now := s.d.Clock.Now()
	return s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		return s.terminateIn(ctx, tx, followerID, followeeID, reason, activeOnly, now)
	})
}

// terminateIn ends the follow from followerID to followeeID inside tx, if there is one (and it
// is active, when activeOnly).
func (s *Service) terminateIn(ctx context.Context, tx uow.Tx, followerID, followeeID string, reason graph.TerminationReason, activeOnly bool, now time.Time) error {
	_, err := s.endIn(ctx, tx, FollowTerminated{Termination: graph.Termination{Reason: reason, TerminatedAt: now}}, followerID, followeeID, activeOnly)
	return err
}

// endIn is terminateIn with the termination's reason, time, and announcement taken from ev, and
// returns the state that the follow ended in, graph.StateNone when no follow ended.
func (s *Service) endIn(ctx context.Context, tx uow.Tx, ev FollowTerminated, followerID, followeeID string, activeOnly bool) (graph.State, error) {
	if err := s.d.Repository.LockPair(ctx, tx, followerID, followeeID); err != nil {
		return graph.StateNone, err
	}
	edge, f, err := s.liveFollow(ctx, tx, followerID, followeeID)
	if errors.Is(err, ErrNotFound) || (err == nil && activeOnly && edge.State != graph.StateActive) {
		return graph.StateNone, nil
	}
	if err != nil {
		return graph.StateNone, err
	}
	ev.Follow, ev.PreviousState = f, edge.State
	ev.Termination.FollowID = f.ID
	if err := s.d.Repository.InsertTermination(ctx, tx, ev.Termination); err != nil {
		return graph.StateNone, err
	}
	return edge.State, tx.Emit(ctx, ev)
}

// liveFollow returns the edge from follower to followee and its follow; ErrNotFound means none.
func (s *Service) liveFollow(ctx context.Context, tx uow.Tx, followerID, followeeID string) (graph.Edge, graph.Follow, error) {
	edge, err := s.d.Repository.Edge(ctx, tx, followerID, followeeID)
	if err != nil {
		return graph.Edge{}, graph.Follow{}, err
	}
	f, err := s.d.Repository.Follow(ctx, tx, edge.FollowID)
	if err != nil {
		return graph.Edge{}, graph.Follow{}, err
	}
	return edge, f, nil
}

// PreferencesInput is the follower's settings of a follow.
type PreferencesInput struct {
	ShowBoosts bool
}

// UpdatePreferences changes the preferences of followerID's pending or active follow of
// followeeID. Without a follow it fails with ErrNotFound.
func (s *Service) UpdatePreferences(ctx context.Context, followerID, followeeID string, in PreferencesInput) (Relationship, error) {
	err := s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		edge, err := s.d.Repository.Edge(ctx, tx, followerID, followeeID)
		if err != nil {
			return err
		}
		return s.changePreferencesIn(ctx, tx, edge, FollowOptions{ShowBoosts: &in.ShowBoosts})
	})
	if err != nil {
		return Relationship{}, err
	}
	return s.Relationship(ctx, followerID, followeeID)
}

// changePreferencesIn records, inside tx, the preferences that opts sets for the follow of edge,
// keeping the others.
func (s *Service) changePreferencesIn(ctx context.Context, tx uow.Tx, edge graph.Edge, opts FollowOptions) error {
	repo := s.d.Repository
	f, err := repo.Follow(ctx, tx, edge.FollowID)
	if err != nil {
		return err
	}
	p, err := repo.Preferences(ctx, tx, f.ID)
	if errors.Is(err, ErrNotFound) {
		p, err = graph.DefaultPreferences(f.ID), nil
	}
	if err != nil {
		return err
	}
	p = opts.apply(p)
	if err := repo.UpsertPreferences(ctx, tx, p); err != nil {
		return err
	}
	return tx.Emit(ctx, FollowPreferencesChanged{Follow: f, State: edge.State, Preferences: p})
}

// Relationship returns the follow, block, and mute relationship between accountID and targetID.
func (s *Service) Relationship(ctx context.Context, accountID, targetID string) (Relationship, error) {
	r, err := relationshipOf(ctx, repoRelationshipReads{s.d.Repository}, accountID, targetID, s.d.Clock.Now())
	if err != nil {
		return Relationship{}, err
	}
	r.Note, err = s.noteOf(ctx, accountID, targetID)
	if err != nil {
		return Relationship{}, err
	}
	return r, nil
}

// RelationshipTx is Relationship inside tx, without the note of accountID on targetID, which
// decides nothing.
func (s *Service) RelationshipTx(ctx context.Context, tx uow.Tx, accountID, targetID string) (Relationship, error) {
	return relationshipOf(ctx, txRelationshipReads{repo: s.d.Repository, tx: tx}, accountID, targetID, s.d.Clock.Now())
}

// Relationships returns the relationship of accountID with each of targetIDs, by target, as
// Relationship returns one, with one query per part whatever the number of targets
// (Repository.FindRelationshipParts), the parts and the notes read together (kernel.Concurrently).
func (s *Service) Relationships(ctx context.Context, accountID string, targetIDs []string) (map[string]Relationship, error) {
	out := make(map[string]Relationship, len(targetIDs))
	if len(targetIDs) == 0 {
		return out, nil
	}
	now := s.d.Clock.Now()
	var (
		parts RelationshipParts
		notes map[string]graph.Note
	)
	err := kernel.Concurrently(ctx, "graph.relationships",
		func(ctx context.Context) (err error) {
			parts, err = s.d.Repository.FindRelationshipParts(ctx, accountID, targetIDs, now)
			return err
		},
		func(ctx context.Context) (err error) {
			notes, err = s.d.Repository.FindNotesOn(ctx, accountID, targetIDs)
			return err
		},
	)
	if err != nil {
		return nil, err
	}
	for _, id := range targetIDs {
		r, err := relationshipOf(ctx, partRelationshipReads(parts), accountID, id, now)
		if err != nil {
			return nil, err
		}
		r.Note = notes[id].Text
		out[id] = r
	}
	return out, nil
}

// RelationshipsWith returns the relationship of each of accountIDs with targetID, by account, as
// Relationship returns one, with one query per part: what Relationships reads of one account with
// many targets, of many accounts with one target.
func (s *Service) RelationshipsWith(ctx context.Context, targetID string, accountIDs []string) (map[string]Relationship, error) {
	out := make(map[string]Relationship, len(accountIDs))
	if len(accountIDs) == 0 {
		return out, nil
	}
	now := s.d.Clock.Now()
	parts, err := s.d.Repository.FindRelationshipParts(ctx, targetID, accountIDs, now)
	if err != nil {
		return nil, err
	}
	// The accounts' follows of the target and their mutes of it, which the target's parts lack.
	var followIDs []string
	for _, e := range parts.FollowedBy {
		followIDs = append(followIDs, e.FollowID)
	}
	prefs, err := s.d.Repository.FindPreferencesOf(ctx, followIDs)
	if err != nil {
		return nil, err
	}
	mutes, err := s.d.Repository.FindMutesOn(ctx, targetID, accountIDs, now)
	if err != nil {
		return nil, err
	}
	reads := withRelationshipReads{parts: partRelationshipReads(parts), prefs: prefs, mutes: mutes}
	for _, id := range accountIDs {
		if out[id], err = relationshipOf(ctx, reads, id, targetID, now); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// withRelationshipReads answers the reads of the relationships of many accounts with one target
// from the target's parts, the preferences of the accounts' follows, and their mutes.
type withRelationshipReads struct {
	parts partRelationshipReads
	prefs map[string]graph.Preferences
	mutes map[string]graph.Mute
}

func (w withRelationshipReads) FindEdge(ctx context.Context, follower, followee string) (graph.Edge, error) {
	return w.parts.FindEdge(ctx, follower, followee)
}

func (w withRelationshipReads) FindPreferences(ctx context.Context, followID string) (graph.Preferences, error) {
	if p, ok := w.prefs[followID]; ok {
		return p, nil
	}
	return w.parts.FindPreferences(ctx, followID)
}

func (w withRelationshipReads) FindBlockEdge(ctx context.Context, blocker, blocked string) (graph.BlockEdge, error) {
	return w.parts.FindBlockEdge(ctx, blocker, blocked)
}

func (w withRelationshipReads) FindMute(ctx context.Context, accountID, target string, now time.Time) (graph.Mute, error) {
	if m, ok := w.mutes[accountID]; ok && m.TargetAccountID == target {
		return m, nil
	}
	return w.parts.FindMute(ctx, accountID, target, now)
}

// relationshipReads are the reads of a relationship: the repository's, outside or in a transaction, or those of the parts
// that FindRelationshipParts read.
type relationshipReads interface {
	FindEdge(ctx context.Context, followerAccountID, followeeAccountID string) (graph.Edge, error)
	FindPreferences(ctx context.Context, followID string) (graph.Preferences, error)
	FindBlockEdge(ctx context.Context, blockerAccountID, blockedAccountID string) (graph.BlockEdge, error)
	FindMute(ctx context.Context, accountID, targetAccountID string, now time.Time) (graph.Mute, error)
}

type repoRelationshipReads struct{ Repository }

// txRelationshipReads are the repository's reads of a relationship in a transaction.
type txRelationshipReads struct {
	repo Repository
	tx   uow.Tx
}

func (r txRelationshipReads) FindEdge(ctx context.Context, follower, followee string) (graph.Edge, error) {
	return r.repo.Edge(ctx, r.tx, follower, followee)
}

func (r txRelationshipReads) FindPreferences(ctx context.Context, followID string) (graph.Preferences, error) {
	return r.repo.Preferences(ctx, r.tx, followID)
}

func (r txRelationshipReads) FindBlockEdge(ctx context.Context, blocker, blocked string) (graph.BlockEdge, error) {
	return r.repo.BlockEdge(ctx, r.tx, blocker, blocked)
}

func (r txRelationshipReads) FindMute(ctx context.Context, accountID, target string, now time.Time) (graph.Mute, error) {
	return r.repo.Mute(ctx, r.tx, accountID, target, now)
}

// partRelationshipReads answers the reads of the relationships of one account from their parts; a
// pair that has no part fails with ErrNotFound, as a read of one pair does.
type partRelationshipReads RelationshipParts

func (p partRelationshipReads) FindEdge(_ context.Context, follower, followee string) (graph.Edge, error) {
	if e, ok := p.Following[followee]; ok && e.FollowerAccountID == follower {
		return e, nil
	}
	if e, ok := p.FollowedBy[follower]; ok && e.FolloweeAccountID == followee {
		return e, nil
	}
	return graph.Edge{}, fmt.Errorf("follow edge %s -> %s: %w", follower, followee, ErrNotFound)
}

func (p partRelationshipReads) FindPreferences(_ context.Context, followID string) (graph.Preferences, error) {
	if pr, ok := p.Preferences[followID]; ok {
		return pr, nil
	}
	return graph.Preferences{}, fmt.Errorf("follow preferences %s: %w", followID, ErrNotFound)
}

func (p partRelationshipReads) FindBlockEdge(_ context.Context, blocker, blocked string) (graph.BlockEdge, error) {
	if e, ok := p.Blocking[blocked]; ok && e.BlockerAccountID == blocker {
		return e, nil
	}
	if e, ok := p.BlockedBy[blocker]; ok && e.BlockedAccountID == blocked {
		return e, nil
	}
	return graph.BlockEdge{}, fmt.Errorf("block edge %s -> %s: %w", blocker, blocked, ErrNotFound)
}

func (p partRelationshipReads) FindMute(_ context.Context, accountID, target string, _ time.Time) (graph.Mute, error) {
	if m, ok := p.Mutes[target]; ok && m.AccountID == accountID {
		return m, nil
	}
	return graph.Mute{}, fmt.Errorf("mute %s -> %s: %w", accountID, target, ErrNotFound)
}

// relationshipOf builds the relationship of accountID with targetID through repo, at now.
func relationshipOf(ctx context.Context, repo relationshipReads, accountID, targetID string, now time.Time) (Relationship, error) {
	out := Relationship{AccountID: accountID, TargetAccountID: targetID, Following: graph.StateNone, FollowedBy: graph.StateNone}
	out.ShowBoosts = graph.DefaultPreferences("").ShowBoosts

	outgoing, err := repo.FindEdge(ctx, accountID, targetID)
	switch {
	case err == nil:
		out.Following = outgoing.State
		p, err := repo.FindPreferences(ctx, outgoing.FollowID)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return Relationship{}, err
		}
		if err == nil {
			out.ShowBoosts = p.ShowBoosts
		}
	case !errors.Is(err, ErrNotFound):
		return Relationship{}, err
	}
	incoming, err := repo.FindEdge(ctx, targetID, accountID)
	switch {
	case err == nil:
		out.FollowedBy = incoming.State
	case !errors.Is(err, ErrNotFound):
		return Relationship{}, err
	}
	if out.Blocking, err = found(repo.FindBlockEdge(ctx, accountID, targetID)); err != nil {
		return Relationship{}, err
	}
	if out.BlockedBy, err = found(repo.FindBlockEdge(ctx, targetID, accountID)); err != nil {
		return Relationship{}, err
	}
	m, err := repo.FindMute(ctx, accountID, targetID, now)
	switch {
	case err == nil:
		out.Muting, out.MutingNotifications, out.MutingExpiresAt = true, m.HideNotifications, m.ExpiresAt
	case !errors.Is(err, ErrNotFound):
		return Relationship{}, err
	}
	return out, nil
}

// found turns the result of a lookup into whether it found a row; ErrNotFound is not an error.
func found[T any](_ T, err error) (bool, error) {
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// Page selects a page of a list ordered newest first.
type Page struct {
	// Before is the follow ID of the last edge of the previous page; "" starts at the newest.
	Before string
	// Limit is the page size; zero or less means DefaultPageLimit, and it is capped at MaxPageLimit.
	Limit int
}

// Page sizes of the follow lists.
const (
	DefaultPageLimit = 40
	MaxPageLimit     = 80
)

func (p Page) limit() int {
	switch {
	case p.Limit <= 0:
		return DefaultPageLimit
	case p.Limit > MaxPageLimit:
		return MaxPageLimit
	}
	return p.Limit
}

// Followers returns accountID's active followers, newest follow first.
func (s *Service) Followers(ctx context.Context, accountID string, p Page) ([]graph.Edge, error) {
	return s.d.Repository.ListFollowers(ctx, accountID, graph.StateActive, p.Before, p.limit())
}

// MaxFollowerBatch caps the batch size of ActiveFollowerIDs.
const MaxFollowerBatch = 1000

// ActiveFollowerIDs returns a batch of accountID's active followers, local and remote, newest
// follow first, for the jobs that walk all of them (the delivery fan-out). It
// starts after the follow ID before ("" for the newest) and returns at most limit accounts
// (capped at MaxFollowerBatch), with the cursor of the next batch, "" after the last one.
func (s *Service) ActiveFollowerIDs(ctx context.Context, accountID, before string, limit int) (ids []string, next string, err error) {
	limit = min(max(limit, 1), MaxFollowerBatch)
	edges, err := s.d.Repository.ListFollowers(ctx, accountID, graph.StateActive, before, limit)
	if err != nil {
		return nil, "", err
	}
	ids = make([]string, len(edges))
	for i, e := range edges {
		ids[i] = e.FollowerAccountID
	}
	if len(edges) == limit {
		next = edges[len(edges)-1].FollowID
	}
	return ids, next, nil
}

// FollowerEdges returns a batch of the follows of accountID in state with their IDs and times, in
// the order and with the cursor of ActiveFollowerIDs.
func (s *Service) FollowerEdges(ctx context.Context, accountID string, state graph.State, before string, limit int) (edges []graph.Edge, next string, err error) {
	limit = min(max(limit, 1), MaxFollowerBatch)
	if edges, err = s.d.Repository.ListFollowers(ctx, accountID, state, before, limit); err != nil {
		return nil, "", err
	}
	if len(edges) == limit {
		next = edges[len(edges)-1].FollowID
	}
	return edges, next, nil
}

// ActiveFollowersAmong returns those of ids that actively follow accountID, as Relationship tells
// of one (ActivelyFollowing), with one query.
func (s *Service) ActiveFollowersAmong(ctx context.Context, accountID string, ids []string) (map[string]bool, error) {
	out := make(map[string]bool, len(ids))
	edges, err := s.d.Repository.ListFollowEdgesFromAmong(ctx, accountID, ids)
	for _, e := range edges {
		if e.State == graph.StateActive {
			out[e.FollowerAccountID] = true
		}
	}
	return out, err
}

// FollowedAmong returns those of accountIDs with an active follower, with one query: the stale
// remote actors of a batch that local accounts still follow (federation's refresh of actors).
func (s *Service) FollowedAmong(ctx context.Context, accountIDs []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(accountIDs) == 0 {
		return out, nil
	}
	ids, err := s.d.Repository.ListFolloweesAmong(ctx, accountIDs, graph.StateActive)
	for _, id := range ids {
		out[id] = true
	}
	return out, err
}

// Following returns the accounts accountID actively follows, newest follow first.
func (s *Service) Following(ctx context.Context, accountID string, p Page) ([]graph.Edge, error) {
	return s.d.Repository.ListFollowing(ctx, accountID, graph.StateActive, p.Before, p.limit())
}

// FolloweeIDs returns every account that accountID actively follows, in ID order.
func (s *Service) FolloweeIDs(ctx context.Context, accountID string) ([]string, error) {
	return s.d.Repository.ListFolloweeIDs(ctx, accountID, graph.StateActive)
}

// FollowsAnyone reports whether accountID actively follows an account. The follows of a remote
// account that this server knows are of local accounts, so for a remote account it tells a
// follower of the instance's users.
func (s *Service) FollowsAnyone(ctx context.Context, accountID string) (bool, error) {
	edges, err := s.d.Repository.ListFollowing(ctx, accountID, graph.StateActive, "", 1)
	return len(edges) > 0, err
}

// FollowRequests returns the pending follow requests to accountID, newest first.
func (s *Service) FollowRequests(ctx context.Context, accountID string, p Page) ([]graph.Edge, error) {
	return s.d.Repository.ListFollowers(ctx, accountID, graph.StatePending, p.Before, p.limit())
}

// FollowRequestCount returns the number of pending follow requests to accountID.
func (s *Service) FollowRequestCount(ctx context.Context, accountID string) (int64, error) {
	return s.d.Repository.CountFollowers(ctx, accountID, graph.StatePending)
}

// Counters returns the numbers of accountID's active followers and followees.
func (s *Service) Counters(ctx context.Context, accountID string) (graph.Counters, error) {
	c, err := s.d.Repository.FindCounters(ctx, accountID)
	if errors.Is(err, ErrNotFound) {
		return graph.Counters{AccountID: accountID}, nil
	}
	return c, err
}

// CandidateRelation is the relation of a viewer with a candidate of the prefix search of
// accounts (ADR-0092 §1): Hidden when either blocks the other or the viewer mutes the candidate
// now, Following when the viewer actively follows it, and the number of its active followers.
type CandidateRelation struct {
	Hidden    bool
	Following bool
	Followers int64
}

// BlockedAmong returns which of the accounts ids are in a block relation with accountID: one
// blocks the other, either way. It reads the relations for all of ids at once.
func (s *Service) BlockedAmong(ctx context.Context, accountID string, ids []string) (map[string]bool, error) {
	out := make(map[string]bool, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	r, err := s.d.Repository.RelationsAmong(ctx, accountID, ids, s.d.Clock.Now())
	if err != nil {
		return nil, err
	}
	for _, list := range [][]string{r.Blocked, r.BlockedBy} {
		for _, id := range list {
			out[id] = true
		}
	}
	return out, nil
}

// BlocksAmong returns, among the accounts ids, those that accountID blocks and those that block it,
// apart: only the first may be told to accountID. It reads the relations for all of ids at once.
func (s *Service) BlocksAmong(ctx context.Context, accountID string, ids []string) (blocks, blockedBy map[string]bool, err error) {
	blocks, blockedBy = map[string]bool{}, map[string]bool{}
	if len(ids) == 0 {
		return blocks, blockedBy, nil
	}
	r, err := s.d.Repository.RelationsAmong(ctx, accountID, ids, s.d.Clock.Now())
	if err != nil {
		return nil, nil, err
	}
	for _, id := range r.Blocked {
		blocks[id] = true
	}
	for _, id := range r.BlockedBy {
		blockedBy[id] = true
	}
	return blocks, blockedBy, nil
}

// BlocksBetween returns the blocks in force of an account of blockers on an account of blocked, with
// one query, in tx or outside any transaction when tx is nil. It tells each direction apart, which
// BlockedAmong does not.
func (s *Service) BlocksBetween(ctx context.Context, tx uow.Tx, blockers, blocked []string) ([]graph.BlockEdge, error) {
	if len(blockers) == 0 || len(blocked) == 0 {
		return nil, nil
	}
	return s.d.Repository.BlocksBetween(ctx, tx, blockers, blocked)
}

// BlocksEitherWay returns whether accountID blocks otherID and whether otherID blocks accountID, as
// Relationship does, with one query and nothing else of their relationship.
func (s *Service) BlocksEitherWay(ctx context.Context, accountID, otherID string) (blocking, blockedBy bool, err error) {
	pair := []string{accountID, otherID}
	edges, err := s.d.Repository.BlocksBetween(ctx, nil, pair, pair)
	if err != nil {
		return false, false, err
	}
	for _, e := range edges {
		if e.BlockerAccountID == accountID {
			blocking = true
		} else {
			blockedBy = true
		}
	}
	return blocking, blockedBy, nil
}

// MutedAmong returns which of the accounts ids accountID mutes now, a mute that has expired left
// out. It reads the relations for all of ids at once.
func (s *Service) MutedAmong(ctx context.Context, accountID string, ids []string) (map[string]bool, error) {
	out := make(map[string]bool, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	r, err := s.d.Repository.RelationsAmong(ctx, accountID, ids, s.d.Clock.Now())
	if err != nil {
		return nil, err
	}
	for _, id := range r.Muted {
		out[id] = true
	}
	return out, nil
}

// CandidateRelations returns the relations of viewerID with the accounts ids, by account ID;
// every account in ids has an entry. It reads each relation for all of ids at once.
func (s *Service) CandidateRelations(ctx context.Context, viewerID string, ids []string) (map[string]CandidateRelation, error) {
	out := make(map[string]CandidateRelation, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	r, err := s.d.Repository.RelationsAmong(ctx, viewerID, ids, s.d.Clock.Now())
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		out[id] = CandidateRelation{}
	}
	for _, list := range [][]string{r.Blocked, r.BlockedBy, r.Muted} {
		for _, id := range list {
			c := out[id]
			c.Hidden = true
			out[id] = c
		}
	}
	for _, id := range r.Following {
		c := out[id]
		c.Following = true
		out[id] = c
	}
	for _, n := range r.Counters {
		c := out[n.AccountID]
		c.Followers = n.FollowersCount
		out[n.AccountID] = c
	}
	return out, nil
}
