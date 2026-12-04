// SPDX-License-Identifier: AGPL-3.0-only

package media

import (
	"errors"
	"fmt"
	"io"
	"os"
)

// Spool holds an uploaded file in a temporary file instead of the heap, and hands it to the
// processor, which reads bytes, as a read-only mapping of that file: its pages are the page
// cache's, which the kernel reclaims under memory pressure, so the memory of an upload does not
// grow with its size. Where the temporary directory is in memory (tmpfs), the file costs what
// the bytes would have. On a system without memory mapping, the file is read into memory.
//
// Bytes returns the content without a copy, valid until Close: a read of it after Close is a
// fault that stops the process. A Spool is also an io.ReadSeeker of its content that reads the
// file, not the mapping, and fails after Close, so that a reader that outlives its call (the
// body of an HTTP request, which the transport may read after the request returns) is safe;
// store the file through it.
type Spool struct {
	f *os.File
	// removed is whether the file's name was removed while it was open.
	removed bool
	data    []byte
	unmap   func() error
	*io.SectionReader
}

// ErrSpool reports a failure of the temporary file (a full disk, for one), as opposed to one of
// the reader, which NewSpool returns as it is.
var ErrSpool = errors.New("media: spool")

// NewSpool writes r to a temporary file of the system's temporary directory and maps it. It
// fails with an error wrapping ErrTooLarge when r has more than limit bytes, having written at
// most limit+1 of them, and with one wrapping ErrSpool when the file fails.
func NewSpool(r io.Reader, limit int64) (*Spool, error) {
	return spool(func(w io.Writer) error {
		n, err := io.Copy(w, io.LimitReader(r, limit+1))
		if err == nil && n > limit {
			return fmt.Errorf("%w: more than %d bytes", ErrTooLarge, limit)
		}
		return err
	})
}

// WriteSpool spools what write writes to its writer, as NewSpool spools a reader. It fails with
// the error of write, or with one wrapping ErrSpool when the file fails.
func WriteSpool(write func(w io.Writer) error) (*Spool, error) {
	return spool(write)
}

func spool(fill func(w io.Writer) error) (s *Spool, err error) {
	f, err := os.CreateTemp("", "my-media-*")
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSpool, err)
	}
	// The name is removed at once where the system allows it, so that no file outlives the
	// process; the open file stays readable. Elsewhere Close removes it.
	removed := os.Remove(f.Name()) == nil
	defer func() {
		if s == nil {
			_ = f.Close()
			if !removed {
				_ = os.Remove(f.Name())
			}
		}
	}()
	fw := &fileWriter{f: f}
	if err := fill(fw); err != nil {
		if w, ok := errors.AsType[*writeError](err); ok {
			return nil, fmt.Errorf("%w: %w", ErrSpool, w.err)
		}
		return nil, err
	}
	data, unmap, err := mapFile(f, fw.n)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSpool, err)
	}
	return &Spool{f: f, removed: removed, data: data, unmap: unmap, SectionReader: io.NewSectionReader(f, 0, fw.n)}, nil
}

// fileWriter writes to the temporary file, counting the bytes and marking its errors as the
// file's.
type fileWriter struct {
	f *os.File
	n int64
}

func (w *fileWriter) Write(p []byte) (int, error) {
	n, err := w.f.Write(p)
	w.n += int64(n)
	if err != nil {
		return n, &writeError{err}
	}
	return n, nil
}

// writeError is an error of the temporary file.
type writeError struct{ err error }

func (e *writeError) Error() string { return e.err.Error() }
func (e *writeError) Unwrap() error { return e.err }

// Bytes returns the whole content, valid until Close.
func (s *Spool) Bytes() []byte { return s.data }

// Len returns the size of the content, zero after Close.
func (s *Spool) Len() int { return len(s.data) }

// Close releases the mapping and the file; the bytes of Bytes must not be used after it.
func (s *Spool) Close() error {
	if s == nil || s.unmap == nil {
		return nil
	}
	unmap := s.unmap
	s.data, s.unmap = nil, nil
	err := errors.Join(unmap(), s.f.Close())
	if !s.removed {
		err = errors.Join(err, os.Remove(s.f.Name()))
	}
	return err
}
