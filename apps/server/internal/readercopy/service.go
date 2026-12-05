package readercopy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/google/uuid"
)

// Service keeps reader copies in the cache directory, keyed by file, content version and neutralizer version.
// They are derived files: deleting them is always safe.
type Service struct {
	dir    string
	limits Limits

	mu    sync.Mutex
	locks map[string]*keyLock
}

type keyLock struct {
	mu   sync.Mutex
	refs int
}

// NewService stores copies under cacheDir/reader-copies.
func NewService(cacheDir string) *Service {
	return &Service{dir: filepath.Join(cacheDir, "reader-copies"), limits: DefaultLimits, locks: map[string]*keyLock{}}
}

// Copy is a finished reader copy.
type Copy struct {
	Path string
	Size int64
	// ETag changes with the content version and the neutralizer version.
	ETag string
}

// Get returns the reader copy of one file version, making it first if needed. open is called only when the copy has
// to be made; it returns the original's bytes, which are only read.
func (s *Service) Get(ctx context.Context, fileID, version uuid.UUID, kind Kind, open func() (io.ReaderAt, int64, io.Closer, error)) (Copy, error) {
	if s == nil {
		return Copy{}, errors.New("reader copies are not available: no cache directory")
	}
	ext := map[Kind]string{EPUB: "epub", FB2: "fb2"}[kind]
	if ext == "" {
		return Copy{}, fmt.Errorf("no reader copy for %q", kind)
	}
	dir := filepath.Join(s.dir, fileID.String())
	name := fmt.Sprintf("%s-n%d.%s", version, Version, ext)
	final := filepath.Join(dir, name)
	c := Copy{Path: final, ETag: fmt.Sprintf(`"rc-%s-n%d"`, version, Version)}

	unlock := s.lock(fileID.String())
	defer unlock()
	if st, err := os.Stat(final); err == nil && st.Mode().IsRegular() {
		c.Size = st.Size()
		return c, nil
	}
	if err := ctx.Err(); err != nil {
		return Copy{}, err
	}
	src, size, closer, err := open()
	if err != nil {
		return Copy{}, err
	}
	defer closer.Close()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return Copy{}, err
	}
	tmp, err := os.CreateTemp(dir, ".making-*")
	if err != nil {
		return Copy{}, err
	}
	defer os.Remove(tmp.Name())
	if err := Make(kind, src, size, tmp, s.limits); err != nil {
		tmp.Close()
		return Copy{}, err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return Copy{}, err
	}
	st, err := tmp.Stat()
	if err != nil {
		tmp.Close()
		return Copy{}, err
	}
	if err := tmp.Close(); err != nil {
		return Copy{}, err
	}
	if err := os.Rename(tmp.Name(), final); err != nil {
		return Copy{}, err
	}
	c.Size = st.Size()
	// Copies of earlier versions of this file, or made under earlier rules, are no longer needed.
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if e.Name() != name && !strings.HasPrefix(e.Name(), ".making-") {
				_ = os.Remove(filepath.Join(dir, e.Name()))
			}
		}
	}
	return c, nil
}

func (s *Service) lock(key string) func() {
	s.mu.Lock()
	l := s.locks[key]
	if l == nil {
		l = &keyLock{}
		s.locks[key] = l
	}
	l.refs++
	s.mu.Unlock()
	l.mu.Lock()
	return func() {
		l.mu.Unlock()
		s.mu.Lock()
		if l.refs--; l.refs == 0 {
			delete(s.locks, key)
		}
		s.mu.Unlock()
	}
}
