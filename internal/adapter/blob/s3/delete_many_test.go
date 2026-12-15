// SPDX-License-Identifier: AGPL-3.0-only

package s3_test

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/retry"

	blobs3 "github.com/mycroblog/my/internal/adapter/blob/s3"
	"github.com/mycroblog/my/internal/app/blob"
)

const deletePrefix = "tenant-a/"

// newDeleteStore returns a Store under deletePrefix on a fake that holds an object for each of n
// keys and one more, "kept", with the keys. The client retries as it does by default, but at once.
func newDeleteStore(t *testing.T, n int) (*blobs3.Store, *fakeS3, *httptest.Server, []string) {
	t.Helper()
	fake, srv := newFakeS3(t, "bucket")
	cfg := awsConfig("", "key", "secret")
	cfg.Retryer = func() aws.Retryer {
		return retry.NewStandard(func(o *retry.StandardOptions) {
			o.Backoff = retry.BackoffDelayerFunc(func(int, error) (time.Duration, error) { return 0, nil })
		})
	}
	s, err := blobs3.New(cfg, blobs3.Options{
		Bucket: "bucket", Endpoint: srv.URL, PathStyle: true, BaseURL: "https://example.com", Prefix: deletePrefix,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	keys := make([]string, n)
	for i := range keys {
		keys[i] = fmt.Sprintf("remote/%05d", i)
	}
	fake.store(objectNames(append(slices.Clone(keys), "kept")...)...)
	return s, fake, srv, keys
}

func objectNames(keys ...string) []string {
	names := make([]string, len(keys))
	for i, k := range keys {
		names[i] = deletePrefix + k
	}
	return names
}

// checkObjects checks that the fake holds the object "kept" and those of keys alone.
func checkObjects(t *testing.T, fake *fakeS3, keys ...string) {
	t.Helper()
	want := slices.Sorted(slices.Values(objectNames(append(slices.Clone(keys), "kept")...)))
	if got := fake.names(); !slices.Equal(got, want) {
		t.Errorf("%d objects are left, want %d: %.300q", len(got), len(want), got)
	}
}

// checkFailed checks that err is a *blob.DeleteError with exactly keys, each with an error.
func checkFailed(t *testing.T, err error, keys ...string) {
	t.Helper()
	de, ok := errors.AsType[*blob.DeleteError](err)
	if !ok {
		t.Fatalf("DeleteMany = %v, want a *blob.DeleteError", err)
	}
	got, want := slices.Sorted(maps.Keys(de.Failed)), slices.Sorted(slices.Values(keys))
	if !slices.Equal(got, want) {
		t.Fatalf("%d keys failed, want %d: %.300q", len(got), len(want), got)
	}
	for k, err := range de.Failed {
		if err == nil {
			t.Errorf("Failed[%q] is nil", k)
		}
	}
}

// Deleting N blobs takes one request per 1,000 keys; one key takes a plain DELETE, and no key none.
func TestDeleteManySendsOneRequestPer1000Keys(t *testing.T) {
	for _, tc := range []struct{ keys, requests int }{
		{0, 0}, {1, 1}, {2, 1}, {1000, 1}, {1001, 2}, {2500, 3},
	} {
		t.Run(strconv.Itoa(tc.keys), func(t *testing.T) {
			s, fake, _, keys := newDeleteStore(t, tc.keys)
			if err := s.DeleteMany(t.Context(), keys); err != nil {
				t.Fatalf("DeleteMany: %v", err)
			}
			if got := fake.requestsMatching(); len(got) != tc.requests {
				t.Errorf("%d requests, want %d: %.300q", len(got), tc.requests, got)
			}
			if tc.keys == 1 {
				if got := fake.requestsMatching("DELETE "); len(got) != 1 {
					t.Errorf("%d plain DELETEs for one key, want 1", len(got))
				}
			}
			checkObjects(t, fake)
		})
	}
}

// A repeated key is sent once, and an invalid key not at all.
func TestDeleteManySendsDistinctValidKeys(t *testing.T) {
	s, fake, _, keys := newDeleteStore(t, 2)
	checkFailed(t, s.DeleteMany(t.Context(), []string{keys[0], "../x", keys[1], keys[0], keys[1]}), "../x")
	bulks := fake.bulkDeletes()
	if len(bulks) != 1 || len(fake.requestsMatching()) != 1 {
		t.Fatalf("requests %v, want one DeleteObjects", fake.requestsMatching())
	}
	if got := slices.Sorted(slices.Values(bulks[0].names)); !slices.Equal(got, objectNames(keys...)) {
		t.Errorf("the request names %q, want %q", got, objectNames(keys...))
	}
	checkObjects(t, fake)

	// One distinct valid key among others takes a plain DELETE.
	fake.store(objectNames(keys[0])...)
	checkFailed(t, s.DeleteMany(t.Context(), []string{keys[0], "", keys[0]}), "")
	if got := fake.requestsMatching("DELETE "); len(got) != 1 || len(fake.bulkDeletes()) != 1 {
		t.Errorf("requests %v, want a plain DELETE for the one key", fake.requestsMatching())
	}
	checkObjects(t, fake)
}

// The request carries the Content-MD5 that every S3-compatible store takes, and none of the newer
// checksum headers that some refuse.
func TestDeleteManySendsContentMD5Alone(t *testing.T) {
	s, fake, _, keys := newDeleteStore(t, 3)
	if err := s.DeleteMany(t.Context(), keys); err != nil {
		t.Fatalf("DeleteMany: %v", err)
	}
	bulks := fake.bulkDeletes()
	if len(bulks) != 1 {
		t.Fatalf("%d bulk requests, want 1", len(bulks))
	}
	if got := bulks[0].header.Get("Content-MD5"); got != bulks[0].md5 {
		t.Errorf("Content-MD5 = %q, want %q", got, bulks[0].md5)
	}
	for name := range bulks[0].header {
		if strings.HasPrefix(strings.ToLower(name), "x-amz-checksum-") {
			t.Errorf("the request carries %s", name)
		}
	}
}

// A key that the store refuses in its answer fails alone and is not tried again; one that it
// reports missing is deleted.
func TestDeleteManyFailsOnlyTheRefusedKeys(t *testing.T) {
	s, fake, _, keys := newDeleteStore(t, 1500)
	denied := []string{keys[3], keys[700], keys[1400]}
	fake.bulkErrors = map[string]string{deletePrefix + "gone": "NoSuchKey"}
	for _, k := range denied {
		fake.bulkErrors[deletePrefix+k] = "AccessDenied"
	}
	checkFailed(t, s.DeleteMany(t.Context(), append([]string{"gone", "a//b"}, keys...)), append([]string{"a//b"}, denied...)...)
	if got := fake.requestsMatching("DELETE "); len(got) != 0 {
		t.Errorf("sent plain DELETEs %v", got)
	}
	checkObjects(t, fake, denied...)
}

// A request that fails takes only its own keys with it.
func TestDeleteManyFailsOnlyTheKeysOfAFailedRequest(t *testing.T) {
	s, fake, _, keys := newDeleteStore(t, 2500)
	fake.refuseBulk = func(w http.ResponseWriter, n int) bool {
		if n == 2 {
			writeS3Error(w, http.StatusForbidden, "AccessDenied")
		}
		return n == 2
	}
	err := s.DeleteMany(t.Context(), keys)
	bulks := fake.bulkDeletes()
	if len(bulks) != 3 {
		t.Fatalf("%d requests, want 3", len(bulks))
	}
	failed := make([]string, 0, len(bulks[1].names))
	for _, name := range bulks[1].names {
		failed = append(failed, strings.TrimPrefix(name, deletePrefix))
	}
	checkFailed(t, err, failed...)
	checkObjects(t, fake, failed...)
}

// The keys that a successful answer leaves out are deleted one by one, and fail one by one.
func TestDeleteManyDeletesTheUnansweredKeys(t *testing.T) {
	s, fake, _, keys := newDeleteStore(t, 5)
	fake.bulkOmits = map[string]bool{deletePrefix + keys[1]: true, deletePrefix + keys[3]: true}
	fake.deleteErrors = map[string]string{deletePrefix + keys[3]: "AccessDenied"}
	checkFailed(t, s.DeleteMany(t.Context(), keys), keys[3])
	if got := fake.requestsMatching("DELETE "); len(got) != 2 {
		t.Errorf("plain DELETEs %v, want those of the 2 unanswered keys", got)
	}
	checkObjects(t, fake, keys[3])
}

// refuseWith answers every DeleteObjects with status and code, or without a body when code is "".
func refuseWith(status int, code string) func(http.ResponseWriter, int) bool {
	return func(w http.ResponseWriter, _ int) bool {
		if code == "" {
			w.WriteHeader(status)
		} else {
			writeS3Error(w, status, code)
		}
		return true
	}
}

// A store that refuses the bulk request has its blobs deleted one by one, where a key fails alone,
// and is not asked again.
func TestDeleteManyFallsBackToSingleDeletes(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		code   string
	}{
		{"NotImplemented", http.StatusNotImplemented, "NotImplemented"},
		{"MethodNotAllowed", http.StatusMethodNotAllowed, "MethodNotAllowed"},
		{"MissingContentMD5", http.StatusBadRequest, "MissingContentMD5"},
		{"InvalidRequest", http.StatusBadRequest, "InvalidRequest"},
		{"InvalidArgument", http.StatusBadRequest, "InvalidArgument"},
		{"MalformedXML", http.StatusBadRequest, "MalformedXML"},
		{"404 without a body", http.StatusNotFound, ""},
		{"405 without a body", http.StatusMethodNotAllowed, ""},
		{"501 without a body", http.StatusNotImplemented, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, fake, _, keys := newDeleteStore(t, 6)
			fake.refuseBulk = refuseWith(tc.status, tc.code)
			fake.deleteErrors = map[string]string{deletePrefix + keys[2]: "AccessDenied"}
			checkFailed(t, s.DeleteMany(t.Context(), keys), keys[2])
			checkObjects(t, fake, keys[2])
			if got := len(fake.requestsMatching("DELETE ")); got != len(keys) {
				t.Errorf("%d plain DELETEs, want %d", got, len(keys))
			}
			if got := len(fake.bulkDeletes()); got != 1 {
				t.Errorf("%d bulk requests before the fallback, want 1", got)
			}

			fake.store(objectNames(keys[:2]...)...)
			if err := s.DeleteMany(t.Context(), keys[:2]); err != nil {
				t.Fatalf("second DeleteMany: %v", err)
			}
			if got := len(fake.bulkDeletes()); got != 1 {
				t.Errorf("%d bulk requests after two calls, want only the one refused", got)
			}
			checkObjects(t, fake, keys[2])
		})
	}
}

// Concurrent deletes on a store that refuses the bulk request delete every blob.
func TestDeleteManyFallsBackConcurrently(t *testing.T) {
	s, fake, _, keys := newDeleteStore(t, 80)
	fake.refuseBulk = refuseWith(http.StatusNotImplemented, "NotImplemented")
	var wg sync.WaitGroup
	for part := range slices.Chunk(keys, 10) {
		wg.Go(func() {
			if err := s.DeleteMany(t.Context(), part); err != nil {
				t.Errorf("DeleteMany: %v", err)
			}
		})
	}
	wg.Wait()
	checkObjects(t, fake)
}

// A request that fails for another reason than the bulk delete itself fails all its keys without
// plain DELETEs, and the next call asks in bulk again.
func TestDeleteManyFailsEveryKeyOfAFailedRequest(t *testing.T) {
	for _, tc := range []struct {
		name     string
		status   int
		code     string
		requests int
	}{
		{"denied", http.StatusForbidden, "AccessDenied", 1},
		{"no bucket", http.StatusNotFound, "NoSuchBucket", 1},
		{"server error", http.StatusInternalServerError, "InternalError", 3},
		{"unavailable", http.StatusServiceUnavailable, "SlowDown", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, fake, _, keys := newDeleteStore(t, 4)
			refuse := refuseWith(tc.status, tc.code)
			fake.refuseBulk = func(w http.ResponseWriter, n int) bool { return n <= tc.requests && refuse(w, n) }
			checkFailed(t, s.DeleteMany(t.Context(), keys), keys...)
			if got := fake.requestsMatching(); len(got) != tc.requests || len(fake.bulkDeletes()) != tc.requests {
				t.Errorf("requests %v, want %d bulk ones", got, tc.requests)
			}
			checkObjects(t, fake, keys...)

			if err := s.DeleteMany(t.Context(), keys); err != nil {
				t.Fatalf("DeleteMany after the failure: %v", err)
			}
			if got := len(fake.bulkDeletes()); got != tc.requests+1 {
				t.Errorf("%d bulk requests, want %d", got, tc.requests+1)
			}
			checkObjects(t, fake)
		})
	}
}

func TestDeleteManyFailsEveryKeyWithoutAServer(t *testing.T) {
	s, _, srv, keys := newDeleteStore(t, 3)
	srv.Close()
	checkFailed(t, s.DeleteMany(t.Context(), keys), keys...)
}
