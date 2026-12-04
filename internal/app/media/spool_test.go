// SPDX-License-Identifier: AGPL-3.0-only

package media_test

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/mycroblog/my/internal/app/media"
)

// countingReader counts the bytes read from it.
type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// tempDir points the system's temporary directory at an empty directory of the test.
func tempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	return dir
}

func wantEmpty(t *testing.T, dir, when string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("%s, the temporary directory holds %d files", when, len(entries))
	}
}

func TestSpool(t *testing.T) {
	dir := tempDir(t)
	content := bytes.Repeat([]byte("spool"), 10_000)
	s, err := media.NewSpool(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		t.Fatal(err)
	}
	wantEmpty(t, dir, "while a spool is open")
	if !bytes.Equal(s.Bytes(), content) || s.Len() != len(content) {
		t.Errorf("Bytes = %d bytes, Len = %d, want the %d bytes written", len(s.Bytes()), s.Len(), len(content))
	}
	read, err := io.ReadAll(s)
	if err != nil || !bytes.Equal(read, content) {
		t.Errorf("Read = %d bytes, %v; want the content", len(read), err)
	}
	// A reader kept past the call, as an HTTP transport keeps a request body, fails after
	// Close instead of reading released memory.
	late := io.NewSectionReader(s, 0, int64(len(content)))
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if s.Bytes() != nil || s.Len() != 0 {
		t.Error("the content outlives Close")
	}
	if n, err := late.Read(make([]byte, 8)); err == nil || n != 0 {
		t.Errorf("a read after Close = %d, %v; want an error", n, err)
	}
	if err := s.Close(); err != nil {
		t.Errorf("a second Close = %v", err)
	}
	wantEmpty(t, dir, "after Close")

	empty, err := media.NewSpool(bytes.NewReader(nil), 10)
	if err != nil || empty.Len() != 0 {
		t.Errorf("an empty spool = %v, %d bytes", err, empty.Len())
	}
	_ = empty.Close()
}

// TestSpoolTooLarge checks that a file over the limit is refused having read, and so written,
// at most one byte more than the limit.
func TestSpoolTooLarge(t *testing.T) {
	dir := tempDir(t)
	const limit = 1 << 20
	r := &countingReader{r: io.LimitReader(zeros{}, 64<<20)}
	if _, err := media.NewSpool(r, limit); !errors.Is(err, media.ErrTooLarge) {
		t.Fatalf("NewSpool = %v, want ErrTooLarge", err)
	}
	if r.n > limit+1 {
		t.Errorf("read %d bytes of a file over the limit of %d", r.n, limit)
	}
	wantEmpty(t, dir, "after a refused file")
}

var errBroken = errors.New("broken")

type brokenReader struct{}

func (brokenReader) Read([]byte) (int, error) { return 0, errBroken }

func TestSpoolErrors(t *testing.T) {
	dir := tempDir(t)
	_, err := media.NewSpool(io.MultiReader(bytes.NewReader([]byte("part")), brokenReader{}), 100)
	if !errors.Is(err, errBroken) || errors.Is(err, media.ErrSpool) {
		t.Errorf("a failed reader = %v, want its error, not ErrSpool", err)
	}
	wantEmpty(t, dir, "after a failed reader")

	t.Setenv("TMPDIR", filepath.Join(dir, "missing"))
	if _, err := media.NewSpool(bytes.NewReader([]byte("x")), 100); !errors.Is(err, media.ErrSpool) {
		t.Errorf("without a temporary directory = %v, want ErrSpool", err)
	}
}

// zeros reads zeros without end.
type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}
