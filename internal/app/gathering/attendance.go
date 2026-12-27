// SPDX-License-Identifier: AGPL-3.0-only

package gathering

import (
	"context"
	"errors"
	"time"

	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/gathering"
)

// ErrNotAttending reports an approval of an account that does not answer going or maybe.
var ErrNotAttending = errors.New("gathering: the account does not attend the event")

// ErrAttendeeOrganizes reports an approval, or its revocation, of the organizer or a co-organizer,
// who always sees the places of the event (ADR-0161 §6).
var ErrAttendeeOrganizes = errors.New("gathering: the account organizes the event")

// Answer records the answer of accountID to the event id (ADR-0161 §8): going, maybe, or
// declined, changed as often as the account likes until the event starts. A new answer of going
// to an event whose attendees who answer going reached its capacity fails with ErrFull; maybe
// and declined never do. An answer of declined ends an approval; on an event whose attendees are
// approved automatically, an answer of going or maybe is approved (approveAttendees). It fails with ErrNotFound,
// ErrInvalidAnswer, ErrClosed for an event that started or was canceled, and ErrUnscheduled for
// an event whose date poll was not confirmed yet.
func (s *Service) Answer(ctx context.Context, accountID, id string, answer gathering.Answer) (View, error) {
	if !answer.Valid() {
		return View{}, ErrInvalidAnswer
	}
	if _, err := s.Get(ctx, accountID, id); err != nil {
		return View{}, err
	}
	now := s.now()
	err := s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		// The lock serializes the answers of the event, so that the count of going holds.
		if err := s.d.Repository.LockGathering(ctx, tx, id); err != nil {
			return err
		}
		rec, err := s.d.Repository.FindGathering(ctx, tx, id)
		if err != nil {
			return err
		}
		if rec.Cancellation != nil {
			return ErrClosed
		}
		if !rec.Scheduled() {
			return ErrUnscheduled
		}
		if !now.Before(rec.Head.Schedule.StartsAt) {
			return ErrClosed
		}
		// Under the lock: a block that committed since the check above (JobApplyBlocks).
		if barred, err := s.barred(ctx, tx, rec, accountID); err != nil {
			return err
		} else if barred {
			return ErrNotFound
		}
		cur, err := s.d.Repository.FindAttendee(ctx, tx, id, accountID)
		switch {
		case errors.Is(err, ErrNotFound):
		case err != nil:
			return err
		case cur.Answer == answer:
			return nil
		}
		capacity := rec.Revision.Settings.Capacity
		if answer == gathering.AnswerGoing && capacity > 0 && rec.Head.GoingCount >= capacity {
			return ErrFull
		}
		r := RSVP{ID: s.d.IDs.NewID(), GatheringID: id, AccountID: accountID, Answer: answer, AnsweredAt: now}
		if err := s.d.Repository.InsertRSVP(ctx, tx, r); err != nil {
			return err
		}
		if err := tx.Emit(ctx, Answered{RSVP: r}); err != nil {
			return err
		}
		if err := s.approveAttendees(ctx, tx, rec, accountID, rec.OrganizerAccountID, now); err != nil {
			return err
		}
		// Without an answer before, cur is the zero Attendee, which does not attend.
		if !answer.Attending() || cur.Answer.Attending() {
			return nil
		}
		return emitJoined(ctx, tx, id, []RSVP{r}, false)
	})
	if err != nil {
		return View{}, err
	}
	return s.Get(ctx, accountID, id)
}

// Attendees returns at most limit attendees of the event id who answer going or maybe, in the
// order of their answers, after the answer afterRSVPID unless it is "", and whether more follow;
// every viewer of the event sees them (ADR-0161 §8). The organizer and the co-organizers among
// them are Organizes and Approved, whatever was recorded of their approval. It fails with
// ErrNotFound.
func (s *Service) Attendees(ctx context.Context, accountID, id, afterRSVPID string, limit int) ([]Attendee, bool, error) {
	v, err := s.Get(ctx, accountID, id)
	if err != nil {
		return nil, false, err
	}
	as, err := s.d.Repository.Attendees(ctx, nil, id, afterRSVPID, limit+1)
	if err != nil {
		return nil, false, err
	}
	more := len(as) > limit
	if more {
		as = as[:limit]
	}
	for i := range as {
		as[i] = withOrganizes(v.Record, as[i])
	}
	return as, more, nil
}

// withOrganizes returns a with Organizes set from rec, and Approved with it: the organizer and the
// co-organizers always see the places, so they never wait for an approval (ADR-0161 §6).
func withOrganizes(rec Record, a Attendee) Attendee {
	if rec.Organizes(a.AccountID) {
		a.Organizes, a.Approved = true, true
	}
	return a
}

// Approve approves the answer of accountID, an attendee who answers going or maybe, by
// byAccountID, the organizer or a co-organizer (ADR-0161 §6): the attendee sees the places that
// the event shows to the approved. An approved attendee stays approved. It fails with ErrNotFound,
// ErrNotOrganizer, ErrClosed, ErrAttendeeOrganizes for an accountID that organizes or
// co-organizes the event, and ErrNotAttending.
func (s *Service) Approve(ctx context.Context, byAccountID, id, accountID string) (Attendee, error) {
	return s.changeApproval(ctx, byAccountID, id, accountID, gathering.Approved)
}

// RevokeApproval revokes the approval of accountID, by the organizer or a co-organizer. An
// attendee who is not approved stays so. It fails as Approve does, but for ErrNotAttending, and
// with ErrNotFound for an account that did not answer.
func (s *Service) RevokeApproval(ctx context.Context, byAccountID, id, accountID string) (Attendee, error) {
	return s.changeApproval(ctx, byAccountID, id, accountID, gathering.ApprovalRevoked)
}

// approveAttendees approves, in tx, by byAccountID, the attendees of the event rec whose
// attendees are approved automatically (ADR-0161 §6): those who answer going or maybe, are not
// approved, and whose approval was not revoked last, but the organizer and the co-organizers,
// who are always approved; only accountID unless it is "". On an event whose attendees are
// approved by hand, it does nothing.
func (s *Service) approveAttendees(ctx context.Context, tx uow.Tx, rec Record, accountID, byAccountID string, now time.Time) error {
	if rec.Revision.Settings.AttendeeApproval != gathering.AttendeeApprovalAutomatic {
		return nil
	}
	ids, err := s.d.Repository.ApprovableAttendees(ctx, tx, rec.ID, accountID)
	if err != nil {
		return err
	}
	for _, a := range ids {
		if rec.Organizes(a) {
			continue
		}
		ap := Approval{ID: s.d.IDs.NewID(), GatheringID: rec.ID, AccountID: a, Change: gathering.Approved, ChangedByAccountID: byAccountID, ChangedAt: now}
		if err := s.d.Repository.InsertApproval(ctx, tx, ap); err != nil {
			return err
		}
		if err := tx.Emit(ctx, ApprovalChanged{Approval: ap}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) changeApproval(ctx context.Context, byAccountID, id, accountID string, change gathering.ApprovalChange) (Attendee, error) {
	if _, err := s.organizing(ctx, byAccountID, id); err != nil {
		return Attendee{}, err
	}
	var out Attendee
	err := s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		if err := s.d.Repository.LockGathering(ctx, tx, id); err != nil {
			return err
		}
		// Under the lock, so that a co-organizer named or removed meanwhile counts.
		rec, err := s.d.Repository.FindGathering(ctx, tx, id)
		if err != nil {
			return err
		}
		if rec.Organizes(accountID) {
			return ErrAttendeeOrganizes
		}
		a, err := s.d.Repository.FindAttendee(ctx, tx, id, accountID)
		switch {
		case errors.Is(err, ErrNotFound) && change == gathering.Approved:
			return ErrNotAttending
		case err != nil:
			return err
		case change == gathering.Approved && !a.Answer.Attending():
			return ErrNotAttending
		case a.Approved == (change == gathering.Approved):
			out = a
			return nil
		}
		ap := Approval{ID: s.d.IDs.NewID(), GatheringID: id, AccountID: accountID, Change: change, ChangedByAccountID: byAccountID, ChangedAt: s.now()}
		if err := s.d.Repository.InsertApproval(ctx, tx, ap); err != nil {
			return err
		}
		if err := tx.Emit(ctx, ApprovalChanged{Approval: ap}); err != nil {
			return err
		}
		out, err = s.d.Repository.FindAttendee(ctx, tx, id, accountID)
		return err
	})
	return out, err
}
