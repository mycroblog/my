// SPDX-License-Identifier: AGPL-3.0-only

package identitytest

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/account"
)

// accountRepoLinkVerifications checks what the checks of the links of profiles found: replaced by the
// next check, read for many accounts in and outside a transaction, and deleted but for the links kept.
func accountRepoLinkVerifications(t *testing.T, r *identityRepo) {
	alice, bob := r.localAccount(t, r.user(t), "alice"), r.localAccount(t, r.user(t), "bob")
	at := r.clock.Now()
	later := at.Add(time.Hour)
	a1 := account.LinkVerification{AccountID: alice, URL: "https://a.example", VerifiedAt: &at, CheckedAt: at}
	a2 := account.LinkVerification{AccountID: alice, URL: "https://b.example", CheckedAt: at}
	b1 := account.LinkVerification{AccountID: bob, URL: "https://a.example", VerifiedAt: &at, CheckedAt: at}
	upsert := func(vs ...account.LinkVerification) {
		t.Helper()
		r.tx(t, func(ctx context.Context, tx uow.Tx) error {
			for _, v := range vs {
				if err := r.h.Accounts.UpsertLinkVerification(ctx, tx, v); err != nil {
					return err
				}
			}
			return nil
		})
	}
	want := func(ids []string, want ...account.LinkVerification) {
		t.Helper()
		check := func(ctx context.Context, tx uow.Tx) error {
			got, err := r.h.Accounts.ListLinkVerifications(ctx, tx, ids)
			if err != nil {
				return err
			}
			if len(got) != len(want) || len(want) > 0 && !reflect.DeepEqual(got, want) {
				t.Errorf("ListLinkVerifications(%q) = %+v, want %+v", ids, got, want)
			}
			return nil
		}
		if err := check(t.Context(), nil); err != nil {
			t.Fatal(err)
		}
		r.tx(t, check)
	}
	upsert(b1, a2, a1)
	want([]string{alice, bob}, a1, a2, b1)
	want([]string{r.ids.NewID()})

	a1.VerifiedAt, a1.CheckedAt = nil, later
	a2.VerifiedAt, a2.CheckedAt = &later, later
	upsert(a1, a2)
	want([]string{alice}, a1, a2)

	except := func(urls ...string) {
		t.Helper()
		r.tx(t, func(ctx context.Context, tx uow.Tx) error {
			return r.h.Accounts.DeleteLinkVerificationsExcept(ctx, tx, alice, urls)
		})
	}
	except("https://b.example", "https://new.example")
	want([]string{alice}, a2)
	except()
	want([]string{alice, bob}, b1)
}
