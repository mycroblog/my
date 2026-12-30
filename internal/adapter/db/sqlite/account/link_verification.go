// SPDX-License-Identifier: AGPL-3.0-only

package account

import (
	"context"

	"github.com/mycroblog/my/internal/adapter/db/sqlite"
	"github.com/mycroblog/my/internal/adapter/db/sqlite/accountgen"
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
	list, err := sqlite.JSONList(accountIDs)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListAccountLinkVerifications(ctx, list)
	if err != nil {
		return nil, sqlite.Wrap(err, "list account link verifications")
	}
	out := make([]account.LinkVerification, len(rows))
	for i, row := range rows {
		out[i] = account.LinkVerification{AccountID: row.AccountID, URL: row.Url, VerifiedAt: sqlite.FromNullMillis(row.VerifiedAt), CheckedAt: sqlite.FromMillis(row.CheckedAt)}
	}
	return out, nil
}

// UpsertLinkVerification implements account.Repository.
func (r *Repository) UpsertLinkVerification(ctx context.Context, tx uow.Tx, v account.LinkVerification) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	return sqlite.Wrap(q.UpsertAccountLinkVerification(ctx, accountgen.UpsertAccountLinkVerificationParams{
		AccountID: v.AccountID, Url: v.URL, VerifiedAt: sqlite.ToNullMillis(v.VerifiedAt), CheckedAt: sqlite.ToMillis(v.CheckedAt),
	}), "upsert account link verification")
}

// DeleteLinkVerificationsExcept implements account.Repository.
func (r *Repository) DeleteLinkVerificationsExcept(ctx context.Context, tx uow.Tx, accountID string, urls []string) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	list, err := sqlite.JSONList(urls)
	if err != nil {
		return err
	}
	return sqlite.Wrap(q.DeleteAccountLinkVerificationsExcept(ctx, accountgen.DeleteAccountLinkVerificationsExceptParams{
		AccountID: accountID, Urls: list,
	}), "delete account link verifications")
}
