// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/account"
	domcontent "github.com/mycroblog/my/internal/domain/content"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/interface/clientapi/apitest"
	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit"
)

// stillsServer is a remote server of the media still tests: a PNG at /a.png, /declared.png, and
// /p.png, an SVG declared as a PNG at /svg.png, a 503 at /error.png, and bytes at /v.mp4 and
// /w.mp4; it counts the requests by path.
type stillsServer struct {
	*httptest.Server
	mu   sync.Mutex
	hits map[string]int
}

func newStillsServer(t *testing.T) *stillsServer {
	t.Helper()
	png := testkit.FixturePNG(4, 3, false)
	s := &stillsServer{hits: map[string]int{}}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.hits[r.URL.Path]++
		s.mu.Unlock()
		switch r.URL.Path {
		case "/a.png", "/declared.png", "/p.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png)
		case "/svg.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`))
		case "/error.png":
			w.WriteHeader(http.StatusServiceUnavailable)
		case "/v.mp4", "/w.mp4":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("not really a video"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *stillsServer) count(path string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.hits[path]
}

// stillsAPI is the client API on the real database, with the instance's job queue, the media
// proxy allowed to reach the local stillsServer, and a remote author on it.
type stillsAPI struct {
	app    *platform.App
	h      http.Handler
	spec   *apitest.Spec
	remote *stillsServer
	author string
}

func newStillsAPI(t *testing.T) *stillsAPI {
	t.Helper()
	cfg := loadConfig(t, map[string]string{
		"MY_DATABASE_URL": newDatabase(t, true), "MY_WEB_ORIGIN": webOrigin, "MY_PROFILE": "development", "MY_HTTP_ALLOW_PRIVATE_NETWORKS": "true",
	})
	app, err := platform.NewApp(t.Context(), cfg, platform.AppOptions{Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })
	e := &stillsAPI{app: app, h: app.Handler(), spec: apitest.Load(t), remote: newStillsServer(t)}
	u, err := url.Parse(e.remote.URL)
	if err != nil {
		t.Fatal(err)
	}
	actor := e.remote.URL + "/users/carol"
	err = app.UnitOfWork.Tx(t.Context(), func(tx uow.Tx) error {
		carol, err := app.Accounts.UpsertRemoteActor(t.Context(), tx, appaccount.RemoteActorInput{
			URI: actor, Domain: u.Hostname(), Type: "Person", PreferredUsername: "carol",
			InboxURL: actor + "/inbox", FollowersURL: actor + "/followers", Document: []byte(`{"id":"` + actor + `"}`),
			Handle: appaccount.HandleCheck{Outcome: account.HandleVerified, Username: "carol", Domain: u.Hostname()},
		})
		e.author = carol.ID
		return err
	})
	if err != nil {
		t.Fatalf("UpsertRemoteActor: %v", err)
	}
	return e
}

// ingest stores a public remote post of the author with attachments whose URLs are paths on
// the remote server, and returns its ID.
func (e *stillsAPI) ingest(t *testing.T, name string, attachments ...appcontent.RemoteAttachmentInput) string {
	t.Helper()
	for i := range attachments {
		attachments[i].URL = e.remote.URL + attachments[i].URL
		if attachments[i].PosterURL != "" {
			attachments[i].PosterURL = e.remote.URL + attachments[i].PosterURL
		}
	}
	u, _ := url.Parse(e.remote.URL)
	at := time.Now().UTC().Add(-time.Minute)
	var id string
	err := e.app.UnitOfWork.Tx(t.Context(), func(tx uow.Tx) error {
		p, err := e.app.Content.IngestRemoteStatus(t.Context(), tx, appcontent.RemoteStatusInput{
			URI: e.remote.URL + "/users/carol/statuses/" + name, URL: e.remote.URL + "/@carol/" + name,
			AuthorAccountID: e.author, AuthorDomain: u.Hostname(), Visibility: domcontent.VisibilityPublic,
			PublishedAt: at, RevisedAt: at, Bodies: []appcontent.RemoteBody{{Language: "und", HTML: "<p>" + name + "</p>"}},
			Attachments: attachments,
		})
		id = p.Status.ID
		return err
	})
	if err != nil {
		t.Fatalf("IngestRemoteStatus(%s): %v", name, err)
	}
	return id
}

// drain runs the jobs that are due.
func (e *stillsAPI) drain(t *testing.T) {
	t.Helper()
	if _, err := e.app.Runner.Drain(t.Context()); err != nil {
		t.Fatalf("Drain: %v", err)
	}
}

// status gets a status as a visitor and returns its attachments.
func (e *stillsAPI) status(t *testing.T, id string) []clientapi.MediaAttachment {
	t.Helper()
	res := e.spec.Serve(t, e.h, httptest.NewRequest(http.MethodGet, clientapi.BasePath+"/statuses/"+id, nil))
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET /statuses/%s = %d", id, res.StatusCode)
	}
	var st clientapi.Status
	if err := json.NewDecoder(res.Body).Decode(&st); err != nil {
		t.Fatal(err)
	}
	return st.MediaAttachments
}

func (e *stillsAPI) proxyPrefix() string {
	return "https://" + e.app.Config.Host + appcontent.ProxyPathPrefix
}

// TestClientAPIPresentsTheBlurhashOfRemoteImages checks the blurhash of remote images (#3829):
// an image received without one has the one the background job read, with the image's width
// and height; one received with a blurhash keeps it and is never fetched; a refused fetch and a
// 5xx leave the image without one and the post as it was.
func TestClientAPIPresentsTheBlurhashOfRemoteImages(t *testing.T) {
	t.Parallel()
	e := newStillsAPI(t)
	const declared = "LEHV6nWB2yk8pyo0adR*.7kCMdnj"
	id := e.ingest(t, "images",
		appcontent.RemoteAttachmentInput{Type: "Image", URL: "/a.png", ContentType: "image/png", Description: "a cat"},
		appcontent.RemoteAttachmentInput{Type: "Image", URL: "/declared.png", ContentType: "image/png", Blurhash: declared, Width: 640, Height: 480},
		appcontent.RemoteAttachmentInput{Type: "Image", URL: "/svg.png", ContentType: "image/png"},
		appcontent.RemoteAttachmentInput{Type: "Image", URL: "/error.png", ContentType: "image/png"},
	)
	before := e.status(t, id)
	if len(before) != 4 || before[0].Blurhash != nil {
		t.Fatalf("attachments before the job = %+v, want four, the first without a blurhash", before)
	}

	e.drain(t)
	got := e.status(t, id)
	if len(got) != 4 {
		t.Fatalf("attachments after the job = %+v, want the four", got)
	}
	read, kept, refused, failed := got[0], got[1], got[2], got[3]
	if read.Blurhash == nil || *read.Blurhash == "" || read.Meta.Width == nil || *read.Meta.Width != 4 || read.Meta.Height == nil || *read.Meta.Height != 3 {
		t.Errorf("image without a blurhash after the job = %+v, want a blurhash and 4 × 3", read)
	}
	if read.State != "ready" || read.Type != "image" || read.Url == nil || !strings.HasPrefix(*read.Url, e.proxyPrefix()) ||
		read.Description == nil || *read.Description != "a cat" {
		t.Errorf("probed image = %+v, want the proxied ready image with its alt text", read)
	}
	if kept.Blurhash == nil || *kept.Blurhash != declared || kept.Meta.Width == nil || *kept.Meta.Width != 640 {
		t.Errorf("image with a blurhash = %+v, want %q and 640 wide kept", kept, declared)
	}
	if n := e.remote.count("/declared.png"); n != 0 {
		t.Errorf("the image with a blurhash was fetched %d times, want never", n)
	}
	for _, m := range []clientapi.MediaAttachment{refused, failed} {
		if m.Blurhash != nil || m.Meta.Width != nil || m.State != "ready" || m.Url == nil || m.RemoteUrl == nil {
			t.Errorf("image of a failed fetch = %+v, want a ready proxied image without a blurhash or size", m)
		}
	}
	if e.remote.count("/svg.png") == 0 || e.remote.count("/error.png") == 0 {
		t.Errorf("fetches of the refused %d and failing %d images, want both tried", e.remote.count("/svg.png"), e.remote.count("/error.png"))
	}
}

// TestClientAPIPresentsThePostersOfRemoteVideos checks the still of a remote video (#3830): a
// video whose document declares an icon has a preview_url that the media proxy serves from the
// poster, and a video without one has none.
func TestClientAPIPresentsThePostersOfRemoteVideos(t *testing.T) {
	t.Parallel()
	e := newStillsAPI(t)
	id := e.ingest(t, "videos",
		appcontent.RemoteAttachmentInput{Type: "Document", URL: "/v.mp4", ContentType: "video/mp4", PosterURL: "/p.png", PosterContentType: "image/png"},
		appcontent.RemoteAttachmentInput{Type: "Document", URL: "/w.mp4", ContentType: "video/mp4"},
	)
	e.drain(t)
	got := e.status(t, id)
	if len(got) != 2 {
		t.Fatalf("attachments = %+v, want the two videos", got)
	}
	poster, plain := got[0], got[1]
	if poster.Type != "video" || poster.Url == nil || !strings.HasPrefix(*poster.Url, e.proxyPrefix()) {
		t.Errorf("video with a poster = %+v, want a proxied video", poster)
	}
	if poster.PreviewUrl == nil || !strings.HasPrefix(*poster.PreviewUrl, e.proxyPrefix()) || *poster.PreviewUrl == *poster.Url {
		t.Fatalf("preview_url of the video with a poster = %v, want a media proxy URL of the poster", poster.PreviewUrl)
	}
	if plain.Type != "video" || plain.PreviewUrl != nil {
		t.Errorf("video without a poster = %+v, want no preview_url", plain)
	}
	if n := e.remote.count("/p.png"); n != 0 {
		t.Errorf("the poster was fetched %d times before it was shown, want never", n)
	}

	u, err := url.Parse(*poster.PreviewUrl)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, u.RequestURI(), nil)
	req.Host = u.Host
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "image/") {
		t.Errorf("GET preview_url = %d %s, want the poster as an image", rec.Code, rec.Header().Get("Content-Type"))
	}
	if n := e.remote.count("/p.png"); n != 1 {
		t.Errorf("the proxy fetched the poster %d times, want 1", n)
	}
}
