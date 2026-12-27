// SPDX-License-Identifier: AGPL-3.0-only

package identity

import (
	"context"
	"time"

	"github.com/mycroblog/my/internal/adapter/db/sqlite"
	"github.com/mycroblog/my/internal/adapter/db/sqlite/identitygen"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/identity"
)

// InsertOAuthAppTrust implements identity.OAuthAppTrustRepository.
func (r *Repository) InsertOAuthAppTrust(ctx context.Context, tx uow.Tx, t identity.OAuthAppTrust) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	err = q.InsertOAuthClientTrust(ctx, identitygen.InsertOAuthClientTrustParams{
		ID: t.ID, OauthClientID: t.ClientID, Issuer: t.Issuer, Scope: string(t.Scope), CreatedAt: sqlite.ToMillis(t.CreatedAt),
	})
	if err != nil {
		return sqlite.Wrap(err, "insert oauth client trust")
	}
	var position int64
	for _, sub := range t.Subjects {
		err := q.InsertOAuthClientTrustSubject(ctx, identitygen.InsertOAuthClientTrustSubjectParams{TrustID: t.ID, Position: position, Subject: sub})
		if err != nil {
			return sqlite.Wrap(err, "insert oauth client trust subject")
		}
		position++
	}
	position = 0
	for _, c := range t.Claims {
		for _, v := range c.Values {
			err := q.InsertOAuthClientTrustClaim(ctx, identitygen.InsertOAuthClientTrustClaimParams{
				TrustID: t.ID, Position: position, Claim: c.Name, Value: v,
			})
			if err != nil {
				return sqlite.Wrap(err, "insert oauth client trust claim")
			}
			position++
		}
	}
	return nil
}

// CountOAuthAppTrusts implements identity.OAuthAppTrustRepository.
func (r *Repository) CountOAuthAppTrusts(ctx context.Context, tx uow.Tx, clientID string) (int, error) {
	q, err := r.db.queries(tx)
	if err != nil {
		return 0, err
	}
	n, err := q.CountOAuthClientTrusts(ctx, clientID)
	return int(n), sqlite.Wrap(err, "count oauth client trusts")
}

// ListOAuthAppTrusts implements identity.OAuthAppTrustRepository.
func (r *Repository) ListOAuthAppTrusts(ctx context.Context, clientID string) ([]identity.OAuthAppTrust, error) {
	q := r.db.reader()
	rows, err := q.ListOAuthClientTrusts(ctx, clientID)
	if err != nil {
		return nil, sqlite.Wrap(err, "list oauth client trusts")
	}
	if len(rows) == 0 {
		return nil, nil
	}
	out := make([]identity.OAuthAppTrust, len(rows))
	index := make(map[string]*identity.OAuthAppTrust, len(rows))
	for i, row := range rows {
		out[i] = identity.OAuthAppTrust{
			ID: row.ID, ClientID: row.OauthClientID, OAuthAppTrustSettings: identity.OAuthAppTrustSettings{Issuer: row.Issuer},
			Scope: identity.Scope(row.Scope), CreatedAt: sqlite.FromMillis(row.CreatedAt),
		}
		if row.LastIssuedAt.Valid {
			at := sqlite.FromMillis(row.LastIssuedAt.Int64)
			out[i].LastIssuedAt = &at
		}
		index[row.ID] = &out[i]
	}
	subjects, err := q.ListOAuthClientTrustSubjects(ctx, clientID)
	if err != nil {
		return nil, sqlite.Wrap(err, "list oauth client trust subjects")
	}
	for _, row := range subjects {
		// A trust created since the first query is not in the index.
		if t := index[row.TrustID]; t != nil {
			t.Subjects = append(t.Subjects, row.Subject)
		}
	}
	claims, err := q.ListOAuthClientTrustClaims(ctx, clientID)
	if err != nil {
		return nil, sqlite.Wrap(err, "list oauth client trust claims")
	}
	for _, row := range claims {
		t := index[row.TrustID]
		if t == nil {
			continue
		}
		if n := len(t.Claims); n == 0 || t.Claims[n-1].Name != row.Claim {
			t.Claims = append(t.Claims, identity.OAuthAppTrustClaim{Name: row.Claim})
		}
		c := &t.Claims[len(t.Claims)-1]
		c.Values = append(c.Values, row.Value)
	}
	return out, nil
}

// ListOAuthAppTrustAttempts implements identity.OAuthAppTrustRepository.
func (r *Repository) ListOAuthAppTrustAttempts(ctx context.Context, clientID string) ([]identity.OAuthAppTrustAttempt, error) {
	rows, err := r.db.reader().ListOAuthClientTrustAttempts(ctx, clientID)
	if err != nil {
		return nil, sqlite.Wrap(err, "list oauth client trust attempts")
	}
	out := make([]identity.OAuthAppTrustAttempt, len(rows))
	for i, row := range rows {
		out[i] = identity.OAuthAppTrustAttempt{
			ID: row.ID, TrustID: row.TrustID, Outcome: identity.OAuthAppTrustOutcome(row.Outcome), Claim: row.Claim.String,
			Subject: row.Subject, JWTID: row.JwtID.String, AttemptedAt: sqlite.FromMillis(row.AttemptedAt),
		}
	}
	return out, nil
}

// OAuthAppTrustActive implements identity.OAuthAppTrustRepository.
func (r *Repository) OAuthAppTrustActive(ctx context.Context, tx uow.Tx, trustID string) (bool, error) {
	q, err := r.db.queries(tx)
	if err != nil {
		return false, err
	}
	active, err := q.OAuthClientTrustActive(ctx, trustID)
	return active, sqlite.Wrap(err, "find whether an oauth client trust is active")
}

// InsertOAuthAppTrustDeletion implements identity.OAuthAppTrustRepository.
func (r *Repository) InsertOAuthAppTrustDeletion(ctx context.Context, tx uow.Tx, d identity.OAuthAppTrustDeletion) (bool, error) {
	q, err := r.db.queries(tx)
	if err != nil {
		return false, err
	}
	n, err := q.InsertOAuthClientTrustDeletionIfAbsent(ctx, identitygen.InsertOAuthClientTrustDeletionIfAbsentParams{
		TrustID: d.TrustID, DeletedAt: sqlite.ToMillis(d.DeletedAt),
	})
	return n == 1, sqlite.Wrap(err, "insert oauth client trust deletion")
}

// RevokeTokensOfOAuthAppTrust implements identity.OAuthAppTrustRepository.
func (r *Repository) RevokeTokensOfOAuthAppTrust(ctx context.Context, tx uow.Tx, trustID string, reason identity.TokenRevocationReason, at time.Time) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	err = q.RevokeTokensOfOAuthClientTrust(ctx, identitygen.RevokeTokensOfOAuthClientTrustParams{
		Reason: string(reason), RevokedAt: sqlite.ToMillis(at), TrustID: trustID,
	})
	return sqlite.Wrap(err, "revoke the tokens of an oauth client trust")
}

// InsertOAuthAppTrustToken implements identity.OAuthAppTrustRepository.
func (r *Repository) InsertOAuthAppTrustToken(ctx context.Context, tx uow.Tx, trustID, tokenID string, at time.Time) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	err = q.InsertOAuthClientTrustToken(ctx, identitygen.InsertOAuthClientTrustTokenParams{TokenID: tokenID, TrustID: trustID})
	if err != nil {
		return sqlite.Wrap(err, "insert oauth client trust token")
	}
	err = q.UpsertOAuthClientTrustLastIssued(ctx, identitygen.UpsertOAuthClientTrustLastIssuedParams{TrustID: trustID, LastIssuedAt: sqlite.ToMillis(at)})
	return sqlite.Wrap(err, "upsert when an oauth client trust last issued a token")
}

// InsertOAuthAppTrustAttempt implements identity.OAuthAppTrustRepository.
func (r *Repository) InsertOAuthAppTrustAttempt(ctx context.Context, tx uow.Tx, a identity.OAuthAppTrustAttempt) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	err = q.InsertOAuthClientTrustAttempt(ctx, identitygen.InsertOAuthClientTrustAttemptParams{
		ID: a.ID, TrustID: a.TrustID, Outcome: string(a.Outcome), Claim: sqlite.ToNullString(a.Claim),
		Subject: a.Subject, JwtID: sqlite.ToNullString(a.JWTID), AttemptedAt: sqlite.ToMillis(a.AttemptedAt),
	})
	if err != nil {
		return sqlite.Wrap(err, "insert oauth client trust attempt")
	}
	err = q.TrimOAuthClientTrustAttempts(ctx, identitygen.TrimOAuthClientTrustAttemptsParams{
		TrustID: a.TrustID, Keep: identity.MaxOAuthAppTrustAttempts,
	})
	return sqlite.Wrap(err, "trim oauth client trust attempts")
}

// IsOAuthAppTrustToken implements identity.OAuthAppTrustRepository.
func (r *Repository) IsOAuthAppTrustToken(ctx context.Context, tokenID string) (bool, error) {
	given, err := r.db.reader().IsOAuthClientTrustToken(ctx, tokenID)
	return given, sqlite.Wrap(err, "find whether an oauth client trust gave a token")
}
