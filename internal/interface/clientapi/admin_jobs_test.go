// SPDX-License-Identifier: AGPL-3.0-only

package clientapi_test

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/interface/clientapi"
)

// The deletes of dead jobs (ADR-0004 §8).

func idsOfDeadJobs(f *fakeDeadJobs) []string {
	ids := []string{}
	for _, d := range f.dead {
		ids = append(ids, d.ID)
	}
	return ids
}

func TestDeleteDeadJob(t *testing.T) {
	e, _, dead, inspector := newAdminEnvWithQueue(t)
	res := e.admin(t, http.MethodDelete, "/admin/jobs/"+deadJobB, "admin", nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete = %d, want 204", res.StatusCode)
	}
	// Gone, pending (running, retrying, queued), unknown and malformed IDs are the same 404.
	for _, id := range []string{deadJobB, jobOne, jobTwo, jobThree, "01890a5d-ac96-774b-bcce-b302099a9999", "not-an-id"} {
		res := e.admin(t, http.MethodDelete, "/admin/jobs/"+id, "admin", nil)
		if p := decodeProblem(t, res); res.StatusCode != http.StatusNotFound || p.Type != clientapi.ProblemTypeBlank {
			t.Errorf("delete %s = %d %+v, want 404", id, res.StatusCode, p)
		}
	}
	if got := idsOfDeadJobs(dead); !slices.Equal(got, []string{deadJobC, deadJobA}) || len(dead.enqueued) != 0 || len(inspector.jobs) != 3 {
		t.Errorf("dead = %v, enqueued = %v, pending = %d; want only %s gone", got, dead.enqueued, len(inspector.jobs), deadJobB)
	}
}

func TestClearDeadJobs(t *testing.T) {
	const deadJobLater = "01890a5d-ac96-774b-bcce-b302099a6004"
	for _, tc := range []struct {
		name, query string
		deleted     int64
		before      time.Time
		left        []string
	}{
		{"every type", "", 3, adminNow, []string{deadJobLater}},
		{"one type", "&type=federation.deliver", 2, adminNow, []string{deadJobLater, deadJobA}},
		{"a type without dead jobs", "&type=mail.send", 0, adminNow, []string{deadJobLater, deadJobC, deadJobB, deadJobA}},
		// C and B failed a minute before now, A a second earlier: the time is exclusive.
		{"before a time", "&failed_before=" + adminNow.Add(-time.Minute).Format(time.RFC3339), 1, adminNow.Add(-time.Minute), []string{deadJobLater, deadJobC, deadJobB}},
		{"before a time to come", "&failed_before=" + adminNow.Add(time.Hour).Format(time.RFC3339), 3, adminNow, []string{deadJobLater}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _, dead, inspector := newAdminEnvWithQueue(t)
			// A job that failed when the clear was asked for stays.
			dead.dead = slices.Insert(dead.dead, 0, queue.DeadJob{ID: deadJobLater, Type: "federation.deliver", FailedAt: adminNow})
			res := e.admin(t, http.MethodDelete, "/admin/jobs?state=dead"+tc.query, "admin", nil)
			if res.StatusCode != http.StatusOK || res.Header.Get("Cache-Control") != "no-store" {
				t.Fatalf("clear = %d, Cache-Control = %q", res.StatusCode, res.Header.Get("Cache-Control"))
			}
			got := decodeJSON[clientapi.AdminJobsCleared](t, res)
			if got.Deleted != tc.deleted || got.More || !got.FailedBefore.Equal(tc.before) {
				t.Errorf("cleared = %+v, want %d before %v and no more", got, tc.deleted, tc.before)
			}
			if left := idsOfDeadJobs(dead); !slices.Equal(left, tc.left) || len(dead.enqueued) != 0 || len(inspector.jobs) != 3 {
				t.Errorf("dead = %v, enqueued = %v, pending = %d; want %v dead, none enqueued, 3 pending", left, dead.enqueued, len(inspector.jobs), tc.left)
			}
		})
	}
}

// A clear of more jobs than one request removes goes on with the failed_before of the answer.
func TestClearDeadJobsInSeveralRequests(t *testing.T) {
	e, _, dead := newAdminEnv(t)
	dead.dead = nil
	for i := range queue.DeadJobClearLimit + 5 {
		dead.dead = append(dead.dead, queue.DeadJob{
			ID: fmt.Sprintf("01890a5d-ac96-774b-bcce-%012d", i), Type: "federation.deliver", FailedAt: adminNow.Add(-time.Duration(i+1) * time.Second),
		})
	}
	first := decodeJSON[clientapi.AdminJobsCleared](t, e.admin(t, http.MethodDelete, "/admin/jobs?state=dead", "admin", nil))
	if first.Deleted != queue.DeadJobClearLimit || !first.More || len(dead.dead) != 5 || !first.FailedBefore.Equal(adminNow) {
		t.Fatalf("first request = %+v with %d left, want the limit of %d, more, and 5 left", first, len(dead.dead), queue.DeadJobClearLimit)
	}
	next := "/admin/jobs?state=dead&failed_before=" + url.QueryEscape(first.FailedBefore.Format(time.RFC3339Nano))
	rest := decodeJSON[clientapi.AdminJobsCleared](t, e.admin(t, http.MethodDelete, next, "admin", nil))
	if rest.Deleted != 5 || rest.More || len(dead.dead) != 0 || !rest.FailedBefore.Equal(first.FailedBefore) {
		t.Errorf("second request = %+v with %d left, want the last 5", rest, len(dead.dead))
	}
}

func TestDeadJobDeletesRefuse(t *testing.T) {
	e, _, dead := newAdminEnv(t)
	// Only dead jobs can be cleared, and the request must say so.
	for _, query := range []string{"", "?state=queued", "?state=running", "?state=retrying", "?type=federation.deliver", "?state=dead&failed_before=yesterday"} {
		res := e.admin(t, http.MethodDelete, "/admin/jobs"+query, "admin", nil)
		if res.StatusCode != http.StatusBadRequest {
			t.Errorf("clear with %q = %d, want 400", query, res.StatusCode)
		}
	}
	for _, path := range []string{"/admin/jobs/" + deadJobA, "/admin/jobs?state=dead"} {
		for token, want := range map[string]string{
			"admin-read": clientapi.ProblemTypeInsufficientScope,
			"write":      clientapi.ProblemTypeInsufficientScope,
			"bob-admin":  clientapi.ProblemTypeMissingPermission,
		} {
			res := e.admin(t, http.MethodDelete, path, token, nil)
			if p := decodeProblem(t, res); res.StatusCode != http.StatusForbidden || p.Type != want {
				t.Errorf("DELETE %s with %s = %d %+v, want 403 %s", path, token, res.StatusCode, p, want)
			}
		}
	}
	if len(dead.dead) != 3 {
		t.Errorf("%d dead jobs left, want all 3 after refused requests", len(dead.dead))
	}
}
