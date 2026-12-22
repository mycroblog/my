// SPDX-License-Identifier: AGPL-3.0-only

package graph_test

import (
	"slices"
	"testing"

	appgraph "github.com/mycroblog/my/internal/app/graph"
	"github.com/mycroblog/my/internal/app/stream"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/graph"
)

type recordedSignals []stream.Event

func (r *recordedSignals) Publish(e stream.Event) { *r = append(*r, e) }

// TestCommitHooksSignalBlocksAndMutes checks that every event of a block, a mute, or a mute of a
// domain signals the streams of the account that made it, those of many at once included.
func TestCommitHooksSignalBlocksAndMutes(t *testing.T) {
	block := func(a, b string) graph.Block { return graph.Block{BlockerAccountID: a, BlockedAccountID: b} }
	mute := func(a, b string) appgraph.Muted {
		return appgraph.Muted{Mute: graph.Mute{AccountID: a, TargetAccountID: b}}
	}
	signal := func(k stream.Kind, a, b string) stream.Event {
		return stream.Event{Kind: k, AccountID: a, TargetAccountID: b}
	}
	domain := stream.Event{Kind: stream.KindDomainMute, AccountID: "a", Domain: "remote.example"}
	for _, tc := range []struct {
		event uow.Event
		want  []stream.Event
	}{
		{appgraph.Blocked{Block: block("a", "b")}, []stream.Event{signal(stream.KindBlock, "a", "b")}},
		{appgraph.Unblocked{Block: block("a", "b")}, []stream.Event{signal(stream.KindBlock, "a", "b")}},
		{
			appgraph.BlocksCreated{Blocks: []appgraph.Blocked{{Block: block("a", "c")}, {Block: block("b", "c")}}},
			[]stream.Event{signal(stream.KindBlock, "a", "c"), signal(stream.KindBlock, "b", "c")},
		},
		{mute("a", "b"), []stream.Event{signal(stream.KindMute, "a", "b")}},
		{appgraph.Unmuted{AccountID: "a", TargetAccountID: "b"}, []stream.Event{signal(stream.KindMute, "a", "b")}},
		{
			appgraph.MutesCreated{Mutes: []appgraph.Muted{mute("a", "c"), mute("b", "c")}},
			[]stream.Event{signal(stream.KindMute, "a", "c"), signal(stream.KindMute, "b", "c")},
		},
		{appgraph.DomainMuted{Mute: graph.DomainMute{AccountID: "a", Domain: "remote.example"}}, []stream.Event{domain}},
		{appgraph.DomainUnmuted{AccountID: "a", Domain: "remote.example"}, []stream.Event{domain}},
	} {
		var got recordedSignals
		var r uow.Projectors
		appgraph.RegisterCommitHooks(&r, &got)
		r.Committed(t.Context(), []uow.Event{tc.event})
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s signals %+v, want %+v", tc.event.EventType(), got, tc.want)
		}
	}
}
