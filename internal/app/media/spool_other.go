// SPDX-License-Identifier: AGPL-3.0-only

//go:build !unix

package media

import (
	"io"
	"os"
)

// mapFile reads the first n bytes of f into memory, on a system without memory mapping.
func mapFile(f *os.File, n int64) ([]byte, func() error, error) {
	data := make([]byte, n)
	if _, err := f.ReadAt(data, 0); err != nil && err != io.EOF {
		return nil, nil, err
	}
	return data, func() error { return nil }, nil
}
