// SPDX-License-Identifier: AGPL-3.0-only

package kernel

import "errors"

// ErrNotFound is what every module's ErrNotFound is (errors.Is): a lookup that finds nothing,
// which is an answer and not a failure. The adapters that do not know the modules tell it by
// this, as the database spans do (a transaction that finds nothing has not failed).
var ErrNotFound = errors.New("not found")

// NotFound returns a module's not-found error with text, which errors.Is reports as
// ErrNotFound. Each call returns a distinct error, to be kept in a variable of the module.
func NotFound(text string) error { return &notFound{text: text} }

type notFound struct{ text string }

func (e *notFound) Error() string { return e.text }

func (e *notFound) Is(target error) bool { return target == ErrNotFound }
