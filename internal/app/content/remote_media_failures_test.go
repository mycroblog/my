// SPDX-License-Identifier: AGPL-3.0-only

package content_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/kernel"
	domain "github.com/mycroblog/my/internal/domain/content"
)

// giveUpURL is the remote file of the tests of files given up.
const giveUpURL = "https://remote.example/a.png"

// answer is what the remote server of a giveUpEnv does with a request.
type answer func(ctx context.Context) (int, io.Reader, error)

func answerStatus(status int) answer {
	return func(context.Context) (int, io.Reader, error) { return status, bytes.NewReader(nil), nil }
}

func answerError(err error) answer {
	return func(context.Context) (int, io.Reader, error) { return 0, nil, err }
}

func answerFile(context.Context) (int, io.Reader, error) {
	return http.StatusOK, bytes.NewReader(pngData), nil
}

// giveUpEnv is a media proxy that keeps no copies, on a clock, a store, and a remote server whose
// answer a test changes. It is the HTTPClient of the proxy.
type giveUpEnv struct {
	t     *testing.T
	clock *robotsClock
	repo  proxyRepo
	proxy *content.MediaProxy

	mu     sync.Mutex
	answer answer
	hits   map[string]int
}

func newGiveUpEnv(t *testing.T, kv func(*robotsClock) kernel.KeyValueStore) *giveUpEnv {
	t.Helper()
	e := &giveUpEnv{
		t: t, clock: &robotsClock{now: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)},
		repo: proxyRepo{files: map[string]domain.RemoteMedia{}}, hits: map[string]int{},
	}
	e.add(pngID, giveUpURL)
	p, err := content.NewMediaProxy(content.ProxyDeps{
		Repository: e.repo, HTTP: e, Accounts: domains{ownerID: "remote.example"}, Policy: rejected{},
		Settings: func(context.Context) (content.ProxySettings, error) {
			return content.ProxySettings{Policy: content.RemoteMediaCacheNone, CacheTTL: time.Hour}, nil
		},
		Clock: e.clock, KV: kv(e.clock), Processor: stubPreview{}, Logger: slog.New(slog.DiscardHandler),
		Keys: [][]byte{bytes.Repeat([]byte("k"), 32)}, BaseURL: "https://social.example",
	})
	if err != nil {
		t.Fatal(err)
	}
	e.proxy = p
	return e
}

func memoryKV(c *robotsClock) kernel.KeyValueStore {
	return &robotsKV{clock: c, entries: map[string]robotsKVEntry{}}
}

func (e *giveUpEnv) Do(ctx context.Context, req *kernel.HTTPRequest) (*kernel.HTTPResponse, error) {
	e.mu.Lock()
	e.hits[req.URL]++
	answer := e.answer
	e.mu.Unlock()
	status, body, err := answer(ctx)
	if err != nil {
		return nil, err
	}
	return &kernel.HTTPResponse{StatusCode: status, Header: http.Header{}, URL: req.URL, Body: io.NopCloser(body)}, nil
}

func (e *giveUpEnv) add(id, remoteURL string) {
	e.repo.files[id] = domain.RemoteMedia{MediaID: id, OwnerAccountID: ownerID, RemoteURL: remoteURL, DeclaredMediaType: domain.MediaTypeImage}
}

func (e *giveUpEnv) set(a answer) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.answer = a
}

func (e *giveUpEnv) count(u string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.hits[u]
}

// read opens a variant of a file under ctx and reads it whole.
func (e *giveUpEnv) read(ctx context.Context, id string, variant content.ProxyVariant) error {
	u, err := url.Parse(e.proxy.URL(id, variant))
	if err != nil {
		return err
	}
	m, err := e.proxy.Open(ctx, id, string(variant), u.Query().Get("sig"))
	if err != nil {
		return err
	}
	defer func() { _ = m.Body.Close() }()
	_, err = io.Copy(io.Discard, m.Body)
	return err
}

// fetches opens the file n times while the remote server answers with a, and checks that every
// one sent a request and ended with want, nil for a file that is served.
func (e *giveUpEnv) fetches(n int, a answer, want error) {
	e.t.Helper()
	e.set(a)
	for i := range n {
		before := e.count(giveUpURL)
		err := e.read(e.t.Context(), pngID, content.ProxyFull)
		if !errors.Is(err, want) || e.count(giveUpURL) != before+1 {
			e.t.Fatalf("open %d of %d = %v with %d requests, want %v with one", i+1, n, err, e.count(giveUpURL)-before, want)
		}
	}
}

// wantGivenUp checks that a file is ErrProxyUpstream without a request, though its server is back.
func (e *giveUpEnv) wantGivenUp(when, id string, variant content.ProxyVariant) {
	e.t.Helper()
	e.set(answerFile)
	u := e.repo.files[id].RemoteURL
	before := e.count(u)
	if err := e.read(e.t.Context(), id, variant); !errors.Is(err, content.ErrProxyUpstream) || e.count(u) != before {
		e.t.Errorf("%s: Open(%s) = %v with %d requests, want ErrProxyUpstream with none", when, variant, err, e.count(u)-before)
	}
}

// TestMediaProxyGivesUpAFailingFile checks that after RemoteMediaFailureLimit fetches in a row that
// failed on the remote server, the proxy answers both variants without a request until
// RemoteMediaGiveUpTTL has passed, and then fetches again; another file is fetched all the while.
func TestMediaProxyGivesUpAFailingFile(t *testing.T) {
	t.Parallel()
	for name, a := range map[string]answer{
		"500":                  answerStatus(http.StatusInternalServerError),
		"523":                  answerStatus(523),
		"a connection failure": answerError(&url.Error{Op: "Get", URL: giveUpURL, Err: errors.New("connection refused")}),
		"a timeout":            answerError(&url.Error{Op: "Get", URL: giveUpURL, Err: context.DeadlineExceeded}),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newGiveUpEnv(t, memoryKV)
			e.fetches(content.RemoteMediaFailureLimit, a, content.ErrProxyUpstream)
			for _, v := range []content.ProxyVariant{content.ProxyFull, content.ProxySmall} {
				e.wantGivenUp("after the failures", pngID, v)
			}
			e.add(remoteMP, "https://remote.example/other.png")
			if err := e.read(t.Context(), remoteMP, content.ProxyFull); err != nil {
				t.Errorf("another file of the server = %v, want it served", err)
			}
			e.clock.Advance(content.RemoteMediaGiveUpTTL - time.Second)
			e.wantGivenUp("within the hour", pngID, content.ProxyFull)
			e.clock.Advance(time.Second)
			e.fetches(1, answerFile, nil)
		})
	}
}

// TestMediaProxyCountsFilesCutShort checks that a response whose body breaks off counts as a
// failure of the remote server, in a file that is relayed and in one read whole for a variant.
func TestMediaProxyCountsFilesCutShort(t *testing.T) {
	t.Parallel()
	for _, v := range []content.ProxyVariant{content.ProxyFull, content.ProxySmall} {
		t.Run(string(v), func(t *testing.T) {
			t.Parallel()
			e := newGiveUpEnv(t, memoryKV)
			e.set(func(context.Context) (int, io.Reader, error) {
				return http.StatusOK, io.MultiReader(bytes.NewReader(pngData[:50]), iotest{io.ErrUnexpectedEOF}), nil
			})
			for i := range content.RemoteMediaFailureLimit {
				if err := e.read(t.Context(), pngID, v); err == nil || e.count(giveUpURL) != i+1 {
					t.Fatalf("read %d = %v after %d requests, want an error after %d", i+1, err, e.count(giveUpURL), i+1)
				}
			}
			e.wantGivenUp("after the cut responses", pngID, v)
		})
	}
}

// TestMediaProxyKeepsTheFailuresOfAURL checks what the store holds: the count in decimal under the
// SHA-256 of the URL, which two files of one URL share.
func TestMediaProxyKeepsTheFailuresOfAURL(t *testing.T) {
	t.Parallel()
	var kv kernel.KeyValueStore
	e := newGiveUpEnv(t, func(c *robotsClock) kernel.KeyValueStore {
		kv = &robotsKV{clock: c, entries: map[string]robotsKVEntry{}}
		return kv
	})
	sum := sha256.Sum256([]byte(giveUpURL))
	key := hex.EncodeToString(sum[:])
	for _, want := range []string{"1", "2", "3"} {
		e.fetches(1, answerStatus(http.StatusBadGateway), content.ErrProxyUpstream)
		if got, err := kv.Get(t.Context(), content.RemoteMediaFailureNamespace, key); err != nil || string(got) != want {
			t.Errorf("the store holds %q, %v; want %s", got, err, want)
		}
	}
	e.add(remoteMP, giveUpURL)
	e.wantGivenUp("another file of the URL", remoteMP, content.ProxyFull)
}

// TestMediaProxyCountsFailuresInARow checks what lies between two failures: a file that was served
// clears the count, and a 404 neither counts nor clears.
func TestMediaProxyCountsFailuresInARow(t *testing.T) {
	t.Parallel()
	down, missing := answerStatus(http.StatusServiceUnavailable), answerStatus(http.StatusNotFound)
	const below = content.RemoteMediaFailureLimit - 1
	t.Run("a served file", func(t *testing.T) {
		t.Parallel()
		e := newGiveUpEnv(t, memoryKV)
		e.fetches(below, down, content.ErrProxyUpstream)
		e.fetches(1, answerFile, nil)
		e.fetches(content.RemoteMediaFailureLimit, down, content.ErrProxyUpstream)
		e.wantGivenUp("after the limit from the start", pngID, content.ProxyFull)
	})
	t.Run("a 404", func(t *testing.T) {
		t.Parallel()
		e := newGiveUpEnv(t, memoryKV)
		e.fetches(2*content.RemoteMediaFailureLimit, missing, content.ErrNotFound)
		e.fetches(below, down, content.ErrProxyUpstream)
		e.fetches(1, missing, content.ErrNotFound)
		e.fetches(1, down, content.ErrProxyUpstream)
		e.wantGivenUp("after the failures around a 404", pngID, content.ProxyFull)
	})
}

// TestMediaProxyForgetsOldFailures checks that the count below the limit is kept for
// RemoteMediaFailureTTL after the last failure, not after the first.
func TestMediaProxyForgetsOldFailures(t *testing.T) {
	t.Parallel()
	down := answerStatus(http.StatusServiceUnavailable)
	e := newGiveUpEnv(t, memoryKV)
	for range content.RemoteMediaFailureLimit {
		e.clock.Advance(content.RemoteMediaFailureTTL - time.Second)
		e.fetches(1, down, content.ErrProxyUpstream)
	}
	e.wantGivenUp("after failures less than a day apart", pngID, content.ProxyFull)

	e = newGiveUpEnv(t, memoryKV)
	e.fetches(content.RemoteMediaFailureLimit-1, down, content.ErrProxyUpstream)
	e.clock.Advance(content.RemoteMediaFailureTTL)
	e.fetches(content.RemoteMediaFailureLimit, down, content.ErrProxyUpstream)
	e.wantGivenUp("after the limit from the start", pngID, content.ProxyFull)
}

// TestMediaProxyIgnoresReadersWhoLeave checks that a request whose own context is cancelled, before
// the answer or in the middle of the file, does not count against the server.
func TestMediaProxyIgnoresReadersWhoLeave(t *testing.T) {
	t.Parallel()
	for name, leave := range map[string]func(cancel context.CancelFunc) answer{
		"before the answer": func(cancel context.CancelFunc) answer {
			return func(ctx context.Context) (int, io.Reader, error) {
				cancel()
				<-ctx.Done()
				return 0, nil, &url.Error{Op: "Get", URL: giveUpURL, Err: ctx.Err()}
			}
		},
		"in the middle of the file": func(cancel context.CancelFunc) answer {
			return func(ctx context.Context) (int, io.Reader, error) {
				return http.StatusOK, io.MultiReader(bytes.NewReader(pngData), leavingReader{ctx, cancel}), nil
			}
		},
	} {
		for _, v := range []content.ProxyVariant{content.ProxyFull, content.ProxySmall} {
			t.Run(name+", "+string(v), func(t *testing.T) {
				t.Parallel()
				e := newGiveUpEnv(t, memoryKV)
				for range content.RemoteMediaFailureLimit {
					ctx, cancel := context.WithCancel(t.Context())
					e.set(leave(cancel))
					if err := e.read(ctx, pngID, v); err == nil {
						t.Error("a request whose context ended was served")
					}
					cancel()
				}
				e.fetches(1, answerFile, nil)
			})
		}
	}
}

// leavingReader ends the context of its reader and fails as a body read under it does.
type leavingReader struct {
	ctx    context.Context
	cancel context.CancelFunc
}

func (r leavingReader) Read([]byte) (int, error) {
	r.cancel()
	<-r.ctx.Done()
	return 0, r.ctx.Err()
}

// TestMediaProxyCountsFailuresAtOnceAsOne checks that the readers of one page, whose requests fail
// together, do not give a file up by themselves.
func TestMediaProxyCountsFailuresAtOnceAsOne(t *testing.T) {
	t.Parallel()
	const readers = 2 * content.RemoteMediaFailureLimit
	down := answerStatus(http.StatusServiceUnavailable)
	e := newGiveUpEnv(t, memoryKV)
	var entered sync.WaitGroup
	entered.Add(readers)
	e.set(func(ctx context.Context) (int, io.Reader, error) {
		entered.Done()
		entered.Wait()
		return down(ctx)
	})
	errs := make(chan error, readers)
	for range readers {
		go func() { errs <- e.read(t.Context(), pngID, content.ProxyFull) }()
	}
	for range readers {
		if err := <-errs; !errors.Is(err, content.ErrProxyUpstream) {
			t.Errorf("Open = %v, want ErrProxyUpstream", err)
		}
	}
	e.fetches(content.RemoteMediaFailureLimit-1, down, content.ErrProxyUpstream)
	e.wantGivenUp("after the limit with those at once as one", pngID, content.ProxyFull)
}

var errStoreDown = errors.New("store down")

// downKV is a store that fails.
type downKV struct{}

func (downKV) Get(context.Context, string, string) ([]byte, error) { return nil, errStoreDown }
func (downKV) Set(context.Context, string, string, []byte, time.Duration) error {
	return errStoreDown
}
func (downKV) Delete(context.Context, string, string) error { return errStoreDown }
func (downKV) IncrBy(context.Context, string, string, int64, time.Duration) (int64, error) {
	return 0, errStoreDown
}

func (downKV) CompareAndSwap(context.Context, string, string, []byte, []byte, time.Duration) (bool, error) {
	return false, errStoreDown
}
func (downKV) DeleteExpired(context.Context, int) (int64, error) { return 0, errStoreDown }

// TestMediaProxyFetchesWithoutAStore checks that a proxy whose store fails, and one without a store,
// fetch every time and serve the file.
func TestMediaProxyFetchesWithoutAStore(t *testing.T) {
	t.Parallel()
	for name, kv := range map[string]func(*robotsClock) kernel.KeyValueStore{
		"a failing store": func(*robotsClock) kernel.KeyValueStore { return downKV{} },
		"no store":        func(*robotsClock) kernel.KeyValueStore { return nil },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newGiveUpEnv(t, kv)
			e.fetches(content.RemoteMediaFailureLimit+1, answerStatus(http.StatusServiceUnavailable), content.ErrProxyUpstream)
			e.fetches(1, answerFile, nil)
		})
	}
}
