// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"testing"

	"github.com/mycroblog/my/internal/adapter/db/postgres"
	postgresaccount "github.com/mycroblog/my/internal/adapter/db/postgres/account"
	postgresidentity "github.com/mycroblog/my/internal/adapter/db/postgres/identity"
	"github.com/mycroblog/my/internal/adapter/db/sqlite"
	sqliteaccount "github.com/mycroblog/my/internal/adapter/db/sqlite/account"
	sqliteidentity "github.com/mycroblog/my/internal/adapter/db/sqlite/identity"
	"github.com/mycroblog/my/internal/adapter/oidc"
	"github.com/mycroblog/my/internal/app/identity"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/pkg/testkit/identitytest"
)

func newTrustOIDC(http kernel.HTTPClient, clock kernel.Clock, limiter *kernel.RateLimiter) identity.OIDCClient {
	return oidc.New(oidc.Options{HTTP: http, Clock: clock, RateLimiter: limiter})
}

// TestOAuthTrustFlows runs the flows of the JWT bearer grant with the real OIDC client, which
// internal/flowtest cannot import, on both dialects: the counts under concurrency and the texts of
// other issuers' JWTs depend on the database.
func TestOAuthTrustFlows(t *testing.T) {
	t.Parallel()
	t.Run("sqlite", func(t *testing.T) {
		t.Parallel()
		identitytest.OAuthTrustFlows(t, func(t *testing.T, opts uow.Options) identitytest.AccountHarness {
			db, err := sqlite.Open(t.Context(), newDatabase(t, true), opts)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = db.Close() })
			return identitytest.AccountHarness{UnitOfWork: db, Identity: sqliteidentity.NewRepository(db), Accounts: sqliteaccount.NewRepository(db)}
		}, newTrustOIDC)
	})
	t.Run("postgres", func(t *testing.T) {
		t.Parallel()
		identitytest.OAuthTrustFlows(t, func(t *testing.T, opts uow.Options) identitytest.AccountHarness {
			db, err := postgres.Open(t.Context(), newPostgresDatabase(t), opts)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(db.Close)
			return identitytest.AccountHarness{UnitOfWork: db, Identity: postgresidentity.NewRepository(db), Accounts: postgresaccount.NewRepository(db)}
		}, newTrustOIDC)
	})
}
