// SPDX-License-Identifier: AGPL-3.0-only

package identity

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/mycroblog/my/internal/app/account"
	appmoderation "github.com/mycroblog/my/internal/app/moderation"
	"github.com/mycroblog/my/internal/app/uow"
)

// BearerAccountStateTTL is how long AuthenticateBearer uses, in its process, the lifecycle state of
// a user's local account and whether moderation forbids it to log in, before it reads them again:
// a deactivation, a scheduled deletion or a login restriction that another process records takes
// effect on authentication at most this late (ADR-0090 §19). The access token is read on every
// request, and the actions that end an account's use of the app revoke its tokens in their
// transaction, so those refuse the next request anyway.
const BearerAccountStateTTL = 5 * time.Second

// bearerAccountStatesMax bounds the users whose account state a process keeps: past it, those
// whose time ended are dropped, and when none has, nothing more is kept.
const bearerAccountStatesMax = 16384

// bearerAccountState is what AuthenticateBearer reads of a user's local account outside the
// identity module.
type bearerAccountState struct {
	// found is false when the user has no local account.
	found     bool
	accountID string
	active    bool
	// deletionDueAt is set when the account's deletion is scheduled.
	deletionDueAt *time.Time
	deactivated   bool
	// deactivationDueAt is when a deactivated account is deleted.
	deactivationDueAt time.Time
	restricted        bool
	until             time.Time
}

// bearerAccountStates holds bearerAccountState by user ID, each until its until. It is safe for
// concurrent use; its zero value is empty.
type bearerAccountStates struct {
	mu     sync.Mutex
	states map[string]bearerAccountState
}

func (c *bearerAccountStates) get(userID string, now time.Time) (bearerAccountState, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	st, ok := c.states[userID]
	if !ok || !now.Before(st.until) {
		return bearerAccountState{}, false
	}
	return st, true
}

func (c *bearerAccountStates) put(userID string, st bearerAccountState, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.states == nil {
		c.states = map[string]bearerAccountState{}
	}
	if len(c.states) >= bearerAccountStatesMax {
		for id, s := range c.states {
			if !now.Before(s.until) {
				delete(c.states, id)
			}
		}
		if len(c.states) >= bearerAccountStatesMax {
			return
		}
	}
	c.states[userID] = st
}

// forgetAccount drops the state of the user whose local account is accountID.
func (c *bearerAccountStates) forgetAccount(accountID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for id, st := range c.states {
		if st.found && st.accountID == accountID {
			delete(c.states, id)
		}
	}
}

// bearerAccountState returns the state of a user's local account for AuthenticateBearer: the one
// this process read less than BearerAccountStateTTL ago, or a new read, kept for that long.
func (s *Service) bearerAccountState(ctx context.Context, userID string) (bearerAccountState, error) {
	now := s.d.Clock.Now()
	if st, ok := s.bearerStates.get(userID, now); ok {
		return st, nil
	}
	st, err := s.readAccountState(ctx, userID)
	if err != nil {
		return bearerAccountState{}, err
	}
	st.until = now.Add(BearerAccountStateTTL)
	s.bearerStates.put(userID, st, now)
	return st, nil
}

// readAccountState reads the lifecycle state of a user's local account and whether moderation
// forbids it to log in.
func (s *Service) readAccountState(ctx context.Context, userID string) (bearerAccountState, error) {
	life, err := s.d.Accounts.UserLifecycle(ctx, userID)
	switch {
	case errors.Is(err, account.ErrNotFound):
		return bearerAccountState{}, nil
	case err != nil:
		return bearerAccountState{}, err
	}
	st := bearerAccountState{found: true, accountID: life.AccountID, active: life.Active(), deactivated: life.Deactivated()}
	if life.DeletionScheduled() {
		st.deletionDueAt = life.DeletionDueAt
	}
	if st.deactivated {
		st.deactivationDueAt = life.DeactivationDueAt()
	}
	if st.restricted, err = s.loginRestricted(ctx, life.AccountID); err != nil {
		return bearerAccountState{}, err
	}
	return st, nil
}

// RegisterAccountStateHooks makes AuthenticateBearer read again, once a change commits in this
// process, the state of an account whose lifecycle or restrictions it changed: a change in
// another process takes effect at most BearerAccountStateTTL late.
func (s *Service) RegisterAccountStateHooks(r *uow.Projectors) {
	r.OnCommit(account.EventLifecycleEventRecorded, func(_ context.Context, e uow.Event) {
		s.bearerStates.forgetAccount(e.(account.LifecycleEventRecorded).Event.AccountID)
	})
	r.OnCommit(appmoderation.EventAccountRestrictionsChanged, func(_ context.Context, e uow.Event) {
		s.bearerStates.forgetAccount(e.(appmoderation.AccountRestrictionsChanged).AccountID)
	})
	r.OnCommit(appmoderation.EventAccountRestrictionsExpired, func(_ context.Context, e uow.Event) {
		s.bearerStates.forgetAccount(e.(appmoderation.AccountRestrictionsExpired).AccountID)
	})
}
