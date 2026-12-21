// SPDX-License-Identifier: AGPL-3.0-only

package federation

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/domain/federation"
)

// xrdOf is the XRD that Misskey answers for alice@remote.example, with self as her actor.
func xrdOf(self string) string {
	return `<?xml version="1.0" encoding="UTF-8"?><XRD xmlns="http://docs.oasis-open.org/ns/xri/xrd-1.0">` +
		`<Subject>acct:alice@remote.example</Subject>` +
		`<Link rel="self" type="application/activity+json" href="` + self + `"/>` +
		`<Link rel="http://webfinger.net/rel/profile-page" type="text/html" href="https://remote.example/@alice"/>` +
		`<Link rel="http://ostatus.org/schema/1.0/subscribe" template="https://remote.example/authorize-follow?acct={uri}"/></XRD>`
}

// An answer is read whether it is a JRD or an XRD, whatever was asked for (a shared cache gives
// misskey.io's XRD to every client), and one that is neither says nothing of the handle.
func TestCheckHandleReadsJRDAndXRD(t *testing.T) {
	verified := appaccount.HandleCheck{Outcome: appaccount.HandleVerified, Username: "alice", Domain: "remote.example"}
	mismatch := appaccount.HandleCheck{Outcome: appaccount.HandleMismatch, Username: "alice", Domain: "remote.example"}
	for _, c := range []struct {
		name, contentType, body string
		want                    appaccount.HandleCheck
	}{
		{"JRD", "application/jrd+json", `{"subject":"acct:alice@remote.example","links":[{"rel":"self","type":"application/activity+json","href":"` + keyActorURI + `"}]}`, verified},
		{"XRD", "application/xrd+xml", xrdOf(keyActorURI), verified},
		{"XRD of another actor", "application/xrd+xml", xrdOf("https://remote.example/users/mallory"), mismatch},
		{"JRD without links", "application/jrd+json", `{}`, mismatch},
		{"HTML page", "text/html", "<!DOCTYPE html><html><body>Just a moment...</body></html>", appaccount.HandleCheck{}},
		{"cut XRD", "application/xrd+xml", xrdOf(keyActorURI)[:200], appaccount.HandleCheck{}},
		{"empty body", "application/jrd+json", "", appaccount.HandleCheck{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			n := newRedirectNet()
			n.handle("remote.example", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", c.contentType)
				_, _ = io.WriteString(w, c.body)
			})
			r := &RemoteActors{d: RemoteActorsDeps{Fetcher: testFetcher(t, n), HTTP: n, Logger: slog.New(slog.DiscardHandler)}}
			got := r.checkHandle(t.Context(), &federation.Actor{ID: keyActorURI, PreferredUsername: "alice"})
			if got != c.want {
				t.Errorf("checkHandle() = %+v, want %+v", got, c.want)
			}
		})
	}
}

// unreachableNet is redirectNet whose WebFinger requests fail as a lost connection does.
type unreachableNet struct{ *redirectNet }

func (n unreachableNet) Do(ctx context.Context, req *kernel.HTTPRequest) (*kernel.HTTPResponse, error) {
	if strings.Contains(req.URL, "/.well-known/webfinger") {
		return nil, errors.New("connection reset by peer")
	}
	return n.redirectNet.Do(ctx, req)
}

// A WebFinger request that gets no usable answer is logged with its host and the reason, since
// the handle check then records nothing; an answer that does not confirm the handle is not.
func TestCheckHandleLogsAnUnansweredWebFinger(t *testing.T) {
	for _, c := range []struct {
		name   string
		status int
		lost   bool
		reason string
	}{
		{"too many requests", http.StatusTooManyRequests, false, "answered 429"},
		{"lost connection", 0, true, "connection reset by peer"},
		{"not found", http.StatusNotFound, false, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			n := newRedirectNet()
			n.handle("remote.example", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(c.status) })
			var h kernel.HTTPClient = n
			if c.lost {
				h = unreachableNet{n}
			}
			var logs bytes.Buffer
			r := &RemoteActors{d: RemoteActorsDeps{Fetcher: testFetcher(t, n), HTTP: h, Logger: slog.New(slog.NewTextHandler(&logs, nil))}}
			r.checkHandle(t.Context(), &federation.Actor{ID: keyActorURI, PreferredUsername: "alice"})
			got := logs.String()
			if c.reason == "" {
				if got != "" {
					t.Errorf("logged %q for an answer", got)
				}
				return
			}
			for _, want := range []string{"WebFinger did not answer", "host=remote.example", c.reason} {
				if !strings.Contains(got, want) {
					t.Errorf("log %q lacks %q", got, want)
				}
			}
		})
	}
}

// handleAccounts is keyAccounts whose stored actor has a handle when handled is set.
type handleAccounts struct {
	keyAccounts
	handled bool
}

func (a *handleAccounts) FindByID(ctx context.Context, id string) (appaccount.Actor, error) {
	actor, err := a.keyAccounts.FindByID(ctx, id)
	if err == nil && a.handled {
		allocate(&actor.Handle)
	}
	return actor, err
}

// allocate points p at a zero value, whose type this layer may not name.
func allocate[T any](p **T) { *p = new(T) }

// An actor stored without a handle is fetched once more soon when WebFinger did not answer, and
// not when it answered or when the actor has a handle already.
func TestStoreRechecksAnUnansweredHandle(t *testing.T) {
	for _, c := range []struct {
		name    string
		status  int
		handled bool
		want    bool
	}{
		{"no answer", http.StatusServiceUnavailable, false, true},
		{"no answer, with a stored handle", http.StatusServiceUnavailable, true, false},
		{"not found", http.StatusNotFound, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			n := keyActorNet(t, func(*http.Request) {})
			actor := n.handlers["remote.example"]
			n.handle("remote.example", func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/.well-known/webfinger" {
					w.WriteHeader(c.status)
					return
				}
				actor(w, r)
			})
			jobs := &recordingJobs{}
			r := waitResolver(t, n, &handleAccounts{handled: c.handled}, jobs, waitLong, waitLong)
			if _, err := r.Refresh(t.Context(), keyActorURI); err != nil {
				t.Fatalf("Refresh() = %v", err)
			}
			var rechecks []time.Time
			for _, job := range jobs.refreshes() {
				if job.IdempotencyKey == "recheck_handle:remote-1" {
					rechecks = append(rechecks, job.RunAt)
				}
			}
			if got := len(rechecks) == 1; got != c.want || len(rechecks) > 1 {
				t.Fatalf("rechecks at %v, want one: %v", rechecks, c.want)
			}
			if c.want && !rechecks[0].Equal(fixedClock{}.Now().Add(HandleRecheckAfter)) {
				t.Errorf("recheck at %v, want HandleRecheckAfter from now", rechecks[0])
			}
		})
	}
}
