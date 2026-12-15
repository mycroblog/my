// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appcontent "github.com/mycroblog/my/internal/app/content"
	appgraph "github.com/mycroblog/my/internal/app/graph"
	"github.com/mycroblog/my/internal/app/instance"
	"github.com/mycroblog/my/internal/app/kernel"
	appmoderation "github.com/mycroblog/my/internal/app/moderation"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/account"
	domcontent "github.com/mycroblog/my/internal/domain/content"
	domaininstance "github.com/mycroblog/my/internal/domain/instance"
	"github.com/mycroblog/my/internal/domain/moderation"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit"
)

const prefetchBlurhash = "LEHV6nWB2yk8pyo0adR*.7kCMdnj"

// imageWeb is a kernel.HTTPClient that answers a URL that ends in .png with a PNG, one that ends
// in down.png with a 503, and any other with a 404, counting the requests by URL.
type imageWeb struct {
	mu   sync.Mutex
	png  []byte
	hits map[string]int
}

func (w *imageWeb) Do(_ context.Context, req *kernel.HTTPRequest) (*kernel.HTTPResponse, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.hits[req.URL]++
	status, body := http.StatusNotFound, []byte(nil)
	switch {
	case strings.HasSuffix(req.URL, "down.png"):
		status = http.StatusServiceUnavailable
	case strings.HasSuffix(req.URL, ".png"):
		status, body = http.StatusOK, w.png
	}
	return &kernel.HTTPResponse{
		StatusCode: status, URL: req.URL, Header: http.Header{"Content-Type": {"image/png"}}, Body: io.NopCloser(bytes.NewReader(body)),
	}, nil
}

func (w *imageWeb) count(u string) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.hits[u]
}

// images returns the counts of the requests for images, by the name of the file.
func (w *imageWeb) images() map[string]int {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := map[string]int{}
	for u, n := range w.hits {
		if name, ok := strings.CutSuffix(u, ".png"); ok {
			out[name[strings.LastIndex(name, "/")+1:]] = n
		}
	}
	return out
}

// prefetchAPI is an App with the local users alice and bob, the remote accounts of remote.example,
// and the image server of imageWeb, on a clock that the test moves.
type prefetchAPI struct {
	*statusesClient
	web   *imageWeb
	clock *testkit.Clock
	meter *testkit.Meter
}

func newPrefetchAPI(t *testing.T, policy string) *prefetchAPI {
	t.Helper()
	e := &prefetchAPI{
		web:   &imageWeb{png: testkit.FixturePNG(4, 3, false), hits: map[string]int{}},
		clock: testkit.NewClock(time.Now()), meter: testkit.NewMeter(),
	}
	e.statusesClient = newStatusesClientWith(t, nil, platform.AppOptions{HTTPClient: e.web, Clock: e.clock, Meter: e.meter}, "alice", "bob")
	if _, err := e.app.Instance.SetSetting(t.Context(), instance.SetSettingInput{Key: domaininstance.SettingRemoteMediaPolicy, Value: policy}); err != nil {
		t.Fatal(err)
	}
	return e
}

// remote stores the remote account name, whose avatar and header are <name>-avatar.png and
// <name>-header.png, and returns its ID.
func (e *prefetchAPI) remote(t *testing.T, name string) string {
	t.Helper()
	actor := "https://remote.example/users/" + name
	var id string
	err := e.app.UnitOfWork.Tx(t.Context(), func(tx uow.Tx) error {
		a, err := e.app.Accounts.UpsertRemoteActor(t.Context(), tx, appaccount.RemoteActorInput{
			URI: actor, Domain: "remote.example", Type: "Person", PreferredUsername: name,
			InboxURL: actor + "/inbox", FollowersURL: actor + "/followers", Document: []byte(`{"id":"` + actor + `"}`),
			AvatarURL: "https://remote.example/files/" + name + "-avatar.png", HeaderURL: "https://remote.example/files/" + name + "-header.png",
			Handle: appaccount.HandleCheck{Outcome: account.HandleVerified, Username: name, Domain: "remote.example"},
		})
		id = a.ID
		return err
	})
	if err != nil {
		t.Fatalf("UpsertRemoteActor(%s): %v", name, err)
	}
	return id
}

// follow makes the local user follow the remote account followee, which accepts.
func (e *prefetchAPI) follow(t *testing.T, user, followee string) {
	t.Helper()
	if _, err := e.app.Graph.Follow(t.Context(), e.ids[user], followee); err != nil {
		t.Fatalf("Follow: %v", err)
	}
	if err := e.app.Graph.AcceptRemote(t.Context(), appgraph.RemoteResponse{
		FollowURI: "https://remote.example/unknown", FolloweeID: followee, FollowerID: e.ids[user], ActivityURI: "https://remote.example/accepts/" + user + followee,
	}); err != nil {
		t.Fatalf("AcceptRemote: %v", err)
	}
}

// note is a public post of the remote account author with the attachments.
func (e *prefetchAPI) note(author, name string, attachments ...appcontent.RemoteAttachmentInput) appcontent.RemoteStatusInput {
	at := e.clock.Now().Add(-time.Minute)
	return appcontent.RemoteStatusInput{
		URI: "https://remote.example/statuses/" + name, AuthorAccountID: author, AuthorDomain: "remote.example", Visibility: domcontent.VisibilityPublic,
		PublishedAt: at, RevisedAt: at, Bodies: []appcontent.RemoteBody{{Language: "und", HTML: "<p>" + name + "</p>"}}, Attachments: attachments,
	}
}

// receive stores a remote post, checks that its transaction sent no request, and returns its ID.
func (e *prefetchAPI) receive(t *testing.T, in appcontent.RemoteStatusInput) string {
	t.Helper()
	before := e.web.images()
	var id string
	err := e.app.UnitOfWork.Tx(t.Context(), func(tx uow.Tx) error {
		p, err := e.app.Content.IngestRemoteStatus(t.Context(), tx, in)
		id = p.Status.ID
		return err
	})
	if err != nil {
		t.Fatalf("IngestRemoteStatus(%s): %v", in.URI, err)
	}
	if after := e.web.images(); !maps.Equal(before, after) {
		t.Errorf("storing %s fetched images: %v, then %v", in.URI, before, after)
	}
	return id
}

// image is an attachment image /files/<name>.png with a declared blurhash; bareImage has none.
func image(name string) appcontent.RemoteAttachmentInput {
	a := bareImage(name)
	a.Blurhash = prefetchBlurhash
	return a
}

func bareImage(name string) appcontent.RemoteAttachmentInput {
	return appcontent.RemoteAttachmentInput{Type: "Image", URL: "https://remote.example/files/" + name + ".png", ContentType: "image/png"}
}

func (e *prefetchAPI) drain(t *testing.T) {
	t.Helper()
	if _, err := e.app.Runner.Drain(t.Context()); err != nil {
		t.Fatalf("Drain: %v", err)
	}
}

// pending returns the pending jobs of jobType by the media file they are about.
func (e *prefetchAPI) pending(t *testing.T, jobType string) map[string]queue.PendingJob {
	t.Helper()
	jobs, err := e.app.JobInspector.ListJobs(t.Context(), e.clock.Now(), queue.JobFilter{Type: jobType}, queue.JobPosition{}, 100)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]queue.PendingJob{}
	for _, j := range jobs {
		var p struct {
			MediaID string `json:"media_id"`
		}
		if err := json.Unmarshal(j.Payload, &p); err != nil || p.MediaID == "" {
			t.Fatalf("payload of %s = %s, %v", jobType, j.Payload, err)
		}
		if _, ok := out[p.MediaID]; ok {
			t.Errorf("two jobs %s of the media file %s", jobType, p.MediaID)
		}
		if j.IdempotencyKey != jobType+":"+p.MediaID || j.OrderingKey != "media.remote_image:"+p.MediaID {
			t.Errorf("keys of %s = %q, %q; want those of its media file %s", jobType, j.IdempotencyKey, j.OrderingKey, p.MediaID)
		}
		out[p.MediaID] = j
	}
	return out
}

// getSmall requests the small variant of a remote media file as a client does.
func (e *prefetchAPI) getSmall(t *testing.T, mediaID string) {
	t.Helper()
	u, err := url.Parse(e.app.MediaProxy.URL(mediaID, appcontent.ProxySmall))
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, u.RequestURI(), nil)
	req.Host = u.Host
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/webp" {
		t.Errorf("GET %s = %d %s, want a WebP", u.Path, rec.Code, rec.Header().Get("Content-Type"))
	}
}

func (e *prefetchAPI) avatarOf(t *testing.T, accountID string) string {
	t.Helper()
	var id string
	err := e.app.UnitOfWork.Tx(t.Context(), func(tx uow.Tx) (err error) {
		id, err = e.app.Accounts.AvatarMediaIDTx(t.Context(), tx, accountID)
		return err
	})
	if err != nil || id == "" {
		t.Fatalf("AvatarMediaIDTx = %q, %v", id, err)
	}
	return id
}

// mediaOf returns the IDs of the media files of a post, then that of its last video's poster.
func (e *prefetchAPI) mediaOf(t *testing.T, statusID string) (files []string, poster string) {
	t.Helper()
	var st clientapi.Status
	if res := e.do("alice", http.MethodGet, "/statuses/"+statusID, nil, &st); res.StatusCode != http.StatusOK {
		t.Fatalf("GET status = %d", res.StatusCode)
	}
	for _, m := range st.MediaAttachments {
		files = append(files, m.Id)
		if m.Type == "video" && m.PreviewUrl != nil {
			_, path, _ := strings.Cut(*m.PreviewUrl, appcontent.ProxyPathPrefix)
			poster, _, _ = strings.Cut(path, "/")
		}
	}
	return files, poster
}

// TestRemoteImagePrefetchUnderEachPolicy receives a post of a followed account and counts what its
// server is asked for, by remote_media_policy: ahead of any request, then for the first request of
// each image's small variant, which the copies answer.
func TestRemoteImagePrefetchUnderEachPolicy(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		policy                     string
		ahead, afterRequests       map[string]int
		avatar, declared, unhashed string // the job of each, "" for none
	}{
		{
			policy: "none", unhashed: appcontent.JobProbeRemoteImage,
			ahead:         map[string]int{"bare": 1},
			afterRequests: map[string]int{"bare": 2, "declared": 1, "poster": 1, "carol-avatar": 1},
		},
		{
			policy: "avatars", avatar: appcontent.JobPrefetchRemoteImage, unhashed: appcontent.JobProbeRemoteImage,
			ahead:         map[string]int{"bare": 1, "carol-avatar": 1},
			afterRequests: map[string]int{"bare": 2, "declared": 1, "poster": 1, "carol-avatar": 1},
		},
		{
			policy: "all", avatar: appcontent.JobPrefetchRemoteImage, declared: appcontent.JobPrefetchRemoteImage, unhashed: appcontent.JobPrefetchRemoteImage,
			ahead:         map[string]int{"bare": 1, "declared": 1, "poster": 1, "carol-avatar": 1},
			afterRequests: map[string]int{"bare": 1, "declared": 1, "poster": 1, "carol-avatar": 1},
		},
	} {
		t.Run(tc.policy, func(t *testing.T) {
			t.Parallel()
			e := newPrefetchAPI(t, tc.policy)
			carol := e.remote(t, "carol")
			e.follow(t, "alice", carol)
			in := e.note(carol, "images", image("declared"), bareImage("bare"), appcontent.RemoteAttachmentInput{
				Type: "Video", URL: "https://remote.example/files/v.mp4", ContentType: "video/mp4",
				PosterURL: "https://remote.example/files/poster.png", PosterContentType: "image/png",
			})
			in.Emojis = []appcontent.RemoteEmojiInput{{URI: "https://remote.example/emojis/1", Shortcode: "cat", ImageURL: "https://remote.example/files/emoji.png"}}
			id := e.receive(t, in)
			files, poster := e.mediaOf(t, id)
			if len(files) != 3 || poster == "" {
				t.Fatalf("media of the post = %v, poster %q; want three and a poster", files, poster)
			}
			avatar := e.avatarOf(t, carol)

			prefetches, probes := e.pending(t, appcontent.JobPrefetchRemoteImage), e.pending(t, appcontent.JobProbeRemoteImage)
			for mediaID, want := range map[string]string{avatar: tc.avatar, files[0]: tc.declared, poster: tc.declared, files[1]: tc.unhashed, files[2]: ""} {
				_, prefetched := prefetches[mediaID]
				_, probed := probes[mediaID]
				if prefetched != (want == appcontent.JobPrefetchRemoteImage) || probed != (want == appcontent.JobProbeRemoteImage) {
					t.Errorf("media file %s: prefetched %v, probed %v; want only the job %q", mediaID, prefetched, probed, want)
				}
			}

			e.drain(t)
			if got := e.web.images(); !maps.Equal(got, tc.ahead) {
				t.Errorf("fetched ahead %v, want %v", got, tc.ahead)
			}
			for _, mediaID := range []string{avatar, files[0], files[1], poster} {
				e.getSmall(t, mediaID)
			}
			if got := e.web.images(); !maps.Equal(got, tc.afterRequests) {
				t.Errorf("fetched after the first requests %v, want %v", got, tc.afterRequests)
			}
		})
	}
}

// TestRemoteImagePrefetchSparesRejectedDomains checks that nothing is fetched from a domain whose
// media are rejected, not even for a blurhash.
func TestRemoteImagePrefetchSparesRejectedDomains(t *testing.T) {
	t.Parallel()
	e := newPrefetchAPI(t, "all")
	carol := e.remote(t, "carol")
	e.follow(t, "alice", carol)
	if _, err := e.app.Moderation.IssueDomainAction(t.Context(), appmoderation.DomainActionInput{Domain: "remote.example", Kind: moderation.DomainRejectMedia}); err != nil {
		t.Fatal(err)
	}
	e.receive(t, e.note(carol, "rejected", image("declared"), bareImage("bare")))
	e.drain(t)
	if got := e.web.images(); len(got) != 0 {
		t.Errorf("fetched %v from a domain whose media are rejected, want nothing", got)
	}
}

// TestRemoteImagePrefetchFollowsWhatReachesLocalAccounts checks which posts are prefetched under
// the policy all: those that reach a home timeline or that a notification is about, when they
// are received or later, each image once; and not those that only a relay brings.
func TestRemoteImagePrefetchFollowsWhatReachesLocalAccounts(t *testing.T) {
	t.Parallel()
	e := newPrefetchAPI(t, "all")
	ctx := t.Context()
	carol, dave, stranger := e.remote(t, "carol"), e.remote(t, "dave"), e.remote(t, "stranger")
	e.follow(t, "alice", carol)
	e.follow(t, "alice", dave)
	fetched := func(t *testing.T, when, name string, want int) {
		t.Helper()
		e.drain(t)
		if n := e.web.count("https://remote.example/files/" + name + ".png"); n != want {
			t.Errorf("%s: %s.png fetched %d times, want %d", when, name, n, want)
		}
	}

	t.Run("relayed", func(t *testing.T) {
		e.receive(t, e.note(stranger, "relayed", image("relayed"), bareImage("relayed-bare")))
		fetched(t, "a post that reaches nobody", "relayed", 0)
		fetched(t, "a post that reaches nobody, without a blurhash", "relayed-bare", 1)
		fetched(t, "its author's avatar", "stranger-avatar", 0)
	})
	t.Run("mention", func(t *testing.T) {
		in := e.note(stranger, "mention", image("mention"))
		in.MentionedAccountIDs = []string{e.ids["alice"]}
		e.receive(t, in)
		fetched(t, "a post that mentions alice", "mention", 1)
		fetched(t, "its author's avatar", "stranger-avatar", 1)
	})
	t.Run("edit", func(t *testing.T) {
		in := e.note(carol, "edit", image("edit-first"))
		e.receive(t, in)
		fetched(t, "before the edit", "edit-first", 1)
		in.RevisedAt = in.RevisedAt.Add(time.Second)
		in.Attachments = []appcontent.RemoteAttachmentInput{image("edit-first"), image("edit-second")}
		if err := e.app.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
			_, err := e.app.Content.ReviseRemoteStatus(ctx, tx, in)
			return err
		}); err != nil {
			t.Fatalf("ReviseRemoteStatus: %v", err)
		}
		if n := len(e.pending(t, appcontent.JobPrefetchRemoteImage)); n != 1 {
			t.Errorf("the edit enqueued %d prefetches, want one: the kept image has an unexpired copy", n)
		}
		fetched(t, "after the edit", "edit-second", 1)
		fetched(t, "after the edit", "edit-first", 1)
	})
	t.Run("boost", func(t *testing.T) {
		id := e.receive(t, e.note(stranger, "boosted", image("boosted")))
		fetched(t, "before the boost", "boosted", 0)
		if _, err := e.app.Interactions.RecordRemoteBoost(ctx, appcontent.RemoteBoostInput{
			URI: "https://remote.example/boosts/1", BoosterAccountID: carol, StatusID: id, Visibility: domcontent.VisibilityPublic,
		}); err != nil {
			t.Fatalf("RecordRemoteBoost: %v", err)
		}
		fetched(t, "after a followed account's boost", "boosted", 1)
	})
	t.Run("parent", func(t *testing.T) {
		parent := e.note(dave, "late-parent")
		reply := e.note(carol, "early-reply", image("early-reply"))
		reply.InReplyToURI = parent.URI
		e.receive(t, reply)
		fetched(t, "a reply to a post not stored", "early-reply", 0)
		e.receive(t, parent)
		fetched(t, "after the arrival of the parent", "early-reply", 1)
	})
	t.Run("held reply", func(t *testing.T) {
		st := e.post("alice", map[string]any{"text": "ask me first", "visibility": "public"})
		policy := map[string]any{"reply": map[string]any{"automatic": "nobody", "manual": "everyone"}}
		if res := e.do("alice", http.MethodPut, "/statuses/"+st.Id+"/interaction_policy", policy, nil); res.StatusCode != http.StatusOK {
			t.Fatalf("PUT interaction_policy = %d", res.StatusCode)
		}
		for _, tc := range []struct {
			name, author string
			mentions     []string
		}{
			{"held-followed", carol, nil},
			{"held-mention", stranger, []string{e.ids["alice"]}},
		} {
			in := e.note(tc.author, tc.name, image(tc.name))
			in.InReplyToURI, in.MentionedAccountIDs = st.Uri, tc.mentions
			e.receive(t, in)
			fetched(t, "a held reply", tc.name, 0)
			var page clientapi.InteractionRequestPage
			if res := e.do("alice", http.MethodGet, "/interaction_requests", nil, &page); res.StatusCode != http.StatusOK || len(page.Items) != 1 {
				t.Fatalf("GET interaction_requests = %d %+v, want the held reply", res.StatusCode, page.Items)
			}
			if res := e.do("alice", http.MethodPost, "/interaction_requests/"+page.Items[0].Id+"/accept", nil, nil); res.StatusCode != http.StatusOK {
				t.Fatalf("POST accept = %d", res.StatusCode)
			}
			fetched(t, "after its release", tc.name, 1)
		}
	})
	t.Run("quote", func(t *testing.T) {
		st := e.post("alice", map[string]any{"text": "quote me", "visibility": "public"})
		in := e.note(stranger, "quote", image("quote"))
		in.Quote = &appcontent.RemoteQuoteInput{URI: st.Uri, Form: domcontent.QuoteFormFEP044f}
		id := e.receive(t, in)
		fetched(t, "a quote not approved", "quote", 0)
		if ok, err := e.app.Content.AcceptQuote(ctx, id, "https://example.test/quote_authorizations/1"); err != nil || !ok {
			t.Fatalf("AcceptQuote = %v, %v; want it approved", ok, err)
		}
		fetched(t, "after the approval, which notifies alice", "quote", 1)
	})
}

// TestRemoteImagePrefetchOfAServerThatIsDown checks that a post whose image cannot be had is
// stored and shown as any other, that its server is asked RemoteImagePrefetchAttempts times and
// no more, without a dead job, that the jobs of other posts go on, and that the job metrics tell the
// runs by type and outcome.
func TestRemoteImagePrefetchOfAServerThatIsDown(t *testing.T) {
	t.Parallel()
	e := newPrefetchAPI(t, "all")
	carol := e.remote(t, "carol")
	e.follow(t, "alice", carol)
	down := e.receive(t, e.note(carol, "down", image("down")))
	if files, _ := e.mediaOf(t, down); len(files) != 1 {
		t.Errorf("the post of a server that is down has the media %v, want its image", files)
	}
	e.receive(t, e.note(carol, "up", image("up")))
	e.drain(t)
	if got := e.web.images(); got["down"] != 1 || got["up"] != 1 {
		t.Errorf("the first runs fetched %v, want each image once", got)
	}
	runs := func(outcome string) int {
		match := map[string]string{"my.job.type": appcontent.JobPrefetchRemoteImage}
		if outcome != "" {
			match["my.outcome"] = outcome
		}
		return len(e.meter.Measurements("my.job.duration", match))
	}
	// The avatar and the image of the server that is up succeeded; the other image did not.
	if all, ok := runs(""), runs("success"); all != 3 || ok != 2 {
		t.Errorf("my.job.duration of the prefetches: %d runs, %d of success; want 3 and 2", all, ok)
	}

	for range appcontent.RemoteImagePrefetchAttempts + 2 {
		e.clock.Advance(time.Hour)
		e.drain(t)
	}
	if n := e.web.count("https://remote.example/files/down.png"); n != appcontent.RemoteImagePrefetchAttempts {
		t.Errorf("the server that is down was asked %d times, want %d", n, appcontent.RemoteImagePrefetchAttempts)
	}
	if jobs := e.pending(t, appcontent.JobPrefetchRemoteImage); len(jobs) != 0 {
		t.Errorf("prefetches still pending: %v", jobs)
	}
	dead, err := e.app.DeadJobs.ListDeadJobs(t.Context(), appcontent.JobPrefetchRemoteImage, queue.DeadJobPosition{}, 10)
	if err != nil || len(dead) != 0 {
		t.Errorf("dead prefetches = %+v, %v; want none", dead, err)
	}
	if err := e.meter.Err(); err != nil {
		t.Error(err)
	}
}
