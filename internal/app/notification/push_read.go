// SPDX-License-Identifier: AGPL-3.0-only

package notification

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/notification"
)

// The messages about reads: a subscription that asks for them (PushSubscription.NotificationsRead)
// is told when its account reads notifications on another device, so that a client that holds no
// stream can take its notifications and its badge away. A message is the state when it is sent and
// not one read, so the reads of a few seconds share one, and a message that replaces an
// undelivered one loses nothing.

const (
	// pushReadWindow is the span of time whose reads share one message.
	pushReadWindow = 5 * time.Second
	// pushReadGrace is how long after the window's end its job runs: the time that the last
	// transaction of the window has to commit, so that the job sees every read it stands for.
	pushReadGrace = time.Second
	// maxPushReadIDs bounds PushReadPayload.IDs, so that the payload fits in the 3993 bytes of a
	// message.
	maxPushReadIDs = 90
)

// PushTypeRead is the type of a message about reads, which is no notification.Type.
const PushTypeRead = "notifications_read"

// PushReadPayload is the JSON document of a message about reads.
type PushReadPayload struct {
	// Type is PushTypeRead.
	Type string `json:"type"`
	// LastReadID is the read marker; "" when the account has none.
	LastReadID string `json:"last_read_id,omitempty"`
	// UnreadCount is Service.UnreadCount, as the subscription's client reads it.
	UnreadCount int64 `json:"unread_count"`
	// IDs are the newest notifications read on their own past the marker, newest first.
	IDs []string `json:"ids,omitempty"`
}

// PushReads reads what a message about reads tells. *Service implements it.
type PushReads interface {
	ReadMarker(ctx context.Context, accountID string) (notification.ReadMarker, error)
	UnreadCount(ctx context.Context, accountID string, withoutModerator bool) (int64, error)
	NewestReads(ctx context.Context, accountID string, limit int, withoutModerator bool) ([]string, error)
}

// NewestReads returns the newest of the notifications that accountID read on their own past its
// marker, newest first, from its limit newest; withoutModerator leaves out the moderator
// notifications.
func (s *Service) NewestReads(ctx context.Context, accountID string, limit int, withoutModerator bool) ([]string, error) {
	reads, err := s.d.Repository.NewestReads(ctx, accountID, limit)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, r := range reads {
		if _, moderator := notification.ModeratorPermission(r.Type); moderator && withoutModerator {
			continue
		}
		ids = append(ids, r.ID)
	}
	return ids, nil
}

// enqueueRead enqueues JobPush for each subscription of by's account that is told of its reads,
// but the one of the grant that read. Its idempotency key names the window of now, and the job
// runs after the window, so that every read is in the state that a later job sends. A nil Pusher
// pushes nothing.
func (p *Pusher) enqueueRead(ctx context.Context, tx uow.Tx, by Reader, now time.Time) error {
	if p == nil || p.Repository == nil || p.Outbox == nil {
		return nil
	}
	subs, err := p.Repository.PushSubscriptionsOfReads(ctx, tx, by.AccountID)
	if err != nil {
		return err
	}
	end := now.Truncate(pushReadWindow).Add(pushReadWindow)
	var jobs []queue.NewJob
	for _, sub := range subs {
		if sub.TokenFamilyID == by.TokenFamilyID {
			continue
		}
		payload, err := json.Marshal(pushJob{SubscriptionID: sub.ID, AccountID: by.AccountID, Reads: true})
		if err != nil {
			return err
		}
		jobs = append(jobs, queue.NewJob{
			Type: JobPush, Payload: payload, RunAt: end.Add(pushReadGrace),
			IdempotencyKey: fmt.Sprintf("%s:reads:%s:%d", JobPush, sub.ID, end.Unix()),
		})
	}
	if len(jobs) == 0 {
		return nil
	}
	return p.Outbox.EnqueueTx(ctx, tx, jobs...)
}

// pushReads sends sub the state of its account's reads now.
func (s *PushService) pushReads(ctx context.Context, sub notification.PushSubscription) queue.Result {
	if s.d.Reads == nil {
		return queue.Done()
	}
	switch deactivated, err := s.d.Audience.Deactivated(ctx, sub.AccountID); {
	case err != nil:
		return queue.Retry(0, err)
	case deactivated:
		return queue.Done()
	}
	payload, err := s.readMessage(ctx, sub)
	if err != nil {
		return queue.Retry(0, err)
	}
	// One topic for every message about reads: the newest replaces the undelivered one before it.
	return s.send(ctx, sub, "the reads", PushMessage{Payload: payload, TTL: PushTTL, Topic: PushTypeRead, Urgency: PushUrgencyLow})
}

func (s *PushService) readMessage(ctx context.Context, sub notification.PushSubscription) ([]byte, error) {
	m, err := s.d.Reads.ReadMarker(ctx, sub.AccountID)
	if err != nil {
		return nil, err
	}
	n, withoutModerator, err := s.unread(ctx, sub)
	if err != nil {
		return nil, err
	}
	ids, err := s.d.Reads.NewestReads(ctx, sub.AccountID, maxPushReadIDs, withoutModerator)
	if err != nil {
		return nil, err
	}
	return json.Marshal(PushReadPayload{Type: PushTypeRead, LastReadID: m.LastReadID, UnreadCount: n, IDs: ids})
}

// unread returns the unread count as the client of sub reads it, and whether that client is not
// told of the moderator notifications.
func (s *PushService) unread(ctx context.Context, sub notification.PushSubscription) (n int64, withoutModerator bool, err error) {
	firstParty, err := s.d.Audience.FirstParty(ctx, sub.TokenFamilyID)
	if err != nil {
		return 0, false, err
	}
	n, err = s.d.Reads.UnreadCount(ctx, sub.AccountID, !firstParty)
	return n, !firstParty, err
}
