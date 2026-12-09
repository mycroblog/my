// SPDX-License-Identifier: AGPL-3.0-only

package financetest_test

import (
	"testing"

	appfinance "github.com/mycroblog/my/internal/app/finance"
	"github.com/mycroblog/my/pkg/testkit/financetest"
)

// The fake passes the contract it stands in for.
func TestFakeRateSourceContract(t *testing.T) {
	t.Parallel()
	financetest.ExchangeRateSourceContract(t, func(_ *testing.T, s financetest.RateScenario) appfinance.ExchangeRateSource {
		return financetest.RateSourceOf(s)
	})
}
