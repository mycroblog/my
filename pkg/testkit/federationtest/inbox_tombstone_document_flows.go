// SPDX-License-Identifier: AGPL-3.0-only

package federationtest

import (
	"errors"
	"testing"

	appfederation "github.com/mycroblog/my/internal/app/federation"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/federation"
	"github.com/mycroblog/my/pkg/testkit"
)

// documentGone checks that the activity uri keeps its record but not its document, and that it
// is the activity that left a tombstone.
func (e *inboxProcessEnv) documentGone(t *testing.T, uri federation.IRI) {
	t.Helper()
	ctx := t.Context()
	if _, err := e.h.Inbox.FindReceivedActivity(ctx, uri); err != nil {
		t.Errorf("FindReceivedActivity(%s) = %v, want the record kept", uri, err)
	}
	if _, err := e.h.Inbox.FindReceivedDocument(ctx, uri); !errors.Is(err, appfederation.ErrNotFound) {
		t.Errorf("FindReceivedDocument(%s) = %v, want ErrNotFound", uri, err)
	}
	if _, _, err := e.h.Inbox.FindReceivedWithDocument(ctx, uri); !errors.Is(err, appfederation.ErrNotFound) {
		t.Errorf("FindReceivedWithDocument(%s) = %v, want ErrNotFound", uri, err)
	}
	if ok, err := e.h.Inbox.ActivityTombstoned(ctx, uri); err != nil || !ok {
		t.Errorf("ActivityTombstoned(%s) = %t, %v; want true", uri, ok, err)
	}
}

// documentKept checks that the activity uri keeps its record and its document doc.
func (e *inboxProcessEnv) documentKept(t *testing.T, uri federation.IRI, doc []byte) {
	t.Helper()
	ctx := t.Context()
	if _, got, err := e.h.Inbox.FindReceivedWithDocument(ctx, uri); err != nil || string(got) != string(doc) {
		t.Errorf("FindReceivedWithDocument(%s) = %s, %v; want the document kept", uri, got, err)
	}
}

// redelivered records doc again, as the synchronous part of the inbox does when it arrives a
// second time, and reports whether it was recorded as new.
func (e *inboxProcessEnv) redelivered(t *testing.T, doc []byte) bool {
	t.Helper()
	ctx := t.Context()
	env, err := federation.ReadEnvelope(doc, appfederation.CanonicalHost)
	if err != nil {
		t.Fatalf("ReadEnvelope(%s): %v", doc, err)
	}
	a := federation.ReceivedActivity{
		ActivityURI: env.ActivityURI(doc), ActorURI: env.Actor, Type: env.Type, Scheme: "cavage", Trust: federation.TrustSigned,
		ReceivedAt: e.clock.Now(),
	}
	var recorded bool
	err = e.h.UnitOfWork.Tx(ctx, func(tx uow.Tx) (err error) {
		recorded, err = e.h.Inbox.InsertReceivedActivity(ctx, tx, a)
		return err
	})
	if err != nil {
		t.Fatalf("InsertReceivedActivity(%s): %v", a.ActivityURI, err)
	}
	return recorded
}

// rerunTombstoned checks that the job of the tombstoned activity uri, run again after its
// document is gone, completes and that processing it again ends as tombstoned.
func (e *inboxProcessEnv) rerunTombstoned(t *testing.T, uri federation.IRI) {
	t.Helper()
	if r := e.job(t, uri, federation.TrustSigned); !r.IsDone() {
		t.Errorf("job of %s again without its document = %+v, want Done", uri, r)
	}
	if got, err := e.processor.Process(t.Context(), uri, federation.TrustSigned); err != nil || got != appfederation.InboxTombstoned {
		t.Errorf("Process(%s) again without its document = %q, %v; want %q", uri, got, err, appfederation.InboxTombstoned)
	}
}

// inboxDropsDocumentOfTombstonedDelete checks that a Delete of an unknown object loses its
// document and keeps its record and its tombstone, that its redelivery is a duplicate, and that
// its job run again ends as tombstoned.
func inboxDropsDocumentOfTombstonedDelete(t *testing.T, e *inboxProcessEnv) {
	note := inboxAlice + "/notes/unknown"
	doc := inboxDoc(t, "Delete", note+"#delete", "", map[string]any{"id": note, "type": "Tombstone"})
	if got := e.process(t, doc); got != appfederation.InboxTombstoned {
		t.Fatalf("Delete of an unknown note = %q, want %q", got, appfederation.InboxTombstoned)
	}
	uri := federation.IRI(note + "#delete")
	e.documentGone(t, uri)
	if !e.tombstoned(t, federation.IRI(note)) {
		t.Errorf("%s has no tombstone", note)
	}
	if e.redelivered(t, doc) {
		t.Error("redelivery of the Delete was recorded as new, want a duplicate")
	}
	e.rerunTombstoned(t, uri)
	if !e.tombstoned(t, federation.IRI(note)) {
		t.Errorf("%s lost its tombstone after the rerun", note)
	}
	// The tombstone still drops the Create arriving later.
	if got := e.process(t, inboxDoc(t, "Create", note+"/activity", "", inboxNote(note))); got != appfederation.InboxDropped {
		t.Errorf("Create after its Delete = %q, want %q", got, appfederation.InboxDropped)
	}
}

// inboxDropsDocumentOfTombstonedUndo checks the same as inboxDropsDocumentOfTombstonedDelete
// for an Undo of an unknown embedded Follow, which tombstones the pair, and of an IRI no handler
// knows.
func inboxDropsDocumentOfTombstonedUndo(t *testing.T, e *inboxProcessEnv) {
	local := "https://" + testkit.ContractHost + "/ap/actors/x"
	follow := inboxAlice + "#follow-unknown"
	doc := inboxDoc(t, "Undo", inboxAlice+"#undo-unknown", "", map[string]any{"id": follow, "type": "Follow", "actor": inboxAlice, "object": local})
	if got := e.process(t, doc); got != appfederation.InboxTombstoned {
		t.Fatalf("Undo of an unknown Follow = %q, want %q", got, appfederation.InboxTombstoned)
	}
	uri := federation.IRI(inboxAlice + "#undo-unknown")
	e.documentGone(t, uri)
	if e.redelivered(t, doc) {
		t.Error("redelivery of the Undo was recorded as new, want a duplicate")
	}
	e.rerunTombstoned(t, uri)
	// The tombstone of the pair still drops the next Follow of it.
	if got := e.process(t, inboxDoc(t, "Follow", inboxAlice+"#follow-next", "", local)); got != appfederation.InboxDropped {
		t.Errorf("Follow of the pair after its Undo = %q, want %q", got, appfederation.InboxDropped)
	}

	// An Undo of an IRI alone that no handler knows.
	like := inboxAlice + "#like-unknown"
	bare := inboxDoc(t, "Undo", inboxAlice+"#undo-like", "", like)
	if got := e.process(t, bare); got != appfederation.InboxTombstoned {
		t.Fatalf("Undo of an unknown IRI = %q, want %q", got, appfederation.InboxTombstoned)
	}
	e.documentGone(t, inboxAlice+"#undo-like")
	if !e.tombstoned(t, federation.IRI(like)) {
		t.Errorf("%s has no tombstone", like)
	}
	e.rerunTombstoned(t, inboxAlice+"#undo-like")
}

// inboxKeepsDocumentOfSecondDelete checks that a second Delete of a URI by the same actor, under
// another activity id, ends as tombstoned but leaves no tombstone of its own and keeps its
// document.
func inboxKeepsDocumentOfSecondDelete(t *testing.T, e *inboxProcessEnv) {
	ctx := t.Context()
	note := inboxAlice + "/notes/twice"
	if got := e.process(t, inboxDoc(t, "Delete", note+"#delete-1", "", note)); got != appfederation.InboxTombstoned {
		t.Fatalf("first Delete = %q, want %q", got, appfederation.InboxTombstoned)
	}
	second := inboxDoc(t, "Delete", note+"#delete-2", "", note)
	if got := e.process(t, second); got != appfederation.InboxTombstoned {
		t.Fatalf("second Delete = %q, want %q", got, appfederation.InboxTombstoned)
	}
	uri := federation.IRI(note + "#delete-2")
	e.documentKept(t, uri, second)
	if ok, err := e.h.Inbox.ActivityTombstoned(ctx, uri); err != nil || ok {
		t.Errorf("ActivityTombstoned(second Delete) = %t, %v; want false", ok, err)
	}
	e.documentGone(t, federation.IRI(note+"#delete-1"))
	// The second Delete run again still ends as tombstoned.
	if got, err := e.processor.Process(ctx, uri, federation.TrustSigned); err != nil || got != appfederation.InboxTombstoned {
		t.Errorf("second Delete again = %q, %v; want %q", got, err, appfederation.InboxTombstoned)
	}
	e.documentKept(t, uri, second)
}

// inboxKeepsDocumentOfOtherOutcomes checks that every outcome other than tombstoned keeps the
// document: handled, unhandled, and dropped.
func inboxKeepsDocumentOfOtherOutcomes(t *testing.T, e *inboxProcessEnv) {
	note := inboxAlice + "/notes/known"
	local := "https://" + testkit.ContractHost + "/ap/actors/x"
	follow := inboxAlice + "#follow-known"
	cases := []struct {
		name string
		doc  []byte
		want appfederation.InboxOutcome
	}{
		{"Create", inboxDoc(t, "Create", note+"/activity", "", inboxNote(note)), appfederation.InboxHandled},
		{"Delete of a known note", inboxDoc(t, "Delete", note+"#delete", "", note), appfederation.InboxHandled},
		{"Follow", inboxDoc(t, "Follow", follow, "", local), appfederation.InboxHandled},
		{"Undo of a known Follow", inboxDoc(t, "Undo", follow+"#undo", "", map[string]any{"id": follow, "type": "Follow", "actor": inboxAlice, "object": local}), appfederation.InboxHandled},
		{"Move", inboxDoc(t, "Move", inboxAlice+"#move", "", inboxAlice), appfederation.InboxUnhandled},
		{"Delete of another server's note", inboxDoc(t, "Delete", inboxAlice+"#delete-foreign", "", "https://other.example/notes/1"), appfederation.InboxDropped},
	}
	for _, c := range cases {
		got := e.process(t, c.doc)
		if got != c.want {
			t.Errorf("%s = %q, want %q", c.name, got, c.want)
		}
		env, err := federation.ReadEnvelope(c.doc, appfederation.CanonicalHost)
		if err != nil {
			t.Fatal(err)
		}
		uri := env.ActivityURI(c.doc)
		e.documentKept(t, uri, c.doc)
		if ok, err := e.h.Inbox.ActivityTombstoned(t.Context(), uri); err != nil || ok {
			t.Errorf("ActivityTombstoned(%s) = %t, %v; want false", c.name, ok, err)
		}
	}
}
