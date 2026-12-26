// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/adapter/telemetry/sysmetrics"
	"github.com/mycroblog/my/internal/app/stream"
	domcontent "github.com/mycroblog/my/internal/domain/content"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/interface/clientapi/apitest"
	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit"
)

// signalScene is an app with the user streams of n followers of an author open, and a public post
// of the author.
type signalScene struct {
	app     *platform.App
	e       *timelineAPI
	author  timelineUser
	viewers []timelineUser
	streams []<-chan sseEvent
	post    string
	tracer  *testkit.Tracer
	meter   *testkit.Meter
	traces  map[string]bool
}

func newSignalScene(t *testing.T, database, url string, n int) signalScene {
	t.Helper()
	sc := signalScene{tracer: testkit.NewTracer(), meter: testkit.NewMeter()}
	cfg := loadConfig(t, map[string]string{"MY_DATABASE": database, "MY_DATABASE_URL": url, "MY_WEB_ORIGIN": webOrigin})
	app, err := platform.NewApp(t.Context(), cfg, platform.AppOptions{Logger: slog.New(slog.DiscardHandler), Tracer: sc.tracer, Meter: sc.meter})
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })
	sc.app, sc.e = app, &timelineAPI{app: app, h: app.Handler(), spec: apitest.Load(t)}
	sc.author = sc.e.user(t, "author")
	for i := range n {
		v := sc.e.user(t, fmt.Sprintf("viewer%d", i))
		sc.e.follow(t, v, sc.author)
		sc.viewers = append(sc.viewers, v)
	}
	sc.post = sc.e.post(t, sc.author, "hello", domcontent.VisibilityPublic, "en")
	srv := httptest.NewServer(sc.e.h)
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	sc.traces = serverTraces(sc.tracer, func() {
		for _, v := range sc.viewers {
			sc.streams = append(sc.streams, openTimelineStream(ctx, t, sc.e, srv, v, "/streaming"))
		}
	})
	if !testkit.Eventually(t, 5*time.Second, func() bool { return app.Streams.Len() >= n }) {
		t.Fatal("the streams did not subscribe")
	}
	return sc
}

// signal publishes ev and returns once every stream got the post in an event named name.
func (sc signalScene) signal(t *testing.T, ev stream.Event, name string) {
	t.Helper()
	sc.app.Streams.Publish(ev)
	for i, events := range sc.streams {
		select {
		case got := <-events:
			var st clientapi.Status
			if err := json.Unmarshal(got.data, &st); err != nil || got.name != name || st.Id != sc.post {
				t.Fatalf("viewer%d got %s %s, want %s of %s", i, got.name, got.data, name, sc.post)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("viewer%d got no %s", i, name)
		}
	}
}

func (sc signalScene) entry() stream.Event {
	return stream.Event{Kind: stream.KindHomeEntry, EntryID: sc.post, AuthorAccountID: sc.author.accountID}
}

func (sc signalScene) changed() stream.Event {
	return stream.Event{Kind: stream.KindStatusChanged, EntryID: sc.post, AuthorAccountID: sc.author.accountID, Visibility: string(domcontent.VisibilityPublic)}
}

// TestSignalReadsTheStatusOnce checks that the streams that show a post read it once for a signal
// (#4224): a change of the post makes as many round trips for many followers as for two, and a new
// post only those by which each follower's home decides whether it lists the entry.
func TestSignalReadsTheStatusOnce(t *testing.T) {
	t.Parallel()
	const small, large = 2, 10
	// The rows of the two branches of home, the lists with the author, and the facts of the viewer.
	const perHome = 8
	count := func(n int) (entry, changed int) {
		sc := newSignalScene(t, "sqlite", newDatabase(t, true), n)
		entry = streamQueries(sc.tracer, sc.traces, func() { sc.signal(t, sc.entry(), "update") })
		changed = streamQueries(sc.tracer, sc.traces, func() { sc.signal(t, sc.changed(), "status_update") })
		return entry, changed
	}
	entryFew, changedFew := count(small)
	entryMany, changedMany := count(large)
	t.Logf("a new post: %d queries for %d followers, %d for %d; a change: %d and %d", entryFew, small, entryMany, large, changedFew, changedMany)
	if changedMany > changedFew {
		t.Errorf("a change makes %d queries for %d streams, more than the %d for %d", changedMany, large, changedFew, small)
	}
	if per := (entryMany - entryFew) / (large - small); per > perHome {
		t.Errorf("a new post makes %d queries more for each follower, want at most the %d of the follower's home", per, perHome)
	}
}

// TestSignalLeavesConnectionsFree checks that a signal that reaches more streams than the pool has
// connections makes no acquisition wait: the streams take turns on a part of the pool (#4224).
func TestSignalLeavesConnectionsFree(t *testing.T) {
	t.Parallel()
	const connections = 4
	u, err := url.Parse(newPostgresDatabase(t))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("pool_max_conns", strconv.Itoa(connections))
	u.RawQuery = q.Encode()
	sc := newSignalScene(t, "postgres", u.String(), 3*connections)
	waits := func() float64 {
		t.Helper()
		if err := sc.meter.Collect(t.Context()); err != nil {
			t.Fatal(err)
		}
		read := sc.meter.Measurements(sysmetrics.DBConnectionWaits.Name, nil)
		return read[len(read)-1].Value // the total since the pool opened
	}
	// The pool opens the connections that the streams share on the first signal, and counts the wait
	// for each to open.
	sc.signal(t, sc.changed(), "status_update")
	before := waits()
	sc.signal(t, sc.entry(), "update")
	sc.signal(t, sc.changed(), "status_update")
	if got := waits() - before; got != 0 {
		t.Errorf("%v acquisitions waited for a connection, want none", got)
	}
}

// homeStreamQueries counts the database round trips that the user streams of n connected
// accounts make for one new post of an author whom two of them follow, from its signal until the
// two followers got it. Every query is one round trip (one call in pg_stat_statements).
func homeStreamQueries(t *testing.T, n int) int {
	t.Helper()
	tracer, meter := testkit.NewTracer(), testkit.NewMeter()
	cfg := loadConfig(t, map[string]string{"MY_DATABASE_URL": newDatabase(t, true), "MY_WEB_ORIGIN": webOrigin})
	app, err := platform.NewApp(t.Context(), cfg, platform.AppOptions{Logger: slog.New(slog.DiscardHandler), Tracer: tracer, Meter: meter})
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })
	e := &timelineAPI{app: app, h: app.Handler(), spec: apitest.Load(t)}
	author := e.user(t, "author")
	viewers := make([]timelineUser, n)
	for i := range viewers {
		viewers[i] = e.user(t, fmt.Sprintf("viewer%d", i))
		if i < 2 {
			e.follow(t, viewers[i], author)
		}
	}
	// The post is made before the streams open, and its signal published once they are.
	post := e.post(t, author, "hello", domcontent.VisibilityPublic, "en")

	srv := httptest.NewServer(e.h)
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	followers := make([]<-chan sseEvent, 2)
	traces := serverTraces(tracer, func() {
		for i, v := range viewers {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+clientapi.BasePath+"/streaming", nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+v.token)
			res, err := srv.Client().Do(req)
			if err != nil || res.StatusCode != http.StatusOK {
				t.Fatalf("GET /streaming: %v", err)
			}
			t.Cleanup(func() { _ = res.Body.Close() })
			events := readEvents(bufio.NewReader(res.Body))
			if i < 2 {
				followers[i] = events
			}
		}
	})
	if !testkit.Eventually(t, 5*time.Second, func() bool { return app.Streams.Len() >= n }) {
		t.Fatal("the streams did not subscribe")
	}
	signals := func() float64 { return meter.Sum("my.stream.signals", map[string]string{"my.stream.kind": "user"}) }
	handled := signals()
	return streamQueries(tracer, traces, func() {
		app.Streams.Publish(stream.Event{Kind: stream.KindHomeEntry, EntryID: post, AuthorAccountID: author.accountID})
		for _, events := range followers {
			select {
			case ev := <-events:
				if ev.name != "update" {
					t.Fatalf("event %q, want update", ev.name)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("a follower got no update")
			}
		}
		// The other streams handle the signal too, sending nothing.
		if !testkit.Eventually(t, 5*time.Second, func() bool { return signals() >= handled+float64(n) }) {
			t.Fatalf("%v of %d streams handled the signal", signals()-handled, n)
		}
	})
}

// TestHomeStreamQueries checks that a new post makes a number of round trips on the user streams
// that does not grow with the connected accounts that do not follow its author.
func TestHomeStreamQueries(t *testing.T) {
	t.Parallel()
	small, large := homeStreamQueries(t, 4), homeStreamQueries(t, 12)
	t.Logf("%d queries for 4 connected accounts (2 followers), %d for 12", small, large)
	if large > small {
		t.Errorf("%d queries for 12 connected accounts, more than the %d for 4", large, small)
	}
}
