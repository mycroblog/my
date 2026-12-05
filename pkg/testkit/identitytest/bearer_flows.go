// SPDX-License-Identifier: AGPL-3.0-only

package identitytest

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appidentity "github.com/mycroblog/my/internal/app/identity"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/account"
	"github.com/mycroblog/my/internal/domain/identity"
)

// The cases of AccountFlows on the bearer tokens of client API requests: what refuses a token
// refuses it on the very next request, and the last use of a token family is recorded without a
// write per request.

// wantBearer fails t unless AuthenticateBearer of token by s fails with want, or works when want is
// nil.
func wantBearer(t *testing.T, s *appidentity.Service, token string, want error, what string) {
	t.Helper()
	b, err := s.AuthenticateBearer(t.Context(), token)
	switch {
	case want == nil && err != nil:
		t.Errorf("AuthenticateBearer(%s) = %v, want it to work", what, err)
	case want != nil && !errors.Is(err, want):
		t.Errorf("AuthenticateBearer(%s) = %+v, %v; want %v", what, b, err, want)
	}
}

// bearerRefusalsTakeEffectAtOnce checks that a token that just authenticated a request stops on
// the next one, with the clock standing still, once it is revoked or its user may no longer use
// the app (login restricted, deactivated, pending, rejected), and works again on the next one once
// the user may.
func bearerRefusalsTakeEffectAtOnce(t *testing.T, e *AccountEnv) {
	ctx := t.Context()
	policy := loginPolicy{}
	e.Identity = e.newIdentityWith(func(d *appidentity.Deps) { d.Logins = policy })
	alice := e.Register(t, "alice")
	tokens, _ := e.WebTokensFor(t, alice.User.ID)
	bob := e.Register(t, "bob")
	bobTokens, _ := e.WebTokensFor(t, bob.User.ID)
	wantBearer(t, e.Identity, tokens.AccessToken, nil, "a new token")

	// A login restriction, and its end.
	policy[alice.AccountID] = true
	wantBearer(t, e.Identity, tokens.AccessToken, appidentity.ErrAccountUnavailable, "right after a login restriction")
	wantBearer(t, e.Identity, bobTokens.AccessToken, nil, "another user's token during the restriction")
	delete(policy, alice.AccountID)
	wantBearer(t, e.Identity, tokens.AccessToken, nil, "right after the restriction ended")

	// A deactivation, and the reactivation.
	record := func(kind account.LifecycleKind) {
		t.Helper()
		if _, err := e.Accounts.RecordLifecycleEvent(ctx, appaccount.LifecycleInput{
			AccountID: alice.AccountID, Kind: kind, InitiatedBy: account.InitiatedBySelf,
		}); err != nil {
			t.Fatalf("RecordLifecycleEvent(%s) = %v", kind, err)
		}
	}
	record(account.LifecycleDeactivated)
	wantBearer(t, e.Identity, tokens.AccessToken, appidentity.ErrAccountUnavailable, "right after a deactivation")
	record(account.LifecycleReactivated)
	wantBearer(t, e.Identity, tokens.AccessToken, nil, "right after the reactivation")

	// A registration state that does not let the user in, and one that does.
	for _, step := range []struct {
		state identity.RegistrationState
		want  error
	}{
		{identity.RegistrationPending, appidentity.ErrAccountUnavailable},
		{identity.RegistrationApproved, nil},
		{identity.RegistrationRejected, appidentity.ErrAccountUnavailable},
	} {
		err := e.H.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
			return e.H.Identity.UpsertRegistrationState(ctx, tx, identity.UserRegistrationState{UserID: alice.User.ID, State: step.state, Since: e.Clock.Now()})
		})
		if err != nil {
			t.Fatalf("UpsertRegistrationState(%s) = %v", step.state, err)
		}
		wantBearer(t, e.Identity, tokens.AccessToken, step.want, "right after the registration state became "+string(step.state))
	}

	// A revocation.
	wantBearer(t, e.Identity, bobTokens.AccessToken, nil, "bob's token before its revocation")
	if err := e.Identity.RevokeToken(ctx, appidentity.RevokeRequest{ClientCredentials: WebCreds, Token: bobTokens.AccessToken}); err != nil {
		t.Fatalf("RevokeToken = %v", err)
	}
	wantBearer(t, e.Identity, bobTokens.AccessToken, appidentity.ErrInvalidAccessToken, "right after the revocation")
	e.WantAccess(t, bobTokens.AccessToken, false, "right after the revocation")
}

// bearerWaitsForVerificationAndApproval checks that a sign-up's token is refused while its address
// is unverified or its registration pending, and works on the request right after the
// verification or the approval.
func bearerWaitsForVerificationAndApproval(t *testing.T, e *AccountEnv) {
	ctx := t.Context()
	open := e.Registration(identity.RegistrationOpen, true)
	in := SignUpInput("alice")
	alice := open.MustSignUp(t, in)
	tokens, _ := e.WebTokensFor(t, alice.User.ID)
	wantBearer(t, open.Service, tokens.AccessToken, appidentity.ErrAccountUnavailable, "an unverified sign-up")
	if _, err := open.VerifyEmail(ctx, open.lastToken(t, in.Email)); err != nil {
		t.Fatalf("VerifyEmail = %v", err)
	}
	wantBearer(t, open.Service, tokens.AccessToken, nil, "right after the verification")

	approval := e.Registration(identity.RegistrationApproval, false)
	bob := approval.MustSignUp(t, SignUpInput("bob"))
	bobTokens, _ := e.WebTokensFor(t, bob.User.ID)
	wantBearer(t, approval.Service, bobTokens.AccessToken, appidentity.ErrAccountUnavailable, "a pending sign-up")
	if _, err := approval.DecideRegistration(ctx, appidentity.DecideInput{UserID: bob.User.ID, Decision: identity.DecisionApproved}); err != nil {
		t.Fatalf("DecideRegistration = %v", err)
	}
	wantBearer(t, approval.Service, bobTokens.AccessToken, nil, "right after the approval")
}

// countingKV counts the IncrBy calls on a KeyValueStore.
type countingKV struct {
	kernel.KeyValueStore
	mu     sync.Mutex
	incrBy int
}

func (c *countingKV) IncrBy(ctx context.Context, namespace, key string, n int64, ttl time.Duration) (int64, error) {
	c.mu.Lock()
	c.incrBy++
	c.mu.Unlock()
	return c.KeyValueStore.IncrBy(ctx, namespace, key, n, ttl)
}

func (c *countingKV) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.incrBy
}

// bearerLastUseSkipsACounterStartedElsewhere checks the throttle of the last use (ADR-0090 §5)
// across two processes on one store: a process that finds the counter of a family started by the
// other takes nothing from it for LastUseRecheck, and records the use once the counter has ended
// and LastUseRecheck has passed.
func bearerLastUseSkipsACounterStartedElsewhere(t *testing.T, e *AccountEnv) {
	ctx := t.Context()
	e.ThirdPartyApp(t)
	alice := e.Register(t, "alice")
	req := appidentity.AuthorizationRequest{
		ResponseType: "code", ClientID: contractAppClientID, RedirectURI: contractAppRedirect,
		CodeChallenge: identity.S256Challenge(ContractCodeVerifier), CodeChallengeMethod: "S256",
	}
	tokens, err := e.Identity.ExchangeAuthorizationCode(ctx, appidentity.CodeExchange{
		ClientCredentials: appCreds, Code: e.code(t, req, alice.User.ID), RedirectURI: contractAppRedirect, CodeVerifier: ContractCodeVerifier,
	})
	if err != nil {
		t.Fatalf("ExchangeAuthorizationCode = %v", err)
	}
	lastUsed := func(what string) *time.Time {
		t.Helper()
		apps, err := e.Identity.AuthorizedApps(ctx, alice.User.ID)
		if err != nil || len(apps) != 1 {
			t.Fatalf("AuthorizedApps(%s) = %+v, %v; want the app", what, apps, err)
		}
		return apps[0].LastUsedAt
	}

	// This process starts the family's counter and records the use.
	first := e.Identity
	first.RecordBearerUse(ctx, tokens.AccessToken)
	start := e.Clock.Now()
	if got := lastUsed("after the first use"); got == nil || !got.Equal(start) {
		t.Fatalf("LastUsedAt after the first use = %v, want %v", got, start)
	}

	// Another process, on the same store, finds the counter started near the end of its interval.
	kv := &countingKV{KeyValueStore: e.kv}
	other := e.newIdentityWith(func(d *appidentity.Deps) { d.KV = kv })
	e.Clock.Set(start.Add(appidentity.LastUsedInterval - time.Minute))
	// A token of the same family that stays valid past the counter's end (AccessTokenTTL).
	tokens, err = first.RefreshAccessToken(ctx, appidentity.RefreshRequest{ClientCredentials: appCreds, RefreshToken: tokens.RefreshToken})
	if err != nil {
		t.Fatalf("RefreshAccessToken = %v", err)
	}
	other.RecordBearerUse(ctx, tokens.AccessToken)
	found := e.Clock.Now()
	if kv.count() == 0 {
		t.Fatal("RecordBearerUse in another process did not count the use in the store")
	}
	// Within LastUseRecheck, also past the end of the counter, it takes nothing from the store.
	for _, after := range []time.Duration{time.Second, 2 * time.Minute, appidentity.LastUseRecheck - time.Second} {
		e.Clock.Set(found.Add(after))
		before := kv.count()
		other.RecordBearerUse(ctx, tokens.AccessToken)
		if got := kv.count() - before; got != 0 {
			t.Errorf("RecordBearerUse %v after finding the counter started elsewhere incremented the store %d times, want none within %v", after, got, appidentity.LastUseRecheck)
		}
	}
	if _, err := other.AuthenticateBearer(ctx, tokens.AccessToken); err != nil {
		t.Errorf("AuthenticateBearer in the other process = %v", err)
	}
	// After LastUseRecheck it looks again, finds the counter ended, and records the use.
	e.Clock.Set(found.Add(appidentity.LastUseRecheck + time.Second))
	before := kv.count()
	other.RecordBearerUse(ctx, tokens.AccessToken)
	if kv.count() == before {
		t.Errorf("RecordBearerUse after LastUseRecheck did not look at the store again")
	}
	if got, want := lastUsed("after LastUseRecheck"), e.Clock.Now(); got == nil || !got.Equal(want) {
		t.Errorf("LastUsedAt after LastUseRecheck = %v, want %v: the use past the counter's end is recorded", got, want)
	}
}
