// SPDX-License-Identifier: AGPL-3.0-only

package federationtest

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sync"
	"testing"

	appfederation "github.com/mycroblog/my/internal/app/federation"
	"github.com/mycroblog/my/internal/domain/federation"
	"github.com/mycroblog/my/pkg/testkit"
)

// inboxFailingAccounts is an account policy that suspends the accounts in suspended and fails
// for those in failing, so that a case can tell whether it was asked.
type inboxFailingAccounts struct {
	mu        sync.Mutex
	suspended map[string]bool
	failing   map[string]bool
}

func (p *inboxFailingAccounts) AccountFederationSuspended(_ context.Context, accountID string) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.failing[accountID] {
		return false, errors.New("the account policy was asked")
	}
	return p.suspended[accountID], nil
}

// inboxReadsStep is one activity of inboxSameWhateverTheReads with the outcome it must have.
type inboxReadsStep struct {
	name string
	// before changes the env before the activity is processed.
	before func(e *inboxProcessEnv, accounts *inboxFailingAccounts)
	doc    func(t *testing.T) []byte
	want   appfederation.InboxOutcome
}

// inboxSameWhateverTheReads checks that how many reads of a job run together
// (InboxProcessorDeps.Reads) does not change what the inbox makes of an activity: a Create whose
// object or activity its sender tombstoned is dropped, even when the object is stored; another
// actor's tombstone does not hold back a Create; a restricted account or domain is refused, the
// domain judged before the account; and the handler sees only the Creates it handles.
func inboxSameWhateverTheReads(t *testing.T, newHarness InboxFactory) {
	carol := "https://remote.example/users/carol"
	note := func(n string) string { return inboxAlice + "/notes/reads-" + n }
	aliceAccount := testkit.NamedID("account:" + inboxAlice)
	bobAccount := testkit.NamedID("account:" + inboxBob)
	steps := []inboxReadsStep{
		{name: "Delete of an unknown note", doc: func(t *testing.T) []byte {
			return inboxDoc(t, "Delete", note("1")+"#delete", "", note("1"))
		}, want: appfederation.InboxTombstoned},
		{name: "Create of a tombstoned note", doc: func(t *testing.T) []byte {
			return inboxDoc(t, "Create", note("1")+"/activity", "", inboxNote(note("1")))
		}, want: appfederation.InboxDropped},
		{name: "Undo of an unknown activity", doc: func(t *testing.T) []byte {
			return inboxDoc(t, "Undo", inboxAlice+"#undo-reads", "", inboxAlice+"#create-reads")
		}, want: appfederation.InboxTombstoned},
		{name: "Create whose activity is tombstoned", doc: func(t *testing.T) []byte {
			return inboxDoc(t, "Create", inboxAlice+"#create-reads", "", inboxNote(note("2")))
		}, want: appfederation.InboxDropped},
		{name: "Delete of another unknown note", doc: func(t *testing.T) []byte {
			return inboxDoc(t, "Delete", note("3")+"#delete", "", note("3"))
		}, want: appfederation.InboxTombstoned},
		{name: "Create of a tombstoned note that is stored", before: func(e *inboxProcessEnv, _ *inboxFailingAccounts) {
			e.notes.mu.Lock()
			defer e.notes.mu.Unlock()
			e.notes.live[federation.IRI(note("3"))] = true
		}, doc: func(t *testing.T) []byte {
			return inboxDoc(t, "Create", note("3")+"/activity", "", inboxNote(note("3")))
		}, want: appfederation.InboxDropped},
		{name: "another actor's Delete of an unknown note", before: func(e *inboxProcessEnv, _ *inboxFailingAccounts) {
			e.actors.mu.Lock()
			defer e.actors.mu.Unlock()
			e.actors.known[federation.IRI(carol)] = true
		}, doc: func(t *testing.T) []byte {
			return inboxDoc(t, "Delete", carol+"#delete-reads", carol, note("4"))
		}, want: appfederation.InboxTombstoned},
		{name: "Create of a note another actor tombstoned", doc: func(t *testing.T) []byte {
			return inboxDoc(t, "Create", note("4")+"/activity", "", inboxNote(note("4")))
		}, want: appfederation.InboxHandled},
		{name: "Create of a new note", doc: func(t *testing.T) []byte {
			return inboxDoc(t, "Create", note("5")+"/activity", "", inboxNote(note("5")))
		}, want: appfederation.InboxHandled},
		{name: "Create of a suspended account", before: func(_ *inboxProcessEnv, a *inboxFailingAccounts) {
			a.mu.Lock()
			defer a.mu.Unlock()
			a.suspended[bobAccount] = true
		}, doc: func(t *testing.T) []byte {
			bobNote := inboxNote("https://other.example/notes/reads-6")
			bobNote["attributedTo"] = inboxBob
			return inboxDoc(t, "Create", "https://other.example/notes/reads-6/activity", inboxBob, bobNote)
		}, want: appfederation.InboxDropped},
		{name: "Create of a suspended domain, the account policy failing", before: func(e *inboxProcessEnv, a *inboxFailingAccounts) {
			e.domains["remote.example"] = true
			a.mu.Lock()
			defer a.mu.Unlock()
			a.failing[aliceAccount] = true
		}, doc: func(t *testing.T) []byte {
			return inboxDoc(t, "Create", note("7")+"/activity", "", inboxNote(note("7")))
		}, want: appfederation.InboxDropped},
	}
	type result struct {
		Outcomes []appfederation.InboxOutcome
		Seen     []federation.IRI
	}
	run := func(t *testing.T, reads int) result {
		t.Helper()
		e := newInboxProcessEnv(t, newHarness)
		accounts := &inboxFailingAccounts{suspended: map[string]bool{}, failing: map[string]bool{}}
		e.processor = appfederation.NewInboxProcessor(appfederation.InboxProcessorDeps{
			UnitOfWork: e.h.UnitOfWork, Repository: e.h.Inbox, Actors: e.actors, Fetcher: e.fetcher,
			Domains: e.domains, Accounts: accounts, Clock: e.clock, Reads: reads,
		})
		e.wireStandIns()
		var r result
		for _, s := range steps {
			if s.before != nil {
				s.before(e, accounts)
			}
			uri := e.receive(t, s.doc(t), federation.TrustSigned)
			got, err := e.processor.Process(t.Context(), uri, federation.TrustSigned)
			if err != nil {
				t.Errorf("reads %d: %s: Process = %v, want %q", reads, s.name, err, s.want)
			} else if got != s.want {
				t.Errorf("reads %d: %s = %q, want %q", reads, s.name, got, s.want)
			}
			r.Outcomes = append(r.Outcomes, got)
		}
		e.notes.mu.Lock()
		defer e.notes.mu.Unlock()
		for uri := range e.notes.seen {
			r.Seen = append(r.Seen, uri)
		}
		slices.Sort(r.Seen)
		if want := []federation.IRI{federation.IRI(note("4")), federation.IRI(note("5"))}; !slices.Equal(r.Seen, want) {
			t.Errorf("reads %d: notes the handler took in = %v, want %v", reads, r.Seen, want)
		}
		return r
	}
	results := map[int]result{}
	for _, reads := range []int{0, 1, 4, 16} {
		t.Run(fmt.Sprintf("Reads%d", reads), func(t *testing.T) { results[reads] = run(t, reads) })
	}
	for reads, r := range results {
		if !reflect.DeepEqual(r, results[1]) {
			t.Errorf("with reads %d: %+v; with reads 1: %+v", reads, r, results[1])
		}
	}
}
