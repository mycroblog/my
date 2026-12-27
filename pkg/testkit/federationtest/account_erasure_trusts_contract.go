// SPDX-License-Identifier: AGPL-3.0-only

package federationtest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/identity"
)

// erasureRepoTrusts checks that the erasure of a user deletes the trusts of the clients that the
// user registered, deleted ones too, with their attempts, whose sub may name a person.
func erasureRepoTrusts(t *testing.T, r *erasureRepo) {
	type owned struct{ user, client, live, deleted string }
	insert := func() owned {
		o := owned{user: r.ids.NewID(), live: r.ids.NewID(), deleted: r.ids.NewID()}
		id := r.ids.NewID()
		now := r.clock.Now()
		r.tx(t, func(ctx context.Context, tx uow.Tx) error {
			if err := r.h.Identity.InsertUser(ctx, tx, identity.User{ID: o.user, CreatedAt: now}); err != nil {
				return err
			}
			c, err := r.h.Identity.EnsureOAuthClient(ctx, tx, identity.OAuthClient{
				ID: id, ClientID: "client-" + id, Name: "Bot", Scope: "read", Registration: identity.ClientRegisteredByUser, OwnerUserID: o.user, CreatedAt: now,
			})
			if err != nil {
				return err
			}
			o.client = c.ID
			for _, trustID := range []string{o.live, o.deleted} {
				err = errors.Join(err,
					r.h.Identity.InsertOAuthAppTrust(ctx, tx, identity.OAuthAppTrust{
						ID: trustID, ClientID: c.ID, Scope: "read", CreatedAt: now,
						OAuthAppTrustSettings: identity.OAuthAppTrustSettings{
							Issuer: "https://idp.example", Subjects: []string{"alice"}, Claims: []identity.OAuthAppTrustClaim{{Name: "ref", Values: []string{"main"}}},
						},
					}),
					r.h.Identity.InsertOAuthAppTrustAttempt(ctx, tx, identity.OAuthAppTrustAttempt{
						ID: r.ids.NewID(), TrustID: trustID, Outcome: identity.TrustOutcomeIssued, Subject: "alice", AttemptedAt: now,
					}))
			}
			if err != nil {
				return err
			}
			token := identity.AccessToken{
				ID: r.ids.NewID(), FamilyID: r.ids.NewID(), ClientID: c.ID, UserID: o.user, AccessTokenHash: []byte("access " + id), Scope: "read",
				IssuedAt: now, ExpiresAt: now.Add(time.Hour),
			}
			if err := r.h.Identity.LockTokenGrants(ctx, tx, o.user); err != nil {
				return err
			}
			if err := r.h.Identity.InsertAccessToken(ctx, tx, token); err != nil {
				return err
			}
			if err := r.h.Identity.InsertOAuthAppTrustToken(ctx, tx, o.live, token.ID, now); err != nil {
				return err
			}
			_, err = r.h.Identity.InsertOAuthAppTrustDeletion(ctx, tx, identity.OAuthAppTrustDeletion{TrustID: o.deleted, DeletedAt: now})
			return err
		})
		return o
	}
	erased, kept := insert(), insert()
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		return r.h.IdentityErasure.EraseUserData(ctx, tx, erased.user)
	})
	for _, tc := range []struct {
		o    owned
		want int
	}{{erased, 0}, {kept, 1}} {
		for _, id := range []string{tc.o.live, tc.o.deleted} {
			r.rows(t, "oauth_client_trusts", "id", id, tc.want)
			r.rows(t, "oauth_client_trust_attempts", "trust_id", id, tc.want)
		}
		r.rows(t, "oauth_client_trust_deletions", "trust_id", tc.o.deleted, tc.want)
		r.rows(t, "oauth_clients", "id", tc.o.client, 1)
	}
}
