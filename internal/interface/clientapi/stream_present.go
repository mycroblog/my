// SPDX-License-Identifier: AGPL-3.0-only

package clientapi

import (
	"context"
	"sync"
	"time"

	appcontent "github.com/mycroblog/my/internal/app/content"
	apptimeline "github.com/mycroblog/my/internal/app/timeline"
	appvoice "github.com/mycroblog/my/internal/app/voice"
	"github.com/mycroblog/my/internal/domain/timeline"
)

// sharedStatusTTL is how long the streams of a process keep a status that one of them read for
// all: they handle a signal within moments of each other.
const sharedStatusTTL = 10 * time.Second

// sharedReadTimeout bounds the read of a status for every stream, which no request owns.
const sharedReadTimeout = 30 * time.Second

// viewsBatch is a TimelineReader that presents statuses to many viewers at once, as
// *appcontent.Reader does.
type viewsBatch interface {
	ViewsFor(ctx context.Context, viewers []appcontent.Viewer, ids []string) (map[string][]appcontent.StatusView, error)
}

// presentFor reads items for each of viewers, one per account, in the filter context c, by
// account, with a number of queries that does not grow with them. It is not ok when each viewer
// has to read them alone: the reader has no viewsBatch, or a status links to a voice chat room,
// which is shown as the token of each viewer allows (readStatusVoiceRooms).
func (s *Server) presentFor(ctx context.Context, viewers []appcontent.Viewer, c timeline.FilterContext, items []statusItem) (map[string]presentedItems, bool, error) {
	batch, ok := s.o.TimelineReader.(viewsBatch)
	if !ok {
		return nil, false, nil
	}
	byViewer, err := batch.ViewsFor(ctx, viewers, statusIDsOf(items))
	if err != nil {
		return nil, false, err
	}
	var all []appcontent.StatusView
	for _, v := range viewers {
		all = append(all, byViewer[v.AccountID]...)
	}
	if s.linkVoiceRooms(all) {
		return nil, false, nil
	}
	boosts, err := s.readBoosts(ctx, items)
	if err != nil {
		return nil, false, err
	}
	parts, err := s.statusParts(ctx, all, boosts.found...)
	if err != nil {
		return nil, false, err
	}
	filters := map[string]*apptimeline.StatusFilter{}
	if s.o.StatusFilters != nil {
		accountIDs := make([]string, len(viewers))
		for i, v := range viewers {
			accountIDs[i] = v.AccountID
		}
		if filters, err = s.o.StatusFilters.StatusFiltersOf(ctx, accountIDs, c); err != nil {
			return nil, false, err
		}
	}
	out := make(map[string]presentedItems, len(viewers))
	for _, v := range viewers {
		out[v.AccountID] = presentedItems{views: byViewer[v.AccountID], filter: filters[v.AccountID], boosts: boosts, parts: parts}
	}
	return out, true, nil
}

// linkVoiceRooms reports whether one of views, or a status that one quotes, links to a voice chat
// room.
func (s *Server) linkVoiceRooms(views []appcontent.StatusView) bool {
	if s.o.StatusVoiceRooms == nil {
		return false
	}
	hosts := s.voiceRoomHosts()
	links := func(v appcontent.StatusView) bool {
		return appvoice.LinkedRoomID(appcontent.TextLinks(v.Revision), hosts) != ""
	}
	for _, v := range views {
		if links(v) || v.Quote != nil && v.Quote.Status != nil && links(*v.Quote.Status) {
			return true
		}
	}
	return false
}

// sharedStatuses reads the status of a signal once for the open streams of the process that show
// it: the first stream that needs it reads it for the viewers of all of them, and the others take
// it. A stream that opened after that reads it alone.
type sharedStatuses struct {
	mu      sync.Mutex
	open    map[timeline.FilterContext]map[appcontent.Viewer]int
	results map[string]*sharedStatus
}

// sharedStatus is what was read for viewers, once ready is closed; items are nil when each has to
// read the status alone.
type sharedStatus struct {
	ready   chan struct{}
	viewers map[string]appcontent.Viewer // by account
	items   map[string]presentedItems    // by account
	err     error
}

func newSharedStatuses() *sharedStatuses {
	return &sharedStatuses{open: map[timeline.FilterContext]map[appcontent.Viewer]int{}, results: map[string]*sharedStatus{}}
}

// register records an open stream of viewer that shows statuses in the filter context c, until the
// returned function is called.
func (d *sharedStatuses) register(viewer appcontent.Viewer, c timeline.FilterContext) func() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.open[c] == nil {
		d.open[c] = map[appcontent.Viewer]int{}
	}
	d.open[c][viewer]++
	return func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.open[c][viewer]--; d.open[c][viewer] <= 0 {
			delete(d.open[c], viewer)
		}
	}
}

// read returns items as viewer sees them in the filter context c, read once per key and c for the
// open streams whose accounts are in audience. It is not ok when the stream has to read them
// alone: it was not among those, another stream of its account has other scopes, or presentFor
// is not ok.
func (d *sharedStatuses) read(ctx context.Context, s *Server, viewer appcontent.Viewer, c timeline.FilterContext, key string, audience map[string]bool, items []statusItem) (presentedItems, bool, error) {
	if !audience[viewer.AccountID] {
		return presentedItems{}, false, nil
	}
	key = string(c) + " " + key
	d.mu.Lock()
	res, found := d.results[key]
	if !found {
		res = &sharedStatus{ready: make(chan struct{}), viewers: map[string]appcontent.Viewer{viewer.AccountID: viewer}}
		for v := range d.open[c] {
			if _, taken := res.viewers[v.AccountID]; !taken && audience[v.AccountID] {
				res.viewers[v.AccountID] = v
			}
		}
		d.results[key] = res
	}
	d.mu.Unlock()
	if !found {
		viewers := make([]appcontent.Viewer, 0, len(res.viewers))
		for _, v := range res.viewers {
			viewers = append(viewers, v)
		}
		// The client of this stream may go while the others wait for what it reads.
		work, cancel := context.WithTimeout(context.WithoutCancel(ctx), sharedReadTimeout)
		res.items, _, res.err = s.presentFor(work, viewers, c, items)
		cancel()
		close(res.ready)
		time.AfterFunc(sharedStatusTTL, func() {
			d.mu.Lock()
			defer d.mu.Unlock()
			delete(d.results, key)
		})
	}
	select {
	case <-res.ready:
	case <-ctx.Done():
		return presentedItems{}, false, ctx.Err()
	}
	if res.err != nil {
		return presentedItems{}, false, res.err
	}
	if res.viewers[viewer.AccountID] != viewer {
		return presentedItems{}, false, nil
	}
	p, ok := res.items[viewer.AccountID]
	return p, ok, nil
}
