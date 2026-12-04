// SPDX-License-Identifier: AGPL-3.0-only

//go:build unix

package media

import (
	"os"
	"syscall"
)

// mapFile maps the first n bytes of f read-only. The mapping outlives the descriptor.
func mapFile(f *os.File, n int64) ([]byte, func() error, error) {
	if n == 0 {
		return []byte{}, func() error { return nil }, nil
	}
	data, err := syscall.Mmap(int(f.Fd()), 0, int(n), syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		return nil, nil, err
	}
	return data, func() error { return syscall.Munmap(data) }, nil
}
