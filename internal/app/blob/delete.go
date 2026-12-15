// SPDX-License-Identifier: AGPL-3.0-only

package blob

import (
	"context"
	"fmt"
	"maps"
	"slices"
)

// DeleteError is the error of a Store.DeleteMany that left some of its keys undeleted.
type DeleteError struct {
	// Failed holds the error of each key whose blob was not deleted, and is never empty.
	Failed map[string]error
}

// Error implements error. It names one failed key, so that it stays short for many.
func (e *DeleteError) Error() string {
	first := slices.Min(slices.Collect(maps.Keys(e.Failed)))
	return fmt.Sprintf("blob: %d blobs not deleted, such as %s: %v", len(e.Failed), first, e.Failed[first])
}

// Unwrap returns the errors of the keys, so that errors.Is and errors.As find them.
func (e *DeleteError) Unwrap() []error { return slices.Collect(maps.Values(e.Failed)) }

// NewDeleteError returns the *DeleteError of failed, or nil when it is empty.
func NewDeleteError(failed map[string]error) error {
	if len(failed) == 0 {
		return nil
	}
	return &DeleteError{Failed: failed}
}

// DeleteEach implements Store.DeleteMany with one call of del per key, for a store without a bulk
// call.
func DeleteEach(ctx context.Context, keys []string, del func(ctx context.Context, key string) error) error {
	failed := map[string]error{}
	for _, k := range keys {
		if err := del(ctx, k); err != nil {
			failed[k] = err
		}
	}
	return NewDeleteError(failed)
}
