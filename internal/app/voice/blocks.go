// SPDX-License-Identifier: AGPL-3.0-only

package voice

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/mycroblog/my/internal/app/graph"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/voice"
)

// JobCheckBlock applies a block between two participants of the same room (ADR-0100 §11): the
// one who is not the host or a co-host leaves (blocked). Its payload names the blocker and the
// blocked account.
const JobCheckBlock = "voice.check_block"

type blockPayload struct {
	Blocker string `json:"blocker"`
	Blocked string `json:"blocked"`
}

// registerBlockProjector subscribes the rooms to graph.blocked: a block where either account is
// a participant enqueues JobCheckBlock in the transaction of the block.
func (s *Service) registerBlockProjector(r *uow.Projectors) {
	r.Register(graph.EventBlocked, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		b := e.(graph.Blocked).Block
		return s.enqueueCheckBlock(ctx, tx, b.ID, b.BlockerAccountID, b.BlockedAccountID)
	})
}

// registerBlocksProjector subscribes the rooms to graph.blocks_created, as registerBlockProjector
// to each of its blocks, with one read of the participants among their accounts.
func (s *Service) registerBlocksProjector(r *uow.Projectors) {
	r.Register(graph.EventBlocksCreated, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		bs := e.(graph.BlocksCreated).Blocks
		var ids []string
		for _, b := range bs {
			ids = append(ids, b.Block.BlockerAccountID, b.Block.BlockedAccountID)
		}
		in, err := s.d.Repository.ParticipantsAmong(ctx, tx, ids)
		if err != nil || len(in) == 0 {
			return err
		}
		var jobs []queue.NewJob
		for _, b := range bs {
			if !in[b.Block.BlockerAccountID] && !in[b.Block.BlockedAccountID] {
				continue
			}
			payload, err := json.Marshal(blockPayload{Blocker: b.Block.BlockerAccountID, Blocked: b.Block.BlockedAccountID})
			if err != nil {
				return err
			}
			jobs = append(jobs, queue.NewJob{Type: JobCheckBlock, Payload: payload, IdempotencyKey: JobCheckBlock + ":" + b.Block.ID})
		}
		if len(jobs) == 0 {
			return nil
		}
		return s.d.Outbox.EnqueueTx(ctx, tx, jobs...)
	})
}

// registerMarksProjectors subscribes the rooms to the other changes of the blocks and mutes of a
// participant: a lifted block, and a mute made, changed, undone, or deleted by the cleanup once it
// expired. Each signals the streams of the participant's room after the commit (MarksChanged). A
// new block does it by JobCheckBlock.
func (s *Service) registerMarksProjectors(r *uow.Projectors) {
	r.Register(graph.EventUnblocked, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		return s.marksChangedTx(ctx, tx, e.(graph.Unblocked).Block.BlockerAccountID)
	})
	r.Register(graph.EventMuted, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		return s.marksChangedTx(ctx, tx, e.(graph.Muted).Mute.AccountID)
	})
	r.Register(graph.EventUnmuted, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		return s.marksChangedTx(ctx, tx, e.(graph.Unmuted).AccountID)
	})
	r.Register(graph.EventMutesCreated, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		var ids []string
		for _, m := range e.(graph.MutesCreated).Mutes {
			ids = append(ids, m.Mute.AccountID)
		}
		in, err := s.d.Repository.ParticipantsAmong(ctx, tx, ids)
		if err != nil {
			return err
		}
		for _, id := range trueKeys(in) {
			if err := s.marksChangedTx(ctx, tx, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// marksChangedTx emits MarksChanged when accountID is in a room.
func (s *Service) marksChangedTx(ctx context.Context, tx uow.Tx, accountID string) error {
	p, err := s.d.Repository.FindParticipant(ctx, tx, accountID)
	switch {
	case errors.Is(err, ErrNotFound):
		return nil
	case err != nil:
		return err
	}
	return tx.Emit(ctx, MarksChanged{RoomID: p.RoomID, AccountID: accountID})
}

// enqueueCheckBlock enqueues JobCheckBlock in tx when blocker or blocked is a participant. The
// other one may be joining the same room in a transaction that tx does not see yet: the job
// reads the participants after the block committed, and a join that commits after the job
// read them sees the block (recheckBlocks).
func (s *Service) enqueueCheckBlock(ctx context.Context, tx uow.Tx, blockID, blocker, blocked string) error {
	in := false
	for _, id := range []string{blocker, blocked} {
		_, err := s.d.Repository.FindParticipant(ctx, tx, id)
		switch {
		case err == nil:
			in = true
		case !errors.Is(err, ErrNotFound):
			return err
		}
	}
	if !in {
		return nil
	}
	payload, err := json.Marshal(blockPayload{Blocker: blocker, Blocked: blocked})
	if err != nil {
		return err
	}
	return s.d.Outbox.EnqueueTx(ctx, tx, queue.NewJob{Type: JobCheckBlock, Payload: payload, IdempotencyKey: JobCheckBlock + ":" + blockID})
}

// blockLeaver returns which of the blocker and the blocked participant of a room leaves after a
// block between them (ADR-0100 §11): the other one of the host, or the one who is not a co-host,
// or the blocked one of two co-hosts. A block between two participants who are neither the host
// nor co-hosts makes nobody leave.
func blockLeaver(host string, blocker, blocked Participant) (Participant, bool) {
	switch {
	case blocker.AccountID == host:
		return blocked, true
	case blocked.AccountID == host:
		return blocker, true
	case blocker.Cohost():
		return blocked, true
	case blocked.Cohost():
		return blocker, true
	}
	return Participant{}, false
}

// CheckBlock applies a block of blocked by blocker to their room, as JobCheckBlock does.
func (s *Service) CheckBlock(ctx context.Context, blocker, blocked string) error {
	// A block lifted meanwhile makes nobody leave, when a dead job runs again.
	switch inForce, err := s.d.Relations.Blocked(ctx, blocker, blocked); {
	case err != nil:
		return err
	case !inForce:
		return nil
	}
	a, err := s.d.Repository.FindParticipant(ctx, nil, blocker)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	b, err := s.d.Repository.FindParticipant(ctx, nil, blocked)
	if errors.Is(err, ErrNotFound) || (err == nil && b.RoomID != a.RoomID) {
		return nil
	}
	if err != nil {
		return err
	}
	rec, err := s.d.Repository.FindRoom(ctx, nil, a.RoomID)
	if err != nil || rec.Head.State != voice.StateOpen {
		return err
	}
	// The streams of the room read their block marks again, and stop showing the reactions of
	// one of the two to the other (ADR-0100 §10).
	defer s.publishRoom(a.RoomID)
	leaver, ok := blockLeaver(rec.Head.HostAccountID, a, b)
	if !ok {
		return nil
	}
	session, err := s.d.Heartbeats.current(ctx, leaver.ParticipationID)
	if err != nil {
		return err
	}
	now := s.now()
	left := false
	err = s.roomTx(ctx, []string{leaver.RoomID}, func(tx uow.Tx, rec RoomRecord) error {
		left = false
		if rec.Head.State != voice.StateOpen || rec.Head.HostAccountID == leaver.AccountID {
			return nil
		}
		p, err := s.currentTx(ctx, tx, leaver, nil)
		if err != nil || p.ParticipationID == "" {
			return err
		}
		if left, err = s.endParticipationTx(ctx, tx, p, voice.BlockedInRoom, session, now); err != nil {
			return err
		}
		return s.endIfEmptyTx(ctx, tx, p.RoomID, now)
	})
	if err != nil {
		return err
	}
	if left {
		s.forget(ctx, &previous{Participant: leaver, session: session})
	}
	return nil
}
