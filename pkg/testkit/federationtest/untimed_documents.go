// SPDX-License-Identifier: AGPL-3.0-only

package federationtest

import (
	"errors"
	"testing"
	"time"

	appfederation "github.com/mycroblog/my/internal/app/federation"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/federation"
)

// UntimedDocumentsContract checks that DeleteReceivedDocumentsBefore also deletes the documents that
// a release before received_activity_documents.received_at stored, by the time of their activity and
// within the same limit. untime makes the documents stored so far such ones.
func UntimedDocumentsContract(t *testing.T, h RetentionHarness, untime func(t *testing.T)) {
	ctx := t.Context()
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	const actor = federation.IRI("https://remote.example/users/alice")
	store := func(name string, at time.Time) federation.IRI {
		uri := actor + "/activities/" + federation.IRI(name)
		if err := h.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
			if _, err := h.Inbox.InsertReceivedActivity(ctx, tx, federation.ReceivedActivity{
				ActivityURI: uri, ActorURI: actor, Type: "Create", Scheme: "cavage", Trust: federation.TrustSigned, ReceivedAt: at,
			}); err != nil {
				return err
			}
			return h.Inbox.InsertReceivedDocument(ctx, tx, uri, []byte(`{"type":"Create"}`), at)
		}); err != nil {
			t.Fatal(err)
		}
		return uri
	}
	old := now.Add(-time.Hour)
	gone := []federation.IRI{store("untimed-1", old), store("untimed-2", old)}
	kept := []federation.IRI{store("untimed-recent", now)}
	untime(t)
	gone = append(gone, store("timed", old))
	kept = append(kept, store("timed-recent", now))

	for i, want := range []int64{2, 1, 0} {
		if err := h.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
			n, err := h.Purges.DeleteReceivedDocumentsBefore(ctx, tx, now.Add(-time.Minute), 2)
			if err == nil && n != want {
				t.Errorf("DeleteReceivedDocumentsBefore #%d = %d, want %d", i+1, n, want)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	find := func(uri federation.IRI) error {
		_, err := h.Inbox.FindReceivedDocument(ctx, uri)
		return err
	}
	for _, uri := range gone {
		if err := find(uri); !errors.Is(err, appfederation.ErrNotFound) {
			t.Errorf("FindReceivedDocument(%s) = %v, want ErrNotFound", uri, err)
		}
	}
	for _, uri := range kept {
		if err := find(uri); err != nil {
			t.Errorf("FindReceivedDocument(%s) = %v, want it kept", uri, err)
		}
	}
}
