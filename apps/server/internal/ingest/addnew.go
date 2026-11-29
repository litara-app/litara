package ingest

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

// A scan adds new files and shows them as it goes (ADR-0121), so that a large library fills while it is being read
// instead of all at once at the end.
const (
	publishFiles = 25              // show what was added after this many files
	publishAfter = 5 * time.Second // or after this long, when files are slow to read
)

type pendingFile struct {
	e     Entry
	known *obs
	sha   string
}

// folders splits new files into the sets that must be read before any of them is shown: the files of one recording
// folder, or a single file otherwise. All audio comes first, so that every audiobook's title exists before an ebook
// looks for a title to join, as it did when a scan added everything at once.
func folders(files []pendingFile) [][]pendingFile {
	key := func(p pendingFile) string {
		if strings.HasPrefix(p.e.Mime, "audio/") {
			k, _, _ := groupKey(p.e.Rel)
			return "0" + k
		}
		return "1" + p.e.Rel
	}
	sorted := append([]pendingFile(nil), files...)
	sort.SliceStable(sorted, func(i, j int) bool { return key(sorted[i]) < key(sorted[j]) })
	var out [][]pendingFile
	for i, p := range sorted {
		if i == 0 || key(p) != key(sorted[i-1]) {
			out = append(out, nil)
		}
		out[len(out)-1] = append(out[len(out)-1], p)
	}
	return out
}

// publish turns the files added so far into books people can see. The rest of the catalog work, such as sidecars and
// resolved metadata, runs once at the end of the scan.
func (s *Scanner) publish(ctx context.Context, lib uuid.UUID) error {
	if _, err := s.Group(ctx, lib); err != nil {
		return fmt.Errorf("group: %w", err)
	}
	if err := s.SyncEditions(ctx, lib); err != nil {
		return fmt.Errorf("editions: %w", err)
	}
	return nil
}

// hash reads one file. ok is false when it has to wait for a later scan.
func (s *Scanner) hash(ctx context.Context, lib uuid.UUID, e Entry, now time.Time, out *Outcome) (sum string, ok bool, err error) {
	sum, n, herr := HashFile(ctx, e.Abs)
	if herr != nil {
		if ctx.Err() != nil {
			return "", false, ctx.Err()
		}
		s.log().Warn("hash failed; will retry next scan", "path", e.Rel, "error", herr)
		out.Pending++
		return "", false, nil
	}
	if n != e.Size { // changed while hashing
		_ = s.upsertCandidate(ctx, lib, e, n, now)
		out.Pending++
		out.Settling++
		return "", false, nil
	}
	return sum, true, nil
}

// addNew reads the new files one folder at a time and adds them. A folder with a file whose bytes match a missing one is
// held back and returned: whether that is a move can only be decided once every new file has been read (ADR-0044).
// publish is nil when the listing is incomplete, and then nothing is shown early.
func (s *Scanner) addNew(ctx context.Context, lib uuid.UUID, files []pendingFile, missing map[string]bool, now time.Time,
	publish func(context.Context, uuid.UUID) error, out *Outcome) (held []pendingFile, err error) {
	unshown, since := 0, time.Now()
	for _, folder := range folders(files) {
		read := make([]pendingFile, 0, len(folder))
		hold := false
		for _, p := range folder {
			sum, ok, err := s.hash(ctx, lib, p.e, now, out)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
			p.sha = sum
			read = append(read, p)
			hold = hold || missing[sum]
		}
		if hold {
			held = append(held, read...)
			continue
		}
		for _, p := range read {
			if err := s.addFile(ctx, lib, p.e, p.sha, now); err != nil {
				return nil, err
			}
			out.Added++
			unshown++
		}
		if publish != nil && unshown > 0 && (unshown >= publishFiles || time.Since(since) >= publishAfter) {
			if err := publish(ctx, lib); err != nil {
				return nil, err
			}
			unshown, since = 0, time.Now()
		}
	}
	return held, nil
}
