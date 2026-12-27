// SPDX-License-Identifier: AGPL-3.0-only

package gathering

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/mycroblog/my/internal/app/graph"
	appnotification "github.com/mycroblog/my/internal/app/notification"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/gathering"
)

// The blocks with the organizer or a co-organizer (ADR-0161 §18). Until an event starts, such a
// block, whoever made it, ends the attendance of the other: their answer, with its approval, and
// their answers to the date poll are withdrawn, which frees their place. A block between the
// organizer and a co-organizer first removes the co-organizer, and one between two co-organizers the
// blocked one. An invitation stays, and lifting the block brings nothing back.
//
// JobApplyBlocks does it once what caused it has committed: a block, a co-organizer named, or a
// start moved ahead again. It locks each event, as an answer does, and an answer reads the blocks
// under that lock (Service.barred): of an answer and a block that race, either the answer sees the
// block, or the job sees the answer.

// JobApplyBlocks withdraws from the events that have not started what the blocks with their
// organizers end. Its payload is applyBlocksPayload.
const JobApplyBlocks = "gathering.apply_blocks"

const (
	// applyBlocksEvents is how many events are listed at once, each of which has its own
	// transaction.
	applyBlocksEvents = 100
	// applyBlocksPeople is how many of the people who answered an event one transaction covers.
	applyBlocksPeople = 500
)

// applyBlocksPayload names either the two accounts of a block, or the event whose co-organizers or
// date changed.
type applyBlocksPayload struct {
	Blocker   string `json:"blocker,omitempty"`
	Blocked   string `json:"blocked,omitempty"`
	Gathering string `json:"gathering,omitempty"`
	// Named is the co-organizer just named.
	Named string `json:"named,omitempty"`
}

// Title is a title of an event and since when it had it.
type Title struct {
	GatheringID string
	Title       string
	Since       time.Time
}

// WithdrawalRepository is the part of Repository that the blocks with the organizers use.
type WithdrawalRepository interface {
	// UpcomingIDs returns at most limit events, in ID order after the event after ("" for the first),
	// that were not canceled and have not started at now; an event without a date has not started.
	UpcomingIDs(ctx context.Context, tx uow.Tx, now time.Time, after string, limit int) ([]string, error)
	// HostedUpcomingIDs is UpcomingIDs of the events that one of accountIDs organizes or
	// co-organizes.
	HostedUpcomingIDs(ctx context.Context, tx uow.Tx, accountIDs []string, now time.Time, after string, limit int) ([]string, error)
	// Respondents returns at most limit accounts with IDs after after ("" for the first) that have an
	// answer to an event, declined included, or to a candidate of its date poll, withdrawn or not,
	// each once, in the order of their IDs.
	Respondents(ctx context.Context, tx uow.Tx, gatheringID, after string, limit int) ([]string, error)
	// DeleteVotes deletes the answers of an account to the candidates of an event and returns how
	// many it deleted.
	DeleteVotes(ctx context.Context, tx uow.Tx, gatheringID, accountID string) (int, error)
	// Titles returns the titles that the events gatheringIDs had, the oldest first within an event,
	// with one query.
	Titles(ctx context.Context, tx uow.Tx, gatheringIDs []string) ([]Title, error)
}

// blockedOrganizers returns which of ids are in a block relation, either way, with one of
// organizers in tx, and which of them block one of organizers themselves but for except.
func (s *Service) blockedOrganizers(ctx context.Context, tx uow.Tx, ids, organizers []string, except string) (related, own map[string]bool, err error) {
	related, own = map[string]bool{}, map[string]bool{}
	made, err := s.d.Relations.BlocksBetween(ctx, tx, ids, organizers)
	if err != nil {
		return nil, nil, err
	}
	for _, b := range made {
		related[b.BlockerAccountID] = true
		if b.BlockedAccountID != except {
			own[b.BlockerAccountID] = true
		}
	}
	received, err := s.d.Relations.BlocksBetween(ctx, tx, organizers, ids)
	if err != nil {
		return nil, nil, err
	}
	for _, b := range received {
		related[b.BlockedAccountID] = true
	}
	return related, own, nil
}

// barred reports, in tx, whether a block with the organizer or a co-organizer keeps accountID from
// the event rec, as gathering.CanSee decides it: never the organizer.
func (s *Service) barred(ctx context.Context, tx uow.Tx, rec Record, accountID string) (bool, error) {
	if accountID == rec.OrganizerAccountID {
		return false, nil
	}
	others := slices.DeleteFunc(rec.organizerIDs(), func(id string) bool { return id == accountID })
	related, _, err := s.blockedOrganizers(ctx, tx, []string{accountID}, others, "")
	return related[accountID], err
}

// RegisterBlockProjectors subscribes the events to what may put an attendee in a block relation with
// an organizer before the start: graph.blocked and graph.blocks_created, a co-organizer named, and a
// new date of an event that had started. Each enqueues JobApplyBlocks in its transaction. A block
// always does between two local accounts, without looking for their events first: one of them may be
// becoming a co-organizer in a transaction that this one does not see. A remote account attends
// nothing.
func (s *Service) RegisterBlockProjectors(r *uow.Projectors) {
	r.Register(graph.EventBlocked, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		return s.enqueueBlocks(ctx, tx, e.(graph.Blocked))
	})
	r.Register(graph.EventBlocksCreated, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		return s.enqueueBlocks(ctx, tx, e.(graph.BlocksCreated).Blocks...)
	})
	r.Register(EventCoorganizerChanged, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		c := e.(CoorganizerChanged).Change
		if c.Change != gathering.CoorganizerAssigned {
			return nil
		}
		return s.enqueueApplyBlocks(ctx, tx, c.ID, applyBlocksPayload{Gathering: c.GatheringID, Named: c.AccountID})
	})
	r.Register(EventRescheduled, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(Rescheduled)
		if ev.Confirmation.ConfirmedAt.Before(ev.Previous.Schedule.StartsAt) {
			return nil
		}
		return s.enqueueApplyBlocks(ctx, tx, ev.Confirmation.ID, applyBlocksPayload{Gathering: ev.Confirmation.GatheringID})
	})
}

func (s *Service) enqueueBlocks(ctx context.Context, tx uow.Tx, blocks ...graph.Blocked) error {
	if s.d.Outbox == nil {
		return nil
	}
	var ids []string
	for _, b := range blocks {
		ids = append(ids, b.Block.BlockerAccountID, b.Block.BlockedAccountID)
	}
	slices.Sort(ids)
	local, err := s.d.Members.LocalAmong(ctx, tx, slices.Compact(ids))
	if err != nil {
		return err
	}
	var jobs []queue.NewJob
	for _, b := range blocks {
		if !local[b.Block.BlockerAccountID] || !local[b.Block.BlockedAccountID] {
			continue
		}
		j, err := applyBlocksJob(b.Block.ID, applyBlocksPayload{Blocker: b.Block.BlockerAccountID, Blocked: b.Block.BlockedAccountID})
		if err != nil {
			return err
		}
		jobs = append(jobs, j)
	}
	if len(jobs) == 0 {
		return nil
	}
	return s.d.Outbox.EnqueueTx(ctx, tx, jobs...)
}

func (s *Service) enqueueApplyBlocks(ctx context.Context, tx uow.Tx, cause string, p applyBlocksPayload) error {
	if s.d.Outbox == nil {
		return nil
	}
	j, err := applyBlocksJob(cause, p)
	if err != nil {
		return err
	}
	return s.d.Outbox.EnqueueTx(ctx, tx, j)
}

func applyBlocksJob(cause string, p applyBlocksPayload) (queue.NewJob, error) {
	b, err := json.Marshal(p)
	if err != nil {
		return queue.NewJob{}, err
	}
	return queue.NewJob{Type: JobApplyBlocks, Payload: b, IdempotencyKey: JobApplyBlocks + ":" + cause}, nil
}

// RegisterBlockJobs registers the handler of JobApplyBlocks on reg.
func (s *Service) RegisterBlockJobs(reg *queue.JobHandlerRegistry) {
	reg.Register(JobApplyBlocks, func(ctx context.Context, j queue.Job) queue.Result {
		var p applyBlocksPayload
		if err := json.Unmarshal(j.Payload, &p); err != nil {
			return queue.Fail(fmt.Errorf("decode %s: %w", JobApplyBlocks, err))
		}
		var err error
		switch {
		case p.Gathering != "":
			err = s.applyBlocksTo(ctx, p.Gathering, blockScope{named: p.Named})
		case p.Blocker != "" && p.Blocked != "":
			err = s.ApplyBlock(ctx, p.Blocker, p.Blocked)
		default:
			return queue.Fail(fmt.Errorf("%s: %w", JobApplyBlocks, errInvalidPayload))
		}
		if err != nil {
			return queue.Retry(0, err)
		}
		return queue.Done()
	})
}

// ApplyBlock applies the block of blocked by blocker to the events that either of them organizes or
// co-organizes and that have not started, as JobApplyBlocks does. A block lifted meanwhile changes
// nothing. It is safe to repeat.
func (s *Service) ApplyBlock(ctx context.Context, blocker, blocked string) error {
	pair := []string{blocker, blocked}
	return s.eachUpcoming(ctx, func(now time.Time, after string) ([]string, error) {
		return s.d.Repository.HostedUpcomingIDs(ctx, nil, pair, now, after, applyBlocksEvents)
	}, func(id string) error {
		return s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
			rec, ok, err := s.lockedUpcoming(ctx, tx, id)
			if err != nil || !ok {
				return err
			}
			return s.applyBlocksTx(ctx, tx, rec, pair, blockScope{})
		})
	})
}

// UpgradeBlockedAttendances applies every block to the events that have not started: the data upgrade
// step for the answers that the blocks made before JobApplyBlocks existed left behind. It tells
// nobody: those events left the attendees' sight when the block was made. It is safe to repeat.
func (s *Service) UpgradeBlockedAttendances(ctx context.Context) error {
	return s.eachUpcoming(ctx, func(now time.Time, after string) ([]string, error) {
		return s.d.Repository.UpcomingIDs(ctx, nil, now, after, applyBlocksEvents)
	}, func(id string) error { return s.applyBlocksTo(ctx, id, blockScope{quiet: true}) })
}

// eachUpcoming calls apply with each event of the pages that list returns.
func (s *Service) eachUpcoming(ctx context.Context, list func(now time.Time, after string) ([]string, error), apply func(id string) error) error {
	now := s.now()
	for after := ""; ; {
		ids, err := list(now, after)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := apply(id); err != nil {
				return fmt.Errorf("gathering: apply the blocks to the event %s: %w", id, err)
			}
		}
		if len(ids) < applyBlocksEvents {
			return nil
		}
		after = ids[len(ids)-1]
	}
}

// blockScope is how applyBlocksTx tells those whose attendance it ends.
type blockScope struct {
	// named is the co-organizer just named, "" for none. Someone who blocks them is told, unlike
	// someone who left by a block they made.
	named string
	// quiet tells nobody.
	quiet bool
}

// applyBlocksTo applies the blocks to the event id and everyone who answered it, a transaction for
// each applyBlocksPeople of them.
func (s *Service) applyBlocksTo(ctx context.Context, id string, scope blockScope) error {
	for after := ""; ; {
		var people []string
		err := s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
			people = nil
			rec, ok, err := s.lockedUpcoming(ctx, tx, id)
			if err != nil || !ok {
				return err
			}
			if people, err = s.d.Repository.Respondents(ctx, tx, id, after, applyBlocksPeople); err != nil {
				return err
			}
			return s.applyBlocksTx(ctx, tx, rec, people, scope)
		})
		if err != nil {
			return err
		}
		if len(people) < applyBlocksPeople {
			return nil
		}
		after = people[len(people)-1]
	}
}

// lockedUpcoming locks the event id in tx and returns it; ok is false when it is gone, was canceled,
// or started, after which its records stay as they are.
func (s *Service) lockedUpcoming(ctx context.Context, tx uow.Tx, id string) (rec Record, ok bool, err error) {
	if err := s.d.Repository.LockGathering(ctx, tx, id); err != nil {
		return Record{}, false, err
	}
	rec, err = s.d.Repository.FindGathering(ctx, tx, id)
	if errors.Is(err, ErrNotFound) {
		return Record{}, false, nil
	}
	if err != nil {
		return Record{}, false, err
	}
	started := rec.Scheduled() && !s.now().Before(rec.Confirmation.Schedule.StartsAt)
	return rec, rec.Cancellation == nil && !started, nil
}

// applyBlocksTx applies, in tx, the blocks in force to the locked event rec: it removes the
// co-organizers whom a block among the organizers removes, and then ends the attendance of those of
// them and of people who are in a block relation with one of the organizers left. It tells each whose
// attendance it ended (event_attendance_ended), but not who made the block, unless scope says
// otherwise, nor someone who only declined, since they were not coming.
func (s *Service) applyBlocksTx(ctx context.Context, tx uow.Tx, rec Record, people []string, scope blockScope) error {
	now := s.now()
	rec, removed, err := s.removeBlockedCoorganizers(ctx, tx, rec, now)
	if err != nil {
		return err
	}
	ids := slices.Clone(removed)
	for _, id := range people {
		if !rec.Organizes(id) && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	related, own, err := s.blockedOrganizers(ctx, tx, ids, rec.organizerIDs(), scope.named)
	if err != nil {
		return err
	}
	var tell []string
	for _, id := range ids {
		if !related[id] {
			continue
		}
		ended, err := s.withdrawTx(ctx, tx, rec, id, now)
		if err != nil {
			return err
		}
		if (ended || slices.Contains(removed, id)) && !own[id] && !scope.quiet {
			tell = append(tell, id)
		}
	}
	if len(tell) == 0 || s.d.Notifier == nil {
		return nil
	}
	// Here rather than in a job: the event is out of their sight, and nothing is left to check again.
	return s.d.Notifier.NotifyEventTx(ctx, tx, appnotification.EventNotice{
		Kind: appnotification.EventAttendanceEnded, GatheringID: rec.ID, At: now,
		Mail: appnotification.EventMail{Title: rec.Revision.Settings.Title},
	}, tell)
}

// removeBlockedCoorganizers removes in tx the co-organizers of rec in a block relation with its
// organizer, and of two co-organizers in one the blocked one, or the one named last when they block
// each other. It returns rec without them and who they are.
func (s *Service) removeBlockedCoorganizers(ctx context.Context, tx uow.Tx, rec Record, now time.Time) (Record, []string, error) {
	if len(rec.Coorganizers) == 0 {
		return rec, nil, nil
	}
	organizers := rec.organizerIDs()
	found, err := s.d.Relations.BlocksBetween(ctx, tx, organizers, organizers)
	if err != nil || len(found) == 0 {
		return rec, nil, err
	}
	blocks := make(map[Block]bool, len(found))
	for _, b := range found {
		blocks[b] = true
	}
	var removed []string
	// The organizer comes first, then the co-organizers in the order they were named.
	for i, a := range organizers {
		for _, b := range organizers[i+1:] {
			if slices.Contains(removed, a) || slices.Contains(removed, b) {
				continue
			}
			switch {
			case blocks[Block{BlockerAccountID: a, BlockedAccountID: b}]:
				removed = append(removed, b)
			case !blocks[Block{BlockerAccountID: b, BlockedAccountID: a}]:
			case i == 0: // the organizer stays, whoever made the block
				removed = append(removed, b)
			default:
				removed = append(removed, a)
			}
		}
	}
	for _, id := range removed {
		c := CoorganizerChange{ID: s.d.IDs.NewID(), GatheringID: rec.ID, AccountID: id, Change: gathering.CoorganizerRemoved, ChangedAt: now}
		if err := s.d.Repository.InsertCoorganizerChange(ctx, tx, c); err != nil {
			return Record{}, nil, err
		}
		if err := tx.Emit(ctx, CoorganizerChanged{Change: c}); err != nil {
			return Record{}, nil, err
		}
	}
	rec.Coorganizers = slices.DeleteFunc(slices.Clone(rec.Coorganizers), func(c Coorganizer) bool { return slices.Contains(removed, c.AccountID) })
	return rec, removed, nil
}

// withdrawTx withdraws in tx the answer of accountID to the event rec, whose approval goes with it,
// and its answers to the date poll. It reports whether the account was coming, or answered a poll
// that is still open.
func (s *Service) withdrawTx(ctx context.Context, tx uow.Tx, rec Record, accountID string, now time.Time) (bool, error) {
	votes, err := s.d.Repository.DeleteVotes(ctx, tx, rec.ID, accountID)
	if err != nil {
		return false, err
	}
	a, err := s.d.Repository.FindAttendee(ctx, tx, rec.ID, accountID)
	if errors.Is(err, ErrNotFound) {
		return votes > 0 && !rec.Scheduled(), nil
	}
	if err != nil {
		return false, err
	}
	r := RSVP{ID: s.d.IDs.NewID(), GatheringID: rec.ID, AccountID: accountID, Answer: gathering.AnswerWithdrawn, AnsweredAt: now}
	if err := s.d.Repository.InsertRSVP(ctx, tx, r); err != nil {
		return false, err
	}
	return a.Answer.Attending(), tx.Emit(ctx, Answered{RSVP: r})
}

// TitleAt asks for the title that an event had at a time.
type TitleAt struct {
	GatheringID string
	At          time.Time
}

// TitlesAt returns the title that each of asked had, in their order, "" for an event that is gone or
// whose title was erased, with one query. It checks no visibility: an event_attendance_ended names an
// event that its recipient no longer sees, as it was called when they did.
func (s *Service) TitlesAt(ctx context.Context, asked []TitleAt) ([]string, error) {
	ids := make([]string, len(asked))
	for i, a := range asked {
		ids[i] = a.GatheringID
	}
	slices.Sort(ids)
	titles, err := s.d.Repository.Titles(ctx, nil, slices.Compact(ids))
	if err != nil {
		return nil, err
	}
	out := make([]string, len(asked))
	for i, a := range asked {
		for _, t := range titles {
			if t.GatheringID == a.GatheringID && !t.Since.After(a.At) {
				out[i] = t.Title
			}
		}
	}
	return out, nil
}
