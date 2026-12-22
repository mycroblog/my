// SPDX-License-Identifier: AGPL-3.0-only

package graph

import (
	"context"

	"github.com/mycroblog/my/internal/app/stream"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/graph"
)

// RegisterCommitHooks signals to pub, once the command commits, that an account made, changed, or
// undid a block, a mute, or a mute of a domain (FR-207), the end of an expired mute that the
// cleanup deletes included. The signal names the account and what it blocks or mutes; the
// account's streams read what is in force now. A block received from another server signals its
// remote blocker, which has no stream.
func RegisterCommitHooks(r *uow.Projectors, pub stream.Publisher) {
	block := func(b graph.Block) {
		pub.Publish(stream.Event{Kind: stream.KindBlock, AccountID: b.BlockerAccountID, TargetAccountID: b.BlockedAccountID})
	}
	mute := func(accountID, targetID string) {
		pub.Publish(stream.Event{Kind: stream.KindMute, AccountID: accountID, TargetAccountID: targetID})
	}
	domainMute := func(accountID, domain string) {
		pub.Publish(stream.Event{Kind: stream.KindDomainMute, AccountID: accountID, Domain: domain})
	}
	r.OnCommit(EventBlocked, func(_ context.Context, e uow.Event) { block(e.(Blocked).Block) })
	r.OnCommit(EventBlocksCreated, func(_ context.Context, e uow.Event) {
		for _, b := range e.(BlocksCreated).Blocks {
			block(b.Block)
		}
	})
	r.OnCommit(EventUnblocked, func(_ context.Context, e uow.Event) { block(e.(Unblocked).Block) })
	r.OnCommit(EventMuted, func(_ context.Context, e uow.Event) {
		m := e.(Muted).Mute
		mute(m.AccountID, m.TargetAccountID)
	})
	r.OnCommit(EventMutesCreated, func(_ context.Context, e uow.Event) {
		for _, m := range e.(MutesCreated).Mutes {
			mute(m.Mute.AccountID, m.Mute.TargetAccountID)
		}
	})
	r.OnCommit(EventUnmuted, func(_ context.Context, e uow.Event) {
		m := e.(Unmuted)
		mute(m.AccountID, m.TargetAccountID)
	})
	r.OnCommit(EventDomainMuted, func(_ context.Context, e uow.Event) {
		m := e.(DomainMuted).Mute
		domainMute(m.AccountID, m.Domain)
	})
	r.OnCommit(EventDomainUnmuted, func(_ context.Context, e uow.Event) {
		m := e.(DomainUnmuted)
		domainMute(m.AccountID, m.Domain)
	})
}
