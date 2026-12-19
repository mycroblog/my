// SPDX-License-Identifier: AGPL-3.0-only

package contenttest

import (
	"slices"
	"testing"

	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/content"
)

// statusListsOpenReplies checks ListOpenRepliesOf, which the replies collection of a status reads
// (ADR-0018 §16): the public and unlisted direct replies, local and remote, in ID order, without the
// deleted and the held ones, limit at a time after a cursor.
func statusListsOpenReplies(t *testing.T, e *StatusEnv) {
	ctx := t.Context()
	parent := e.NewStatus(e.IDs.NewID(), content.VisibilityPublic)
	e.mustCreate(t, parent)
	other := e.NewStatus(e.IDs.NewID(), content.VisibilityPublic)
	e.mustCreate(t, other)
	reply := func(v content.Visibility, to content.Status, remote bool) content.Status {
		s := e.NewStatus(e.IDs.NewID(), v)
		s.InReplyToURI = to.URI
		if remote {
			s.IsLocal, s.URI = false, "https://remote.example/notes/"+s.ID
		}
		return s
	}
	created := func(v content.Visibility, to content.Status, remote bool) content.Status {
		s := reply(v, to, remote)
		e.mustCreate(t, s)
		return s
	}
	first := created(content.VisibilityPublic, parent, false)
	created(content.VisibilityLocal, parent, false)
	second := created(content.VisibilityUnlisted, parent, true)
	created(content.VisibilityPrivate, parent, true)
	created(content.VisibilityDirect, parent, false)
	created(content.VisibilityPublic, first, false) // a reply to a reply
	created(content.VisibilityPublic, other, false)
	e.MustRemove(t, created(content.VisibilityPublic, parent, false))
	third := created(content.VisibilityUnlisted, parent, false)

	list := func(when, statusID, after string, limit int, want ...content.Status) {
		t.Helper()
		got, err := e.H.Statuses.ListOpenRepliesOf(ctx, statusID, after, limit)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: ListOpenRepliesOf = %+v, %v; want %+v", when, got, err, want)
		}
	}
	list("all", parent.ID, "", 10, first, second, third)
	list("the first page", parent.ID, "", 2, first, second)
	list("the next page", parent.ID, second.ID, 2, third)
	list("after the last", parent.ID, third.ID, 2)
	list("a status without replies", third.ID, "", 10)
	list("a missing status", e.IDs.NewID(), "", 10)

	approvals, ok := e.H.Statuses.(appcontent.ApprovalRepository)
	if !ok {
		t.Fatal("the repository keeps no approvals")
	}
	held := reply(content.VisibilityPublic, parent, true)
	rev := e.FirstRevision(held)
	req := content.InteractionRequest{
		ID: e.IDs.NewID(), Kind: content.InteractionReply, Direction: content.DirectionInbound, TargetURI: parent.URI,
		TargetAccountID: parent.AuthorAccountID, InteractingURI: held.URI, InteractingAccountID: held.AuthorAccountID, CreatedAt: e.Clock.Now(),
	}
	if err := e.H.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		if err := e.H.Statuses.InsertStatus(ctx, tx, held); err != nil {
			return err
		}
		if err := e.H.Statuses.InsertRevision(ctx, tx, rev); err != nil {
			return err
		}
		if _, err := approvals.InsertInteractionRequest(ctx, tx, req); err != nil {
			return err
		}
		return tx.Emit(ctx, appcontent.StatusCreated{Status: held, Revision: rev, HeldReply: true})
	}); err != nil {
		t.Fatal(err)
	}
	list("with a held reply", parent.ID, "", 10, first, second, third)
	if err := e.H.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		ev := content.InteractionEvent{ID: e.IDs.NewID(), RequestID: req.ID, Kind: content.InteractionEventAccepted, OccurredAt: e.Clock.Now()}
		if err := approvals.InsertInteractionEvent(ctx, tx, ev); err != nil {
			return err
		}
		return tx.Emit(ctx, appcontent.StatusReleased{Status: held, Revision: rev})
	}); err != nil {
		t.Fatal(err)
	}
	list("with the held reply approved", parent.ID, "", 10, first, second, third, held)
}
