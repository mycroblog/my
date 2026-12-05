// SPDX-License-Identifier: AGPL-3.0-only

package federationtest

import (
	"bytes"
	"context"
	"errors"
	"testing"

	appfederation "github.com/mycroblog/my/internal/app/federation"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/federation"
)

// inboxRepoReadsWithDocument checks FindReceivedWithDocument: the activity and its document, as
// FindReceivedActivity and FindReceivedDocument read them, and ErrNotFound when the activity, or
// only its document, is missing, also once the activity is released.
func inboxRepoReadsWithDocument(t *testing.T, r *inboxRepo) {
	ctx := t.Context()
	if _, _, err := r.h.Inbox.FindReceivedWithDocument(ctx, inboxAlice+"/activities/unknown"); !errors.Is(err, appfederation.ErrNotFound) {
		t.Errorf("FindReceivedWithDocument(unknown) = %v, want ErrNotFound", err)
	}
	bare := r.activity("bare", federation.TrustSigned)
	r.record(t, bare, nil)
	if _, _, err := r.h.Inbox.FindReceivedWithDocument(ctx, bare.ActivityURI); !errors.Is(err, appfederation.ErrNotFound) {
		t.Errorf("FindReceivedWithDocument(no document) = %v, want ErrNotFound", err)
	}
	a := r.activity("kept", federation.TrustSigned)
	doc := []byte(`{ "id": "` + string(a.ActivityURI) + `", "type":"Create", "zz": 1.50, "aa": 1e2 }`)
	r.record(t, a, doc)
	got, gotDoc, err := r.h.Inbox.FindReceivedWithDocument(ctx, a.ActivityURI)
	if err != nil || !equalReceivedActivity(got, a) || !bytes.Equal(gotDoc, doc) {
		t.Errorf("FindReceivedWithDocument = %+v, %q, %v; want %+v, %q", got, gotDoc, err, a, doc)
	}
	if one, err := r.h.Inbox.FindReceivedActivity(ctx, a.ActivityURI); err != nil || !equalReceivedActivity(one, got) {
		t.Errorf("FindReceivedActivity = %+v, %v; want what FindReceivedWithDocument read, %+v", one, err, got)
	}

	refetched := r.activity("refetched", federation.TrustRefetch)
	refetched.Scheme = "rfc9421"
	r.record(t, refetched, []byte(`{}`))
	if got, gotDoc, err := r.h.Inbox.FindReceivedWithDocument(ctx, refetched.ActivityURI); err != nil || !equalReceivedActivity(got, refetched) || string(gotDoc) != `{}` {
		t.Errorf("FindReceivedWithDocument(refetch) = %+v, %q, %v; want %+v", got, gotDoc, err, refetched)
	}
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		_, err := r.h.Inbox.ReleaseUnconfirmedActivity(ctx, tx, refetched.ActivityURI)
		return err
	})
	if _, _, err := r.h.Inbox.FindReceivedWithDocument(ctx, refetched.ActivityURI); !errors.Is(err, appfederation.ErrNotFound) {
		t.Errorf("FindReceivedWithDocument(released) = %v, want ErrNotFound", err)
	}
}

// inboxRepoAnyTombstoned checks AnyRemoteObjectTombstoned: true when one of the URIs has a
// tombstone that the actor itself left, as RemoteObjectTombstoned of each URI says; a tombstone
// of another actor does not count (ADR-0006 §9), and no URIs are never tombstoned.
func inboxRepoAnyTombstoned(t *testing.T, r *inboxRepo) {
	ctx := t.Context()
	carol := federation.IRI("https://remote.example/users/carol")
	byCarol := federation.IRI(inboxAlice + "/notes/deleted-by-carol")
	byAlice := federation.IRI(inboxAlice + "/notes/deleted-by-alice")
	activity := federation.IRI(inboxAlice + "/activities/undone")
	other := federation.IRI(inboxAlice + "/notes/other")
	for i, ts := range []federation.RemoteObjectTombstone{
		{URI: byCarol, ActorURI: carol, ActivityURI: carol + "/activities/delete-1", ReceivedAt: r.clock.Now()},
		{URI: byAlice, ActorURI: inboxAlice, ActivityURI: inboxAlice + "/activities/delete-1", ReceivedAt: r.clock.Now()},
		{URI: activity, ActorURI: inboxAlice, ActivityURI: inboxAlice + "/activities/undo-1", ReceivedAt: r.clock.Now()},
	} {
		r.tx(t, func(ctx context.Context, tx uow.Tx) error {
			ok, err := r.h.Inbox.InsertRemoteObjectTombstone(ctx, tx, ts)
			if err == nil && !ok {
				t.Errorf("InsertRemoteObjectTombstone #%d = false, want it recorded", i)
			}
			return err
		})
	}
	cases := []struct {
		uris  []federation.IRI
		actor federation.IRI
		want  bool
	}{
		{nil, inboxAlice, false},
		{[]federation.IRI{}, inboxAlice, false},
		{[]federation.IRI{other}, inboxAlice, false},
		{[]federation.IRI{byCarol}, inboxAlice, false},
		{[]federation.IRI{byCarol, other}, inboxAlice, false},
		{[]federation.IRI{byAlice}, inboxAlice, true},
		{[]federation.IRI{other, byAlice}, inboxAlice, true},
		{[]federation.IRI{byCarol, activity}, inboxAlice, true},
		{[]federation.IRI{other, other, activity}, inboxAlice, true},
		{[]federation.IRI{byAlice, activity}, carol, false},
		{[]federation.IRI{byAlice, byCarol}, carol, true},
		{[]federation.IRI{byAlice}, "https://remote.example/users/dave", false},
	}
	for _, c := range cases {
		got, err := r.h.Inbox.AnyRemoteObjectTombstoned(ctx, c.uris, c.actor)
		if err != nil || got != c.want {
			t.Errorf("AnyRemoteObjectTombstoned(%v, %s) = %t, %v; want %t", c.uris, c.actor, got, err, c.want)
		}
		// RemoteObjectTombstoned keeps the same meaning for one URI.
		var each bool
		for _, uri := range c.uris {
			ok, err := r.h.Inbox.RemoteObjectTombstoned(ctx, uri, c.actor)
			if err != nil {
				t.Fatalf("RemoteObjectTombstoned(%s, %s) = %v", uri, c.actor, err)
			}
			each = each || ok
		}
		if each != c.want {
			t.Errorf("RemoteObjectTombstoned of each of %v by %s = %t, want %t", c.uris, c.actor, each, c.want)
		}
	}
}
