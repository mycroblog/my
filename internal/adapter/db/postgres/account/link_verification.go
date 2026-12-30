// SPDX-License-Identifier: AGPL-3.0-only

package account

import (
	"context"

	"github.com/mycroblog/my/internal/adapter/db/postgres"
	"github.com/mycroblog/my/internal/adapter/db/postgres/accountgen"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/account"
)

// ListLinkVerifications implements account.Repository.
func (r *Repository) ListLinkVerifications(ctx context.Context, tx uow.Tx, accountIDs []string) ([]account.LinkVerification, error) {
	q := r.db.reader()
	if tx != nil {
		var err error
		if q, err = r.db.queries(tx); err != nil {
			return nil, err
		}
	}
	rows, err := q.ListAccountLinkVerifications(ctx, accountIDs)
	if err != nil {
		return nil, postgres.Wrap(err, "list account link verifications")
	}
	out := make([]account.LinkVerification, len(rows))
	for i, row := range rows {
		out[i] = account.LinkVerification{AccountID: row.AccountID, URL: row.Url, VerifiedAt: postgres.UTCPtr(row.VerifiedAt), CheckedAt: postgres.UTC(row.CheckedAt)}
	}
	return out, nil
}

// UpsertLinkVerification implements account.Repository.
func (r *Repository) UpsertLinkVerification(ctx context.Context, tx uow.Tx, v account.LinkVerification) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	return postgres.Wrap(q.UpsertAccountLinkVerification(ctx, accountgen.UpsertAccountLinkVerificationParams{
		AccountID: v.AccountID, Url: v.URL, VerifiedAt: v.VerifiedAt, CheckedAt: v.CheckedAt,
	}), "upsert account link verification")
}

// DeleteLinkVerificationsExcept implements account.Repository.
func (r *Repository) DeleteLinkVerificationsExcept(ctx context.Context, tx uow.Tx, accountID string, urls []string) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	if urls == nil {
		urls = []string{} // a NULL array would match no row
	}
	return postgres.Wrap(q.DeleteAccountLinkVerificationsExcept(ctx, accountgen.DeleteAccountLinkVerificationsExceptParams{
		AccountID: accountID, Urls: urls,
	}), "delete account link verifications")
}
