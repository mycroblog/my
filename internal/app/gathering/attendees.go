// SPDX-License-Identifier: AGPL-3.0-only

package gathering

import (
	"context"
	"slices"
	"time"

	appnotification "github.com/mycroblog/my/internal/app/notification"
	"github.com/mycroblog/my/internal/app/uow"
)

// The blocks between the attendees of an event (ADR-0161 §18). They keep nobody from attending. A
// user who attends is told once of each person they block who joins (event_blocked_attendee),
// without who it is, and never of one who blocks them too: that would tell of the other's block.
// The transaction of the join picks the recipients, so that a block made later tells nobody, and
// the job checks them again.

// participantsPage is how many attendees of an event are read at once.
const participantsPage = 5000

// Participants returns at most limit accounts that take part in the event of v, after the account
// after unless it is "", in the order of their IDs: those who answer going or maybe or, while the
// event has no date, those who answered a candidate of its date poll that was not withdrawn. v is
// the view of someone who sees the event, who may be among them.
func (s *Service) Participants(ctx context.Context, v View, after string, limit int) ([]string, error) {
	if v.Scheduled() {
		return s.d.Repository.Audience(ctx, nil, v.ID, false, after, limit)
	}
	return s.d.Repository.Voters(ctx, nil, v.ID, after, limit)
}

// registerBlockedAttendeeProjector enqueues the event_blocked_attendee of the accounts that join an
// event, for those who attend it and block one of them (RegisterNotificationProjectors).
func (s *Service) registerBlockedAttendeeProjector(r *uow.Projectors) {
	r.Register(EventJoined, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		j := e.(Joined)
		if s.d.Notifier == nil || s.d.Outbox == nil {
			return nil
		}
		joined := make([]string, len(j.RSVPs))
		for i, r := range j.RSVPs {
			joined[i] = r.AccountID
		}
		recipients := map[string][]string{}
		for after := ""; ; {
			ids, err := s.d.Repository.Audience(ctx, tx, j.GatheringID, false, after, participantsPage)
			if err != nil {
				return err
			}
			blocks, err := s.oneWayBlocks(ctx, tx, ids, joined)
			if err != nil {
				return err
			}
			for _, b := range blocks {
				recipients[b.BlockedAccountID] = append(recipients[b.BlockedAccountID], b.BlockerAccountID)
			}
			if len(ids) < participantsPage {
				break
			}
			after = ids[len(ids)-1]
		}
		var ps []notifyPayload
		for _, r := range j.RSVPs {
			for batch := range slices.Chunk(recipients[r.AccountID], RecipientsPerJob) {
				ps = append(ps, notifyPayload{
					Kind: appnotification.EventBlockedAttendee, Gathering: j.GatheringID, Ref: r.ID,
					Attendee: r.AccountID, Recipients: batch, At: r.AnsweredAt,
				})
			}
		}
		return s.enqueueNotify(ctx, tx, ps...)
	})
}

// oneWayBlocks returns the blocks of an account of blockers on one of blocked who does not block it
// back.
func (s *Service) oneWayBlocks(ctx context.Context, tx uow.Tx, blockers, blocked []string) ([]Block, error) {
	blocks, err := s.d.Relations.BlocksBetween(ctx, tx, blockers, blocked)
	if err != nil || len(blocks) == 0 {
		return nil, err
	}
	back, err := s.d.Relations.BlocksBetween(ctx, tx, blocked, blockers)
	if err != nil {
		return nil, err
	}
	mutual := make(map[Block]bool, len(back))
	for _, b := range back {
		mutual[Block{BlockerAccountID: b.BlockedAccountID, BlockedAccountID: b.BlockerAccountID}] = true
	}
	return slices.DeleteFunc(blocks, func(b Block) bool { return mutual[b] }), nil
}

// besideBlocked returns those of ids who still are to hear that attendee, whom they block, attends
// the event id: they attend it, attendee attends it and is neither suspended nor gone, and the block
// stands one way.
func (s *Service) besideBlocked(ctx context.Context, id, attendee string, ids []string) ([]string, error) {
	who, err := s.viewer(ctx, attendee)
	if err != nil || !who.Local || !who.Active {
		return nil, err
	}
	facts, err := s.d.Repository.AudienceFacts(ctx, nil, id, append([]string{attendee}, ids...))
	if err != nil || !facts[attendee].Answer.Attending() {
		return nil, err
	}
	blocks, err := s.oneWayBlocks(ctx, nil, ids, []string{attendee})
	if err != nil {
		return nil, err
	}
	var out []string
	for _, b := range blocks {
		if facts[b.BlockerAccountID].Answer.Attending() {
			out = append(out, b.BlockerAccountID)
		}
	}
	return out, nil
}

// beforeStart reports whether the event rec has a date that is still ahead at now.
func beforeStart(rec Record, now time.Time) bool {
	return rec.Scheduled() && now.Before(rec.Confirmation.Schedule.StartsAt)
}
