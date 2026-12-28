// SPDX-License-Identifier: AGPL-3.0-only

package contenttest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"testing"
	"time"

	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/content"
	"github.com/mycroblog/my/pkg/testkit"
)

// remoteImageJobs are the jobs that fetch a remote image, with the runs that a remote failure gets.
var remoteImageJobs = map[string]int{
	appcontent.JobProbeRemoteImage:    appcontent.RemoteImageProbeAttempts,
	appcontent.JobPrefetchRemoteImage: appcontent.RemoteImagePrefetchAttempts,
}

// runJob runs the run number attempt of a job of remoteImageJobs through its registered handler.
func (p *prefetchEnv) runJob(t *testing.T, jobType, mediaID string, attempt int) queue.Result {
	t.Helper()
	h, _, ok := p.jobHandlers.Lookup(jobType)
	if !ok {
		t.Fatalf("no handler of %s", jobType)
	}
	payload, err := json.Marshal(map[string]string{"media_id": mediaID})
	if err != nil {
		t.Fatal(err)
	}
	j, err := queue.NewJob{Type: jobType, Payload: payload}.Build(p.ids.NewID(), p.clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	j.Attempt = attempt
	return h(t.Context(), j)
}

// failingProbes is a MediaRepository that cannot store what a probe read.
type failingProbes struct{ appcontent.MediaRepository }

func (failingProbes) SetRemoteMediaProbe(context.Context, uow.Tx, string, string, int, int) (bool, error) {
	return false, errors.New("testkit: the database is down")
}

// mediaEndsJobsOnlyOnRemoteFailures checks the runs of the probe, and of the prefetch that reads a
// blurhash: a remote failure is a remote retry until the last of its runs, which is Done, so that no
// job is dead; a failure of the database is retried at that run and later, by the default policy.
func mediaEndsJobsOnlyOnRemoteFailures(t *testing.T, e *mediaEnv) {
	p := newPrefetchEnv(t, e, nil)
	broken := *e
	broken.h.Media = failingProbes{e.h.Media}
	own := newPrefetchEnv(t, &broken, nil)
	for jobType, attempts := range remoteImageJobs {
		t.Run(jobType, func(t *testing.T) {
			_, policy, _ := p.jobHandlers.Lookup(jobType)
			if got := policy.Or(queue.RetryPolicy{MaxAttempts: queue.DefaultMaxAttempts}).MaxAttempts; got != queue.DefaultMaxAttempts {
				t.Errorf("MaxAttempts = %d, want the default %d", got, queue.DefaultMaxAttempts)
			}
			for _, u := range []string{probeDown, probeOffline, prefetchTimeout} {
				m := p.imageOf(t, p.ids.NewID(), u, "")
				for n := 1; n < attempts; n++ {
					if res := p.runJob(t, jobType, m.MediaID, n); !res.IsRetry() || !res.IsRemote() {
						t.Errorf("run %d of %s = %+v, want a remote retry", n, u, res)
					}
				}
				if res := p.runJob(t, jobType, m.MediaID, attempts); !res.IsDone() {
					t.Errorf("run %d of %s = %+v, want Done", attempts, u, res)
				}
			}
			m := own.imageOf(t, p.ids.NewID(), probePNG+"?"+jobType, "")
			for n := 1; n < queue.DefaultMaxAttempts; n++ {
				if res := own.runJob(t, jobType, m.MediaID, n); !res.IsRetry() || res.IsRemote() {
					t.Errorf("run %d with a failing database = %+v, want a retry that is not remote", n, res)
				}
			}
		})
	}
}

// mediaGivesUpFailingFiles checks that a reader, a prefetch, and a probe count the failures of one
// file together, and that each then fails with ErrProxyUpstream, and each job ends at its first run,
// without a request until RemoteMediaGiveUpTTL has passed.
func mediaGivesUpFailingFiles(t *testing.T, e *mediaEnv) {
	p := newPrefetchEnvWith(t, e, nil, testkit.NewKeyValueStore(e.clock))
	m := p.image(t, probePNG, "")
	uses := []struct {
		name string
		run  func() error
	}{
		{"Open(full)", func() error { _, _, err := serveRemote(t, p.proxy, m, appcontent.ProxyFull); return err }},
		{"PrefetchRemoteImage", func() error { return p.service.PrefetchRemoteImage(t.Context(), m.MediaID) }},
		{"ProbeRemoteImage", func() error { return p.service.ProbeRemoteImage(t.Context(), m.MediaID) }},
		{"Open(small)", func() error { _, _, err := serveRemote(t, p.proxy, m, appcontent.ProxySmall); return err }},
	}
	p.net.down.Store(true)
	for i := range appcontent.RemoteMediaFailureLimit {
		if err := uses[i].run(); !errors.Is(err, appcontent.ErrProxyUpstream) || p.net.count(m.RemoteURL) != i+1 {
			t.Fatalf("%s = %v after %d requests, want ErrProxyUpstream after %d", uses[i].name, err, p.net.count(m.RemoteURL), i+1)
		}
	}
	for _, u := range uses {
		if err := u.run(); !errors.Is(err, appcontent.ErrProxyUpstream) {
			t.Errorf("%s of a file given up = %v, want ErrProxyUpstream", u.name, err)
		}
	}
	for jobType := range remoteImageJobs {
		if res := p.runJob(t, jobType, m.MediaID, 1); !res.IsDone() {
			t.Errorf("%s of a file given up = %+v, want Done", jobType, res)
		}
	}
	if n := p.net.count(m.RemoteURL); n != appcontent.RemoteMediaFailureLimit {
		t.Errorf("%d requests, want none after the first %d", n, appcontent.RemoteMediaFailureLimit)
	}

	p.net.down.Store(false)
	p.clock.Advance(appcontent.RemoteMediaGiveUpTTL)
	if err := p.service.ProbeRemoteImage(t.Context(), m.MediaID); err != nil {
		t.Errorf("ProbeRemoteImage after the hour = %v", err)
	}
	if got, err := p.h.Media.FindRemoteMedia(t.Context(), m.MediaID); err != nil || got.Blurhash == "" || p.net.count(m.RemoteURL) != appcontent.RemoteMediaFailureLimit+1 {
		t.Errorf("after the hour = %+v, %v after %d requests; want the blurhash read by one more", got, err, p.net.count(m.RemoteURL))
	}
}

// mediaServesCopiesOfFilesGivenUp checks that a file given up is served from its copies, unexpired
// or expired and still served, without a request.
func mediaServesCopiesOfFilesGivenUp(t *testing.T, e *mediaEnv) {
	kv := testkit.NewKeyValueStore(e.clock)
	p := newPrefetchEnvWith(t, e, nil, kv)
	p.set(appcontent.RemoteMediaCacheAll, 24*time.Hour)
	m := p.image(t, probePNG, probeBlurred)
	if err := p.service.PrefetchRemoteImage(t.Context(), m.MediaID); err != nil {
		t.Fatalf("PrefetchRemoteImage: %v", err)
	}
	serve := func(when string, requests int, variants ...appcontent.ProxyVariant) {
		t.Helper()
		for _, v := range variants {
			if _, body, err := serveRemote(t, p.proxy, m, v); err != nil || len(body) == 0 {
				t.Errorf("%s: Open(%s) = %d bytes, %v; want the copy", when, v, len(body), err)
			}
		}
		p.flush(t, p.proxy)
		if n := p.net.count(m.RemoteURL); n != requests {
			t.Errorf("%s: %d requests in all, want %d", when, n, requests)
		}
	}
	giveUpFile(t, kv, m)
	serve("unexpired", 1, appcontent.ProxyFull, appcontent.ProxySmall)

	p.clock.Advance(24*time.Hour + time.Minute)
	p.net.down.Store(true)
	for range appcontent.RemoteMediaFailureLimit {
		if err := p.service.PrefetchRemoteImage(t.Context(), m.MediaID); !errors.Is(err, appcontent.ErrProxyUpstream) {
			t.Fatalf("PrefetchRemoteImage of a server that is down = %v", err)
		}
	}
	serve("expired", 1+appcontent.RemoteMediaFailureLimit, appcontent.ProxySmall)
}

// giveUpFile records the failures that give the file of m up, as another process does.
func giveUpFile(t *testing.T, kv *testkit.KeyValueStore, m content.RemoteMedia) {
	t.Helper()
	sum := sha256.Sum256([]byte(m.RemoteURL))
	value := []byte(strconv.Itoa(appcontent.RemoteMediaFailureLimit))
	if err := kv.Set(t.Context(), appcontent.RemoteMediaFailureNamespace, hex.EncodeToString(sum[:]), value, appcontent.RemoteMediaGiveUpTTL); err != nil {
		t.Fatal(err)
	}
}
