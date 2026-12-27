// SPDX-License-Identifier: AGPL-3.0-only

package identitytest

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/identity"
)

// oauthTrust inserts a trust of a client a second later than the last row, whose lists are not in
// alphabetical order, and returns it.
func (r *identityRepo) oauthTrust(t *testing.T, clientID string) identity.OAuthAppTrust {
	t.Helper()
	r.clock.Advance(time.Second)
	trust := identity.OAuthAppTrust{
		ID: r.ids.NewID(), ClientID: clientID, Scope: "read write:statuses", CreatedAt: r.clock.Now(),
		OAuthAppTrustSettings: identity.OAuthAppTrustSettings{
			Issuer: "https://idp.example", Subjects: []string{"z", "a", "A"},
			Claims: []identity.OAuthAppTrustClaim{{Name: "ref", Values: []string{"main", "dev"}}, {Name: "actor", Values: []string{"1"}}},
		},
	}
	r.tx(t, func(ctx context.Context, tx uow.Tx) error { return r.h.Identity.InsertOAuthAppTrust(ctx, tx, trust) })
	return trust
}

// trustToken issues a token of trust to user and returns it.
func (r *identityRepo) trustToken(t *testing.T, trust identity.OAuthAppTrust, userID string) identity.AccessToken {
	t.Helper()
	tok := r.token(t, trust.ClientID, userID)
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		return r.h.Identity.InsertOAuthAppTrustToken(ctx, tx, trust.ID, tok.ID, tok.IssuedAt)
	})
	return tok
}

func (r *identityRepo) trustAttempt(t *testing.T, trustID string, change func(*identity.OAuthAppTrustAttempt)) identity.OAuthAppTrustAttempt {
	t.Helper()
	r.clock.Advance(time.Second)
	a := identity.OAuthAppTrustAttempt{ID: r.ids.NewID(), TrustID: trustID, Outcome: identity.TrustOutcomeIssued, Subject: "a", AttemptedAt: r.clock.Now()}
	change(&a)
	r.tx(t, func(ctx context.Context, tx uow.Tx) error { return r.h.Identity.InsertOAuthAppTrustAttempt(ctx, tx, a) })
	return a
}

func (r *identityRepo) wantTrusts(t *testing.T, clientID string, want ...identity.OAuthAppTrust) {
	t.Helper()
	got, err := r.h.Identity.ListOAuthAppTrusts(t.Context(), clientID)
	if err != nil || len(got) != len(want) {
		t.Fatalf("ListOAuthAppTrusts = %+v, %v; want %d", got, err, len(want))
	}
	for i := range want {
		g, w := got[i], want[i]
		if !g.CreatedAt.Equal(w.CreatedAt) || (g.LastIssuedAt == nil) != (w.LastIssuedAt == nil) || g.LastIssuedAt != nil && !g.LastIssuedAt.Equal(*w.LastIssuedAt) {
			t.Errorf("trust %d: times %v, %v; want %v, %v", i, g.CreatedAt, g.LastIssuedAt, w.CreatedAt, w.LastIssuedAt)
		}
		g.CreatedAt, g.LastIssuedAt, w.CreatedAt, w.LastIssuedAt = time.Time{}, nil, time.Time{}, nil
		if !reflect.DeepEqual(g, w) {
			t.Errorf("trust %d = %+v, want %+v", i, g, w)
		}
	}
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		if n, err := r.h.Identity.CountOAuthAppTrusts(ctx, tx, clientID); err != nil || n != len(want) {
			t.Errorf("CountOAuthAppTrusts = %d, %v; want %d", n, err, len(want))
		}
		return nil
	})
}

// oauthRepoTrusts checks the trusts of a client: their lists in the order given, their deletion
// once, and the tokens that they gave.
func oauthRepoTrusts(t *testing.T, r *identityRepo) {
	ctx := t.Context()
	alice := r.user(t)
	app, other := r.oauthClient(t, alice), r.oauthClient(t, alice)
	r.wantTrusts(t, app.ID)
	first, second, foreign := r.oauthTrust(t, app.ID), r.oauthTrust(t, app.ID), r.oauthTrust(t, other.ID)
	r.wantTrusts(t, app.ID, first, second)

	live, sibling, revoked := r.trustToken(t, first, alice), r.trustToken(t, first, alice), r.trustToken(t, first, alice)
	kept, own := r.trustToken(t, second, alice), r.token(t, app.ID, alice)
	first.LastIssuedAt, second.LastIssuedAt = &revoked.IssuedAt, &kept.IssuedAt
	r.wantTrusts(t, app.ID, first, second)
	r.wantTrusts(t, other.ID, foreign)
	is := func(tok identity.AccessToken, want bool, what string) {
		t.Helper()
		if got, err := r.h.Identity.IsOAuthAppTrustToken(ctx, tok.ID); err != nil || got != want {
			t.Errorf("IsOAuthAppTrustToken(%s) = %v, %v; want %v", what, got, err, want)
		}
	}
	is(live, true, "a token of a trust")
	is(own, false, "another token of the client")
	is(identity.AccessToken{ID: r.ids.NewID()}, false, "an unknown token")

	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		return r.h.Identity.RevokeTokenFamily(ctx, tx, revoked.FamilyID, identity.TokenRevokedUser, r.clock.Now())
	})
	remove := func(want bool) {
		t.Helper()
		r.tx(t, func(ctx context.Context, tx uow.Tx) error {
			done, err := r.h.Identity.InsertOAuthAppTrustDeletion(ctx, tx, identity.OAuthAppTrustDeletion{TrustID: first.ID, DeletedAt: r.clock.Now()})
			if done != want {
				t.Errorf("InsertOAuthAppTrustDeletion = %v, want %v", done, want)
			}
			return err
		})
	}
	active := func(id string, want bool) {
		t.Helper()
		r.tx(t, func(ctx context.Context, tx uow.Tx) error {
			got, err := r.h.Identity.OAuthAppTrustActive(ctx, tx, id)
			if got != want {
				t.Errorf("OAuthAppTrustActive = %v, want %v", got, want)
			}
			return err
		})
	}
	active(first.ID, true)
	remove(true)
	remove(false)
	active(first.ID, false)
	active(second.ID, true)
	active(r.ids.NewID(), false)
	r.wantTrusts(t, app.ID, second)
	is(live, true, "a token of a deleted trust")

	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		return r.h.Identity.RevokeTokensOfOAuthAppTrust(ctx, tx, first.ID, identity.TokenRevokedUser, r.clock.Now())
	})
	for what, tc := range map[string]struct {
		tok  identity.AccessToken
		want bool
	}{"a live one": {live, true}, "another live one": {sibling, true}, "one of another trust": {kept, false}, "one of no trust": {own, false}} {
		if got := r.tokenRevoked(t, tc.tok); got != tc.want {
			t.Errorf("RevokeTokensOfOAuthAppTrust: %s is revoked: %v, want %v", what, got, tc.want)
		}
	}
	// Tokens that have expired need no revocation.
	r.clock.Advance(2 * time.Hour)
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		return r.h.Identity.RevokeTokensOfOAuthAppTrust(ctx, tx, second.ID, identity.TokenRevokedUser, r.clock.Now())
	})
	if r.tokenRevoked(t, kept) {
		t.Error("RevokeTokensOfOAuthAppTrust revoked an expired token")
	}
}

// oauthRepoTrustAttempts checks that each trust keeps its latest attempts, and that the purge takes
// the old ones in batches.
func oauthRepoTrustAttempts(t *testing.T, r *identityRepo) {
	ctx := t.Context()
	alice := r.user(t)
	app := r.oauthClient(t, alice)
	busy, quiet, deleted := r.oauthTrust(t, app.ID), r.oauthTrust(t, app.ID), r.oauthTrust(t, app.ID)
	first := r.trustAttempt(t, quiet.ID, func(a *identity.OAuthAppTrustAttempt) {
		a.Outcome, a.Claim, a.Subject, a.JWTID = identity.TrustOutcomeClaim, "ref", strings.Repeat("あ", 1024), strings.Repeat("い", 256)
	})
	r.trustAttempt(t, deleted.ID, func(*identity.OAuthAppTrustAttempt) {})
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		_, err := r.h.Identity.InsertOAuthAppTrustDeletion(ctx, tx, identity.OAuthAppTrustDeletion{TrustID: deleted.ID, DeletedAt: r.clock.Now()})
		return err
	})
	var want []identity.OAuthAppTrustAttempt // newest first
	outcomes := []identity.OAuthAppTrustOutcome{
		identity.TrustOutcomeType, identity.TrustOutcomeAudience, identity.TrustOutcomeLifetime, identity.TrustOutcomeSubject,
		identity.TrustOutcomeClaim, identity.TrustOutcomeScope, identity.TrustOutcomeIssued,
	}
	for i := range identity.MaxOAuthAppTrustAttempts + 3 {
		a := r.trustAttempt(t, busy.ID, func(a *identity.OAuthAppTrustAttempt) {
			a.Outcome = outcomes[i%len(outcomes)]
			switch a.Outcome {
			case identity.TrustOutcomeSubject:
				a.Subject = ""
			case identity.TrustOutcomeClaim:
				a.Claim = "actor"
			}
		})
		want = append([]identity.OAuthAppTrustAttempt{a}, want...)
	}
	want = append(want[:identity.MaxOAuthAppTrustAttempts], first)
	check := func(what string, want []identity.OAuthAppTrustAttempt) {
		t.Helper()
		got, err := r.h.Identity.ListOAuthAppTrustAttempts(ctx, app.ID)
		if err != nil {
			t.Fatalf("ListOAuthAppTrustAttempts = %v", err)
		}
		var listed []identity.OAuthAppTrustAttempt
		for _, a := range got {
			if a.TrustID != deleted.ID {
				listed = append(listed, a)
			}
		}
		if len(listed) != len(want) {
			t.Fatalf("%s: %d attempts, want %d", what, len(listed), len(want))
		}
		for i := range want {
			if !listed[i].AttemptedAt.Equal(want[i].AttemptedAt) {
				t.Errorf("%s: attempt %d at %v, want %v", what, i, listed[i].AttemptedAt, want[i].AttemptedAt)
			}
			listed[i].AttemptedAt = want[i].AttemptedAt
			if listed[i] != want[i] {
				t.Errorf("%s: attempt %d = %+v, want %+v", what, i, listed[i], want[i])
			}
		}
	}
	check("the latest of each trust", want)

	purge := func(before time.Time, limit int) int64 {
		t.Helper()
		var n int64
		r.tx(t, func(ctx context.Context, tx uow.Tx) (err error) {
			n, err = r.h.Identity.DeleteOldOAuthAppTrustAttempts(ctx, tx, before, limit)
			return err
		})
		return n
	}
	// Everything before the 11th latest attempt: 9 of busy, the one of quiet, the one of deleted.
	before := want[10].AttemptedAt
	if a, b, c := purge(before, 6), purge(before, 6), purge(before, 6); a != 6 || b != 5 || c != 0 {
		t.Errorf("DeleteOldOAuthAppTrustAttempts in batches of 6 = %d, %d, %d; want 6, 5, 0", a, b, c)
	}
	check("after the purge", want[:11])
}
