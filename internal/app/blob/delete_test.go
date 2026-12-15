// SPDX-License-Identifier: AGPL-3.0-only

package blob_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/mycroblog/my/internal/app/blob"
)

type codeError struct{ code int }

func (codeError) Error() string { return "refused" }

func TestNewDeleteErrorOfNoFailureIsNil(t *testing.T) {
	for _, failed := range []map[string]error{nil, {}} {
		if err := blob.NewDeleteError(failed); err != nil {
			t.Errorf("NewDeleteError(%v) = %v, want nil", failed, err)
		}
	}
}

// The error reaches the error of every key and names one key only, however many failed.
func TestDeleteErrorReachesTheErrorsOfItsKeys(t *testing.T) {
	err := blob.NewDeleteError(map[string]error{"key/one": codeError{7}, "key/two": context.Canceled})
	if ce, ok := errors.AsType[codeError](err); !ok || ce.code != 7 {
		t.Errorf("errors.As found %+v, %v; want the error of key/one", ce, ok)
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("errors.Is(%v, context.Canceled) = false, want the error of key/two", err)
	}
	if msg := err.Error(); strings.Contains(msg, "key/one") == strings.Contains(msg, "key/two") {
		t.Errorf("Error() = %q, want one of the keys", msg)
	}
}

// DeleteEach goes on after a key that fails and reports the failed keys alone.
func TestDeleteEachGoesOnAfterAFailure(t *testing.T) {
	var deleted []string
	del := func(_ context.Context, key string) error {
		if strings.HasPrefix(key, "bad") {
			return codeError{1}
		}
		deleted = append(deleted, key)
		return nil
	}
	err := blob.DeleteEach(t.Context(), []string{"bad1", "a", "bad2", "b"}, del)
	de, ok := errors.AsType[*blob.DeleteError](err)
	if !ok || len(de.Failed) != 2 || de.Failed["bad1"] == nil || de.Failed["bad2"] == nil {
		t.Errorf("DeleteEach = %v, want a DeleteError of bad1 and bad2", err)
	}
	if !slices.Equal(deleted, []string{"a", "b"}) {
		t.Errorf("deleted %v, want a and b", deleted)
	}
	if err := blob.DeleteEach(t.Context(), []string{"a", "b"}, del); err != nil {
		t.Errorf("DeleteEach without a failure = %v", err)
	}
}
