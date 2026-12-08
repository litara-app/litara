// Package bookdrop is the book drop folder (ADR-0140): one server folder where people put books, and where uploads
// from the web app land. Nothing here imports anything. An administrator picks files and a managed library, and the
// importer makes an ordinary reviewed plan (ADR-0046); the importer removes each file once its copy is verified.
package bookdrop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/ingest"
)

// DefaultSettle is how long a file must be unchanged before it is offered, as for a library scan (ADR-0050).
const DefaultSettle = 30 * time.Second

// File is one supported file in the drop folder.
type File struct {
	Rel      string // slash-separated, relative to the drop folder
	Size     int64
	Modified time.Time
	// Ready is false while the file may still be arriving.
	Ready bool
}

// Service reads and writes the drop folder. A nil *Service, or one without a Root, is a server without book drop.
type Service struct {
	Root   string
	Settle time.Duration
	Now    func() time.Time

	mu       sync.Mutex
	uploaded map[string]stamp // files this process wrote, complete as soon as they appear
}

type stamp struct {
	size  int64
	mtime time.Time
}

// Enabled reports whether a drop folder is configured.
func (s *Service) Enabled() bool { return s != nil && s.Root != "" }

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) settle() time.Duration {
	if s.Settle > 0 {
		return s.Settle
	}
	return DefaultSettle
}

var errOff = apperr.New(404, "book_drop_off", "No book drop folder is set up on this server (LITARA_BOOK_DROP_PATH).")

func (s *Service) root() (string, error) {
	if !s.Enabled() {
		return "", errOff
	}
	r, err := ingest.CanonicalRoot(s.Root)
	if err != nil {
		return "", apperr.New(503, "book_drop_unavailable", "The book drop folder is not accessible.")
	}
	return r, nil
}

// Path is the drop folder's real path, which a plan of its files uses as its source.
func (s *Service) Path() (string, error) { return s.root() }

// List returns the supported files in the drop folder, oldest first. Linked files are never listed.
func (s *Service) List(ctx context.Context) ([]File, error) {
	root, err := s.root()
	if err != nil {
		return nil, err
	}
	l, err := ingest.Walk(ctx, root, false)
	if err != nil {
		return nil, apperr.New(503, "book_drop_unavailable", "The book drop folder could not be listed.")
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]File, 0, len(l.Media))
	for _, e := range l.Media {
		if hidden(e.Rel) {
			continue
		}
		f := File{Rel: e.Rel, Size: e.Size, Modified: e.Mtime, Ready: now.Sub(e.Mtime) >= s.settle()}
		if st, ok := s.uploaded[e.Rel]; ok {
			if st.size == e.Size && st.mtime.Equal(e.Mtime) {
				f.Ready = true
			} else {
				delete(s.uploaded, e.Rel) // changed since the upload: wait like any other file
			}
		}
		out = append(out, f)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Modified.Equal(out[j].Modified) {
			return out[i].Modified.Before(out[j].Modified)
		}
		return out[i].Rel < out[j].Rel
	})
	return out, nil
}

// Ready checks that every named file is listed and ready, so a plan never copies a file that is still arriving.
func (s *Service) Ready(ctx context.Context, rels []string) error {
	files, err := s.List(ctx)
	if err != nil {
		return err
	}
	ready := map[string]bool{}
	for _, f := range files {
		ready[f.Rel] = f.Ready
	}
	for _, r := range rels {
		ok, listed := ready[r]
		if !listed {
			return apperr.Validation(fmt.Sprintf("%q is not a supported file in the book drop", r))
		}
		if !ok {
			return apperr.New(409, "book_drop_file_arriving", fmt.Sprintf("%q is still changing; try again in a moment.", r))
		}
	}
	return nil
}

// Upload writes one file into the drop folder under a safe form of name. The file appears under its name only when
// complete, and never replaces another file: a " (n)" suffix is added instead. It returns the name used.
func (s *Service) Upload(ctx context.Context, name string, r io.Reader) (string, error) {
	root, err := s.root()
	if err != nil {
		return "", err
	}
	base, err := cleanName(name)
	if err != nil {
		return "", err
	}
	tmp := filepath.Join(root, ".litara-upload-"+uuid.NewString()+".part")
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return "", apperr.New(503, "book_drop_unavailable", "The book drop folder is not writable.")
	}
	_, cerr := io.Copy(out, &ctxReader{ctx: ctx, r: r})
	if cerr == nil {
		cerr = out.Sync()
	}
	if err := out.Close(); cerr == nil {
		cerr = err
	}
	if cerr != nil {
		_ = os.Remove(tmp)
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", apperr.New(503, "book_drop_unavailable", "The upload could not be saved.")
	}
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for n := 1; n < 1000; n++ {
		rel := base
		if n > 1 {
			rel = fmt.Sprintf("%s (%d)%s", stem, n, ext)
		}
		dst := filepath.Join(root, rel)
		if err := os.Link(tmp, dst); err != nil {
			if errors.Is(err, os.ErrExist) {
				continue
			}
			// No hard links on this filesystem: a checked rename (a small race remains, as for imports).
			if _, serr := os.Lstat(dst); serr == nil {
				continue
			}
			if err := os.Rename(tmp, dst); err != nil {
				_ = os.Remove(tmp)
				return "", apperr.New(503, "book_drop_unavailable", "The upload could not be saved.")
			}
		} else {
			_ = os.Remove(tmp)
		}
		if fi, err := os.Stat(dst); err == nil {
			s.mu.Lock()
			if s.uploaded == nil {
				s.uploaded = map[string]stamp{}
			}
			s.uploaded[rel] = stamp{size: fi.Size(), mtime: fi.ModTime().UTC().Truncate(time.Microsecond)}
			s.mu.Unlock()
		}
		return rel, nil
	}
	_ = os.Remove(tmp)
	return "", apperr.New(409, "book_drop_name_taken", "Too many files with this name are already in the book drop.")
}

// Delete removes one file from the drop folder, then folders that left empty. It is the administrator's explicit
// discard (ADR-0140); nothing calls it on its own.
func (s *Service) Delete(ctx context.Context, rel string) error {
	files, err := s.List(ctx)
	if err != nil {
		return err
	}
	root, _ := s.root()
	for _, f := range files {
		if f.Rel != rel {
			continue
		}
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return apperr.New(503, "book_drop_unavailable", "The file could not be removed.")
		}
		for dir := filepath.Dir(p); dir != root && strings.HasPrefix(dir, root+string(filepath.Separator)); dir = filepath.Dir(dir) {
			if os.Remove(dir) != nil {
				break
			}
		}
		s.mu.Lock()
		delete(s.uploaded, rel)
		s.mu.Unlock()
		return nil
	}
	return apperr.ErrNotFound
}

// cleanName keeps only the last element of an uploaded name and refuses names a scan would not catalog.
func cleanName(name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	base := strings.TrimSpace(path.Base(name))
	if base == "" || base == "." || base == "/" || strings.HasPrefix(base, ".") || strings.ContainsRune(base, 0) || len(base) > 255 {
		return "", apperr.Validation("the file needs a name")
	}
	if !ingest.Supported(base) {
		return "", apperr.Validation("Litara does not read " + path.Ext(base) + " files")
	}
	return base, nil
}

// hidden skips files in hidden folders and partial uploads.
func hidden(rel string) bool {
	for _, part := range strings.Split(rel, "/") {
		if strings.HasPrefix(part, ".") {
			return true
		}
	}
	return false
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}
