// SPDX-License-Identifier: AGPL-3.0-only

package content_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/queue"
)

// TestLinkCardOwnFailuresKeepTheDefaultAttempts checks that a job that fails on this server is
// still retried at the run that ends a remote failure, and spends the default number of attempts.
func TestLinkCardOwnFailuresKeepTheDefaultAttempts(t *testing.T) {
	t.Parallel()
	for name, fail := range map[string]func(e *robotsCardsEnv){
		"the store":    func(e *robotsCardsEnv) { e.kv.setGetErr(content.LinkCardRobotsNamespace, errors.New("store down")) },
		"the database": func(e *robotsCardsEnv) { e.repo.upsertErr = errors.New("database down") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newRobotsCardsEnv(t)
			e.page(robotsPage, "Page", "")
			fail(e)
			src := e.runUnreadable()
			if src.done != 0 || len(src.dead) != 1 || src.maxAttempt != queue.DefaultMaxAttempts {
				t.Errorf("done %d, dead %d, highest attempt %d; want one dead job after %d", src.done, len(src.dead), src.maxAttempt, queue.DefaultMaxAttempts)
			}
		})
	}
}

// TestLinkCardAttemptsAreOfTheJob checks that the attempts spent on a robots.txt count for the image
// too: at the last one an image that fails leaves the card without it, and the job done.
func TestLinkCardAttemptsAreOfTheJob(t *testing.T) {
	t.Parallel()
	const image = "https://images.example/a.png"
	e := newRobotsCardsEnv(t)
	e.page(robotsPage, "Page", image)
	e.web.pages[image] = robotsResponse{status: http.StatusBadGateway}
	e.web.pages[robotsFile] = robotsResponse{status: http.StatusServiceUnavailable}
	h, _, job := e.fetchJob()
	for n := 1; n < content.LinkCardFetchAttempts; n++ {
		job.Attempt = n
		r := h(t.Context(), job)
		if !r.IsRetry() || !r.IsRemote() {
			t.Fatalf("attempt %d = %+v, want a remote retry", n, r)
		}
		e.clock.Advance(r.After())
	}
	delete(e.web.pages, robotsFile)
	job.Attempt = content.LinkCardFetchAttempts
	if r := h(t.Context(), job); !r.IsDone() {
		t.Errorf("last attempt = %+v, want Done", r)
	}
	e.wantCard(robotsPage, "Page", "", false)
	if got := e.web.count(image); got != 1 {
		t.Errorf("the image was requested %d times, want once", got)
	}
}
