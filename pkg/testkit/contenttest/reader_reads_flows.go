// SPDX-License-Identifier: AGPL-3.0-only

package contenttest

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appcontent "github.com/mycroblog/my/internal/app/content"
	appgraph "github.com/mycroblog/my/internal/app/graph"
	"github.com/mycroblog/my/internal/domain/content"
	"github.com/mycroblog/my/internal/domain/graph"
	"github.com/mycroblog/my/pkg/testkit/identitytest"
)

// errPageRead is the error that a readProbe makes its failing read return.
var errPageRead = errors.New("contenttest: the page read fails")

// readProbe counts the reads of a page that are in flight at once. Each read holds for a second
// of the time of the synctest bubble it runs in before it reads, so that the reads that run at the
// same time are all in flight together, whatever the speed of the database.
type readProbe struct {
	mu     sync.Mutex
	now    int
	most   int
	called []string
	fail   string // the read that fails with errPageRead, "" for none
}

func probed[T any](ctx context.Context, p *readProbe, name string, read func() (T, error)) (T, error) {
	p.mu.Lock()
	p.now++
	p.most = max(p.most, p.now)
	p.called = append(p.called, name)
	fail := p.fail == name
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		p.now--
		p.mu.Unlock()
	}()
	var zero T
	select {
	case <-time.After(time.Second):
	case <-ctx.Done():
		return zero, ctx.Err()
	}
	if fail {
		return zero, errPageRead
	}
	return read()
}

func (p *readProbe) result() (most int, called []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.most, append([]string(nil), p.called...)
}

// probedStatuses is a status repository whose reads of many statuses go through a readProbe.
type probedStatuses struct {
	appcontent.Repository
	p *readProbe
}

func (s probedStatuses) FindStatuses(ctx context.Context, ids []string) (map[string]content.Status, error) {
	return probed(ctx, s.p, "FindStatuses", func() (map[string]content.Status, error) { return s.Repository.FindStatuses(ctx, ids) })
}

func (s probedStatuses) FindStatusesByURIs(ctx context.Context, uris []string) (map[string]content.Status, error) {
	return probed(ctx, s.p, "FindStatusesByURIs", func() (map[string]content.Status, error) { return s.Repository.FindStatusesByURIs(ctx, uris) })
}

func (s probedStatuses) FindCurrentRevisions(ctx context.Context, ids []string) (map[string]content.Revision, error) {
	return probed(ctx, s.p, "FindCurrentRevisions", func() (map[string]content.Revision, error) { return s.Repository.FindCurrentRevisions(ctx, ids) })
}

func (s probedStatuses) FindDeletions(ctx context.Context, ids []string) (map[string]content.Deletion, error) {
	return probed(ctx, s.p, "FindDeletions", func() (map[string]content.Deletion, error) { return s.Repository.FindDeletions(ctx, ids) })
}

func (s probedStatuses) FindTags(ctx context.Context, ids []string) (map[string]content.Tag, error) {
	return probed(ctx, s.p, "FindTags", func() (map[string]content.Tag, error) { return s.Repository.FindTags(ctx, ids) })
}

func (s probedStatuses) FindCountersOf(ctx context.Context, ids []string) (map[string]content.Counters, error) {
	return probed(ctx, s.p, "FindCountersOf", func() (map[string]content.Counters, error) { return s.Repository.FindCountersOf(ctx, ids) })
}

func (s probedStatuses) SensitivitiesOverridden(ctx context.Context, ids []string) (map[string]bool, error) {
	return probed(ctx, s.p, "SensitivitiesOverridden", func() (map[string]bool, error) { return s.Repository.SensitivitiesOverridden(ctx, ids) })
}

func (s probedStatuses) FindCustomEmojis(ctx context.Context, ids []string) (map[string]content.CustomEmoji, error) {
	return probed(ctx, s.p, "FindCustomEmojis", func() (map[string]content.CustomEmoji, error) { return s.Repository.FindCustomEmojis(ctx, ids) })
}

func (s probedStatuses) StatusConversations(ctx context.Context, ids []string) (map[string]content.Conversation, error) {
	return probed(ctx, s.p, "StatusConversations", func() (map[string]content.Conversation, error) { return s.Repository.StatusConversations(ctx, ids) })
}

func (s probedStatuses) FindPollTalliesOf(ctx context.Context, ids []string) (map[string][]content.PollTally, error) {
	return probed(ctx, s.p, "FindPollTalliesOf", func() (map[string][]content.PollTally, error) { return s.Repository.FindPollTalliesOf(ctx, ids) })
}

func (s probedStatuses) ListPollVotesIn(ctx context.Context, ids []string, accountID string) (map[string][]content.PollVote, error) {
	return probed(ctx, s.p, "ListPollVotesIn", func() (map[string][]content.PollVote, error) {
		return s.Repository.ListPollVotesIn(ctx, ids, accountID)
	})
}

func (s probedStatuses) ListPollVotesOfAccountsIn(ctx context.Context, ids, accountIDs []string) (map[string]map[string][]content.PollVote, error) {
	return probed(ctx, s.p, "ListPollVotesOfAccountsIn", func() (map[string]map[string][]content.PollVote, error) {
		return s.Repository.ListPollVotesOfAccountsIn(ctx, ids, accountIDs)
	})
}

// probedInteractions is an interaction repository whose reads of many statuses go through a
// readProbe.
type probedInteractions struct {
	appcontent.InteractionRepository
	p *readProbe
}

func (r probedInteractions) FindAccountInteractions(ctx context.Context, accountID string, ids []string) (appcontent.AccountInteractions, error) {
	return probed(ctx, r.p, "FindAccountInteractions", func() (appcontent.AccountInteractions, error) {
		return r.InteractionRepository.FindAccountInteractions(ctx, accountID, ids)
	})
}

func (r probedInteractions) FindInteractionsOfAccounts(ctx context.Context, accountIDs, ids []string) (map[string]appcontent.AccountInteractions, error) {
	return probed(ctx, r.p, "FindInteractionsOfAccounts", func() (map[string]appcontent.AccountInteractions, error) {
		return r.InteractionRepository.FindInteractionsOfAccounts(ctx, accountIDs, ids)
	})
}

func (r probedInteractions) MentionedIn(ctx context.Context, ids []string, accountID string) (map[string]bool, error) {
	return probed(ctx, r.p, "MentionedIn", func() (map[string]bool, error) { return r.InteractionRepository.MentionedIn(ctx, ids, accountID) })
}

func (r probedInteractions) MentionsOfAccountsIn(ctx context.Context, ids, accountIDs []string) (map[string]map[string]bool, error) {
	return probed(ctx, r.p, "MentionsOfAccountsIn", func() (map[string]map[string]bool, error) {
		return r.InteractionRepository.MentionsOfAccountsIn(ctx, ids, accountIDs)
	})
}

func (r probedInteractions) ListReactionCountsOf(ctx context.Context, ids []string, limit int) (map[string][]content.ReactionCount, error) {
	return probed(ctx, r.p, "ListReactionCountsOf", func() (map[string][]content.ReactionCount, error) {
		return r.InteractionRepository.ListReactionCountsOf(ctx, ids, limit)
	})
}

func (r probedInteractions) FindBoosts(ctx context.Context, ids []string) (map[string]content.Boost, error) {
	return probed(ctx, r.p, "FindBoosts", func() (map[string]content.Boost, error) { return r.InteractionRepository.FindBoosts(ctx, ids) })
}

// probedAccounts is an account directory whose reads go through a readProbe.
type probedAccounts struct {
	*identitytest.StubActors
	p *readProbe
}

func (a probedAccounts) FindByID(ctx context.Context, id string) (appaccount.Actor, error) {
	return probed(ctx, a.p, "FindByID", func() (appaccount.Actor, error) { return a.StubActors.FindByID(ctx, id) })
}

func (a probedAccounts) FindByIDs(ctx context.Context, ids []string) (map[string]appaccount.Actor, error) {
	return probed(ctx, a.p, "FindByIDs", func() (map[string]appaccount.Actor, error) { return a.StubActors.FindByIDs(ctx, ids) })
}

// probedRelations is a relationship lookup whose reads go through a readProbe.
type probedRelations struct {
	*stubRelations
	p *readProbe
}

func (r probedRelations) Relationship(ctx context.Context, accountID, targetID string) (appgraph.Relationship, error) {
	return probed(ctx, r.p, "Relationship", func() (appgraph.Relationship, error) {
		return r.stubRelations.Relationship(ctx, accountID, targetID)
	})
}

// pageViews is what a Reader presents of one page: Views for one viewer and ViewsFor two.
type pageViews struct {
	views []appcontent.StatusView
	byFor map[string][]appcontent.StatusView
}

// interactionReadsAPageWithinItsBudget checks the reads of a page of statuses (Reader.page)
// against ReaderDeps.PageReads: 0 or 1 runs them in turn, as a Reader whose ports read in one
// transaction must; more runs them at once, never more than PageReads; the views are the same
// whatever PageReads is; and the error of one read is the error of the page.
func interactionReadsAPageWithinItsBudget(t *testing.T, e *interactionEnv) {
	ctx := t.Context()
	alice, bob, viewer, other := e.localAccount(), e.localAccount(), e.localAccount(), e.localAccount()
	e.follow(viewer, alice, graph.StateActive)
	e.follow(other, bob, graph.StateActive)
	var ids []string
	for i := range 6 {
		author := alice
		if i%2 == 1 {
			author = bob
		}
		var mentions []string
		if i%3 == 0 {
			mentions = []string{viewer}
		}
		ids = append(ids, e.post(t, author, content.VisibilityPublic, mentions...).ID)
	}
	ids = append(ids, e.post(t, alice, content.VisibilityPrivate).ID, e.post(t, bob, content.VisibilityDirect, other).ID)
	for _, id := range ids[:3] {
		if _, err := e.svc.Favourite(ctx, viewer, id); err != nil {
			t.Fatal(err)
		}
		if err := e.svc.Bookmark(ctx, other, id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.svc.Boost(ctx, other, ids[1]); err != nil {
		t.Fatal(err)
	}

	viewers := []appcontent.Viewer{{Kind: appcontent.ViewerLocal, AccountID: viewer}, {Kind: appcontent.ViewerLocal, AccountID: other}}
	// read presents the page with PageReads of pageReads inside a synctest bubble, and returns it
	// with the most reads in flight at once and the reads it made.
	read := func(t *testing.T, pageReads int, fail string) (got pageViews, most int, called []string, err error) {
		t.Helper()
		synctest.Test(t, func(t *testing.T) {
			p := &readProbe{fail: fail}
			r := appcontent.NewReader(appcontent.ReaderDeps{
				Statuses:      probedStatuses{Repository: e.h.Statuses, p: p},
				Interactions:  probedInteractions{InteractionRepository: e.h.Interactions, p: p},
				Accounts:      probedAccounts{StubActors: e.actors, p: p},
				Relationships: probedRelations{stubRelations: e.relations, p: p},
				Clock:         e.Clock,
				PageReads:     pageReads,
			})
			got.views, err = r.Views(t.Context(), viewers[0], ids)
			if err != nil {
				return
			}
			got.byFor, err = r.ViewsFor(t.Context(), viewers, ids)
			most, called = p.result()
		})
		return got, most, called, err
	}

	want, most, called, err := read(t, 0, "")
	if err != nil {
		t.Fatalf("Views with PageReads 0 = %v", err)
	}
	if len(want.views) == 0 || len(want.byFor) != 2 {
		t.Fatalf("Views = %d statuses, ViewsFor = %d viewers; want a page for each viewer", len(want.views), len(want.byFor))
	}
	if most != 1 {
		t.Errorf("PageReads 0: %d reads in flight at once, want them in turn", most)
	}
	if len(called) < 2 {
		t.Fatalf("the page made the reads %v, want several to probe", called)
	}

	for _, pageReads := range []int{1, 2, 3, 4, 8} {
		t.Run(fmt.Sprint("PageReads ", pageReads), func(t *testing.T) {
			got, most, _, err := read(t, pageReads, "")
			if err != nil {
				t.Fatalf("Views = %v", err)
			}
			switch {
			case pageReads <= 1 && most != 1:
				t.Errorf("%d reads in flight at once, want them in turn", most)
			case pageReads > 1 && (most < 2 || most > pageReads):
				t.Errorf("%d reads in flight at once, want some at once and never more than %d", most, pageReads)
			}
			if !reflect.DeepEqual(got.views, want.views) {
				t.Errorf("Views = %+v\nwant the views of PageReads 0 %+v", got.views, want.views)
			}
			if !reflect.DeepEqual(got.byFor, want.byFor) {
				t.Errorf("ViewsFor = %+v\nwant the views of PageReads 0 %+v", got.byFor, want.byFor)
			}
		})
	}

	// Each read that the page makes fails it with its error, at once as in turn.
	for _, fail := range uniqueNames(called) {
		t.Run("failing "+fail, func(t *testing.T) {
			for _, pageReads := range []int{0, 4} {
				if _, _, _, err := read(t, pageReads, fail); !errors.Is(err, errPageRead) {
					t.Errorf("PageReads %d: Views or ViewsFor = %v, want the error of %s", pageReads, err, fail)
				}
			}
		})
	}
}

func uniqueNames(names []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, n := range names {
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}
