// SPDX-License-Identifier: AGPL-3.0-only

package moderation_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appmoderation "github.com/mycroblog/my/internal/app/moderation"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/account"
	"github.com/mycroblog/my/internal/domain/moderation"
	"github.com/mycroblog/my/pkg/testkit"
)

// restrictionRepo is an appmoderation.Repository with the restrictions in effect of accounts and
// of domains, which a test may change between calls.
type restrictionRepo struct {
	appmoderation.Repository
	mu       sync.Mutex
	accounts map[string][]moderation.Restriction
	domains  map[string][]moderation.Restriction
}

func newRestrictionRepo() *restrictionRepo {
	return &restrictionRepo{
		accounts: map[string][]moderation.Restriction{},
		domains:  map[string][]moderation.Restriction{},
	}
}

func (r *restrictionRepo) restrictAccount(id string, rs ...moderation.Restriction) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.accounts[id] = append(r.accounts[id], rs...)
}

func (r *restrictionRepo) restrictDomain(domain string, rs ...moderation.Restriction) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.domains[domain] = append(r.domains[domain], rs...)
}

func (r *restrictionRepo) AccountRestrictionsInEffect(_ context.Context, id string, _ time.Time) ([]moderation.Restriction, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.accounts[id]), nil
}

func (r *restrictionRepo) AccountRestrictionsInEffectOf(_ context.Context, ids []string, _ time.Time) (map[string][]moderation.Restriction, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string][]moderation.Restriction{}
	for _, id := range ids {
		if rs, ok := r.accounts[id]; ok {
			out[id] = slices.Clone(rs)
		}
	}
	return out, nil
}

func (r *restrictionRepo) DomainRestrictionsInEffect(_ context.Context, domains []string, _ time.Time) ([]moderation.Restriction, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []moderation.Restriction
	for _, d := range domains {
		out = append(out, r.domains[d]...)
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

func (r *restrictionRepo) DomainRestrictionsInEffectOf(_ context.Context, domains []string, _ time.Time) (map[string][]moderation.Restriction, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string][]moderation.Restriction{}
	for _, d := range domains {
		if rs, ok := r.domains[d]; ok {
			out[d] = slices.Clone(rs)
		}
	}
	return out, nil
}

func (r *restrictionRepo) AccountRestrictionsInEffectTx(ctx context.Context, _ uow.Tx, id string, now time.Time) ([]moderation.Restriction, error) {
	return r.AccountRestrictionsInEffect(ctx, id, now)
}

func (r *restrictionRepo) DomainRestrictionsInEffectTx(ctx context.Context, _ uow.Tx, domains []string, now time.Time) ([]moderation.Restriction, error) {
	return r.DomainRestrictionsInEffect(ctx, domains, now)
}

// countingDomains is an appmoderation.AccountDomains that knows the domains of some accounts
// and counts its reads. It has no batch read.
type countingDomains struct {
	mu      sync.Mutex
	domains map[string]string
	fail    error
	single  []string
	batches [][]string
}

func newCountingDomains(domains map[string]string) *countingDomains {
	return &countingDomains{domains: domains}
}

func (d *countingDomains) AccountDomain(_ context.Context, id string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.single = append(d.single, id)
	if d.fail != nil {
		return "", d.fail
	}
	domain, ok := d.domains[id]
	if !ok {
		return "", appaccount.ErrNotFound
	}
	return domain, nil
}

func (d *countingDomains) AccountDomainTx(ctx context.Context, _ uow.Tx, id string) (string, error) {
	return d.AccountDomain(ctx, id)
}

func (d *countingDomains) setFail(err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.fail = err
}

// reads returns the IDs read one at a time and by batch since the last call, and forgets them.
func (d *countingDomains) reads() (single []string, batches [][]string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	single, batches = d.single, d.batches
	d.single, d.batches = nil, nil
	return single, batches
}

// batchDomains is a countingDomains that also reads the domains of many accounts at once.
type batchDomains struct{ *countingDomains }

func (d batchDomains) AccountDomains(_ context.Context, ids []string) (map[string]string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.batches = append(d.batches, slices.Clone(ids))
	if d.fail != nil {
		return nil, d.fail
	}
	out := map[string]string{}
	for _, id := range ids {
		if domain, ok := d.domains[id]; ok {
			out[id] = domain
		}
	}
	return out, nil
}

func memoryClock() *testkit.Clock {
	return testkit.NewClock(time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC))
}

// sameRestrictions compares restrictions as sets, a missing entry being none.
func sameRestrictions(got, want []moderation.Restriction) bool {
	set := func(rs []moderation.Restriction) []moderation.Restriction {
		return slices.Compact(slices.Sorted(slices.Values(rs)))
	}
	return slices.Equal(set(got), set(want))
}

func checkRestrictionsOf(t *testing.T, got map[string][]moderation.Restriction, want map[string][]moderation.Restriction) {
	t.Helper()
	for id, w := range want {
		if !sameRestrictions(got[id], w) {
			t.Errorf("restrictions of %s = %v; want %v", id, got[id], w)
		}
	}
}

// memoryFixture has a remote account on a suspended domain, a restricted local account, and a
// remote account of an unrestricted domain.
func memoryFixture() (*restrictionRepo, map[string]string, map[string][]moderation.Restriction) {
	repo := newRestrictionRepo()
	repo.restrictDomain("spam.example", moderation.RestrictFederation, moderation.RestrictPublicDiscovery)
	repo.restrictAccount("local", moderation.RestrictPost)
	domains := map[string]string{
		"spammer": "spam.example",
		"local":   account.LocalDomain,
		"friend":  "ok.example",
	}
	want := map[string][]moderation.Restriction{
		"spammer": {moderation.RestrictFederation, moderation.RestrictPublicDiscovery},
		"local":   {moderation.RestrictPost},
		"friend":  nil,
	}
	return repo, domains, want
}

// TestRestrictionsOfRemembersDomains checks the done-when of #3717: a second RestrictionsOf for
// the same accounts reads no account, and gives the same restrictions, whether the accounts are
// read by batch or one at a time; local accounts are remembered too.
func TestRestrictionsOfRemembersDomains(t *testing.T) {
	t.Parallel()
	ids := []string{"spammer", "local", "friend"}
	cases := []struct {
		name     string
		accounts func(*countingDomains) appmoderation.AccountDomains
		single   int
		batches  int
	}{
		{"batch", func(d *countingDomains) appmoderation.AccountDomains { return batchDomains{d} }, 0, 1},
		{"one at a time", func(d *countingDomains) appmoderation.AccountDomains { return d }, len(ids), 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			repo, domains, want := memoryFixture()
			accounts := newCountingDomains(domains)
			policy := appmoderation.NewAccountPolicy(repo, c.accounts(accounts), memoryClock())

			first, err := policy.RestrictionsOf(t.Context(), ids)
			if err != nil {
				t.Fatalf("first RestrictionsOf: %v", err)
			}
			checkRestrictionsOf(t, first, want)
			single, batches := accounts.reads()
			if len(single) != c.single || len(batches) != c.batches {
				t.Errorf("first RestrictionsOf read %v one at a time and %v by batch; want %d and %d batches",
					single, batches, c.single, c.batches)
			}

			second, err := policy.RestrictionsOf(t.Context(), ids)
			if err != nil {
				t.Fatalf("second RestrictionsOf: %v", err)
			}
			if single, batches := accounts.reads(); len(single) != 0 || len(batches) != 0 {
				t.Errorf("second RestrictionsOf read %v one at a time and %v by batch; want no account read", single, batches)
			}
			for _, id := range ids {
				if !sameRestrictions(second[id], first[id]) {
					t.Errorf("second restrictions of %s = %v; want the first ones %v", id, second[id], first[id])
				}
			}

			for _, id := range ids {
				got, err := policy.Restrictions(t.Context(), id)
				if err != nil || !sameRestrictions(got, want[id]) {
					t.Errorf("Restrictions(%s) = %v, %v; want %v", id, got, err, want[id])
				}
			}
			if single, batches := accounts.reads(); len(single) != 0 || len(batches) != 0 {
				t.Errorf("Restrictions of remembered accounts read %v and %v; want no account read", single, batches)
			}
		})
	}
}

// TestRestrictionsRemembersDomain checks that Restrictions of one account reads its domain once,
// and that RestrictionsOf then reads no account.
func TestRestrictionsRemembersDomain(t *testing.T) {
	t.Parallel()
	repo, domains, want := memoryFixture()
	accounts := newCountingDomains(domains)
	policy := appmoderation.NewAccountPolicy(repo, batchDomains{accounts}, memoryClock())

	for range 2 {
		got, err := policy.Restrictions(t.Context(), "spammer")
		if err != nil || !sameRestrictions(got, want["spammer"]) {
			t.Fatalf("Restrictions(spammer) = %v, %v; want %v", got, err, want["spammer"])
		}
	}
	single, batches := accounts.reads()
	if !slices.Equal(single, []string{"spammer"}) || len(batches) != 0 {
		t.Errorf("two Restrictions read %v one at a time and %v by batch; want [spammer] once", single, batches)
	}

	got, err := policy.RestrictionsOf(t.Context(), []string{"spammer"})
	if err != nil {
		t.Fatal(err)
	}
	checkRestrictionsOf(t, got, map[string][]moderation.Restriction{"spammer": want["spammer"]})
	if single, batches := accounts.reads(); len(single) != 0 || len(batches) != 0 {
		t.Errorf("RestrictionsOf after Restrictions read %v and %v; want no account read", single, batches)
	}
}

// TestRestrictionsOfReadsOnlyMissingDomains checks that RestrictionsOf reads only the accounts it
// does not remember: two or more by one batch of them alone, one by itself.
func TestRestrictionsOfReadsOnlyMissingDomains(t *testing.T) {
	t.Parallel()
	repo, domains, want := memoryFixture()
	accounts := newCountingDomains(domains)
	policy := appmoderation.NewAccountPolicy(repo, batchDomains{accounts}, memoryClock())

	if _, err := policy.RestrictionsOf(t.Context(), []string{"spammer"}); err != nil {
		t.Fatal(err)
	}
	single, batches := accounts.reads()
	if !slices.Equal(single, []string{"spammer"}) || len(batches) != 0 {
		t.Errorf("RestrictionsOf of one new account read %v one at a time and %v by batch; want [spammer] alone", single, batches)
	}

	got, err := policy.RestrictionsOf(t.Context(), []string{"spammer", "local", "friend"})
	if err != nil {
		t.Fatal(err)
	}
	checkRestrictionsOf(t, got, want)
	single, batches = accounts.reads()
	if len(single) != 0 || len(batches) != 1 || !slices.Equal(slices.Sorted(slices.Values(batches[0])), []string{"friend", "local"}) {
		t.Errorf("RestrictionsOf read %v one at a time and %v by batch; want one batch of [friend local]", single, batches)
	}
}

// TestRestrictionsOfReadsUnknownAccountsAgain checks that an account that does not exist is not
// remembered: each call reads it again, and it has the restrictions of its own actions only.
func TestRestrictionsOfReadsUnknownAccountsAgain(t *testing.T) {
	t.Parallel()
	t.Run("batch", func(t *testing.T) {
		t.Parallel()
		repo, domains, _ := memoryFixture()
		repo.restrictAccount("ghost", moderation.RestrictLogin)
		accounts := newCountingDomains(domains)
		policy := appmoderation.NewAccountPolicy(repo, batchDomains{accounts}, memoryClock())
		ids := []string{"spammer", "ghost", "phantom"}
		for i := range 2 {
			got, err := policy.RestrictionsOf(t.Context(), ids)
			if err != nil {
				t.Fatalf("call %d: %v", i, err)
			}
			checkRestrictionsOf(t, got, map[string][]moderation.Restriction{
				"ghost": {moderation.RestrictLogin}, "phantom": nil,
			})
		}
		single, batches := accounts.reads()
		if len(single) != 0 || len(batches) != 2 ||
			!slices.Equal(slices.Sorted(slices.Values(batches[1])), []string{"ghost", "phantom"}) {
			t.Errorf("two RestrictionsOf read %v one at a time and %v by batch; want the second batch of [ghost phantom]", single, batches)
		}
	})
	t.Run("one at a time", func(t *testing.T) {
		t.Parallel()
		repo, domains, _ := memoryFixture()
		repo.restrictAccount("ghost", moderation.RestrictLogin)
		accounts := newCountingDomains(domains)
		policy := appmoderation.NewAccountPolicy(repo, accounts, memoryClock())
		for i := range 2 {
			got, err := policy.Restrictions(t.Context(), "ghost")
			if err != nil || !sameRestrictions(got, []moderation.Restriction{moderation.RestrictLogin}) {
				t.Fatalf("call %d: Restrictions(ghost) = %v, %v; want [login]", i, got, err)
			}
		}
		if single, _ := accounts.reads(); !slices.Equal(single, []string{"ghost", "ghost"}) {
			t.Errorf("two Restrictions of an unknown account read %v; want [ghost ghost]", single)
		}
	})
}

// TestRestrictionsOfRemembersNothingOnError checks that a failed read of domains fails the call
// and remembers nothing, so that the next call reads the accounts again.
func TestRestrictionsOfRemembersNothingOnError(t *testing.T) {
	t.Parallel()
	repo, domains, want := memoryFixture()
	accounts := newCountingDomains(domains)
	policy := appmoderation.NewAccountPolicy(repo, batchDomains{accounts}, memoryClock())
	ids := []string{"spammer", "local", "friend"}
	broken := errors.New("database is down")

	accounts.setFail(broken)
	if _, err := policy.RestrictionsOf(t.Context(), ids); !errors.Is(err, broken) {
		t.Fatalf("RestrictionsOf with a failing read = %v; want %v", err, broken)
	}
	if _, err := policy.Restrictions(t.Context(), "spammer"); !errors.Is(err, broken) {
		t.Fatalf("Restrictions with a failing read = %v; want %v", err, broken)
	}
	accounts.setFail(nil)
	accounts.reads()

	got, err := policy.RestrictionsOf(t.Context(), ids)
	if err != nil {
		t.Fatal(err)
	}
	checkRestrictionsOf(t, got, want)
	single, batches := accounts.reads()
	if len(single) != 0 || len(batches) != 1 || len(batches[0]) != len(ids) {
		t.Errorf("RestrictionsOf after a failure read %v one at a time and %v by batch; want one batch of all", single, batches)
	}
}

// TestRestrictionsOfSeesNewRestrictions checks that remembering domains does not remember
// restrictions: one added to an account or a domain between two calls is in effect at the second.
func TestRestrictionsOfSeesNewRestrictions(t *testing.T) {
	t.Parallel()
	repo, domains, want := memoryFixture()
	accounts := newCountingDomains(domains)
	policy := appmoderation.NewAccountPolicy(repo, batchDomains{accounts}, memoryClock())
	ids := []string{"spammer", "local", "friend"}

	got, err := policy.RestrictionsOf(t.Context(), ids)
	if err != nil {
		t.Fatal(err)
	}
	checkRestrictionsOf(t, got, want)
	accounts.reads()

	repo.restrictDomain("ok.example", moderation.RestrictMediaFetch)
	repo.restrictAccount("local", moderation.RestrictLogin)
	got, err = policy.RestrictionsOf(t.Context(), ids)
	if err != nil {
		t.Fatal(err)
	}
	checkRestrictionsOf(t, got, map[string][]moderation.Restriction{
		"spammer": want["spammer"],
		"local":   {moderation.RestrictPost, moderation.RestrictLogin},
		"friend":  {moderation.RestrictMediaFetch},
	})
	if r, err := policy.Restrictions(t.Context(), "friend"); err != nil || !sameRestrictions(r, []moderation.Restriction{moderation.RestrictMediaFetch}) {
		t.Errorf("Restrictions(friend) = %v, %v; want [media_fetch]", r, err)
	}
	if single, batches := accounts.reads(); len(single) != 0 || len(batches) != 0 {
		t.Errorf("calls after the new restrictions read %v and %v; want no account read", single, batches)
	}
}

// TestRestrictionsRemembersBoundedDomains checks that a policy remembers the domains of
// AccountDomainsRemembered accounts at most, dropping the least recently used first, a lookup
// counting as a use.
func TestRestrictionsRemembersBoundedDomains(t *testing.T) {
	t.Parallel()
	n := appmoderation.AccountDomainsRemembered
	id := func(i int) string { return fmt.Sprintf("acct-%05d", i) }
	domains := map[string]string{}
	for i := range n + 1 {
		domains[id(i)] = fmt.Sprintf("d%d.example", i%7)
	}
	accounts := newCountingDomains(domains)
	policy := appmoderation.NewAccountPolicy(newRestrictionRepo(), batchDomains{accounts}, memoryClock())
	ctx := t.Context()
	restrictions := func(i int) {
		t.Helper()
		if _, err := policy.Restrictions(ctx, id(i)); err != nil {
			t.Fatalf("Restrictions(%s): %v", id(i), err)
		}
	}
	readsOf := func(want ...string) {
		t.Helper()
		single, batches := accounts.reads()
		if !slices.Equal(single, want) || len(batches) != 0 {
			t.Errorf("read %v one at a time and %v by batch; want %v", single, batches, want)
		}
	}

	// Fill the memory in order, acct-00000 the least recently used.
	for i := range n {
		restrictions(i)
	}
	if single, _ := accounts.reads(); len(single) != n {
		t.Fatalf("filling read %d accounts; want %d", len(single), n)
	}
	// All of them are remembered; a lookup of acct-00000 makes acct-00001 the least recently used.
	restrictions(0)
	readsOf()
	if _, err := policy.RestrictionsOf(ctx, []string{id(0), id(n - 1)}); err != nil {
		t.Fatal(err)
	}
	readsOf()

	// One account more drops acct-00001, and only it.
	restrictions(n)
	readsOf(id(n))
	restrictions(0)
	restrictions(n)
	restrictions(2)
	restrictions(n - 1)
	readsOf()
	restrictions(1)
	readsOf(id(1))

	// The memory stays at the bound however many accounts a policy sees: reading acct-00001
	// again dropped the least recently used then, acct-00003.
	restrictions(3)
	readsOf(id(3))
}
