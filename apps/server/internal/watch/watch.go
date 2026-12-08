// Package watch follows library folders for changes and asks for a scan soon after something changes (ADR-0050).
//
// Events are only hints. A change the watcher sees starts the same scan a person could start, and the scan applies
// every rule it always applies: the stability window, root health, and two healthy scans before anything is marked
// missing. The scheduled reconciliation scan stays the authority, so a missed event, an overflowing queue or a network
// share that sends no events at all (changes made on another computer to an SMB or NFS share are never reported)
// only delays a book until the next scheduled scan.
package watch

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/google/uuid"
)

// Target is one library root to follow.
type Target struct {
	Library uuid.UUID
	Root    string
	// Follow is the library's symlink setting. Linked directories are never followed, as in the scanner, so the
	// watcher never adds a directory the scan would not read.
	Follow bool
}

// Lister returns the roots to follow now.
type Lister func(ctx context.Context) ([]Target, error)

// Firer asks for a scan of a library. It is called again after a failure.
type Firer func(ctx context.Context, library uuid.UUID) error

// Defaults.
const (
	DefaultQuiet   = 10 * time.Second
	DefaultMaxWait = 2 * time.Minute
	DefaultRefresh = time.Minute
)

// Watcher follows every listed root until its context ends.
type Watcher struct {
	List Lister
	Fire Firer
	Log  *slog.Logger
	// Quiet is how long a library must be free of events before a scan is asked for.
	Quiet time.Duration
	// MaxWait asks for a scan during a long copy that never goes quiet, so books appear while it runs.
	MaxWait time.Duration
	// Refresh is how often the list of libraries is read again, to follow new libraries and changed roots.
	Refresh time.Duration
}

func (w *Watcher) log() *slog.Logger {
	if w.Log != nil {
		return w.Log
	}
	return slog.Default()
}

func orDefault(d, def time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return def
}

type running struct {
	target Target
	cancel context.CancelFunc
	done   chan struct{}
}

// Run follows the listed roots until ctx ends. A library that cannot be followed is logged once and left to its
// scheduled scans; it is tried again when its root setting changes or the server restarts.
func (w *Watcher) Run(ctx context.Context) {
	refresh := orDefault(w.Refresh, DefaultRefresh)
	active := map[uuid.UUID]*running{}
	failed := map[Target]bool{}
	var mu sync.Mutex
	stop := func(id uuid.UUID) {
		r := active[id]
		r.cancel()
		<-r.done
		delete(active, id)
	}
	defer func() {
		for id := range active {
			stop(id)
		}
	}()
	t := time.NewTicker(refresh)
	defer t.Stop()
	for {
		targets, err := w.List(ctx)
		if err != nil && ctx.Err() == nil {
			w.log().Warn("folder watcher could not list libraries; scheduled scans continue", "error", err)
		}
		if err == nil {
			want := map[uuid.UUID]Target{}
			for _, tg := range targets {
				want[tg.Library] = tg
			}
			for id, r := range active {
				if tg, ok := want[id]; !ok || tg != r.target {
					stop(id)
				}
			}
			mu.Lock()
			for k := range failed {
				if tg, ok := want[k.Library]; !ok || tg != k {
					delete(failed, k)
				}
			}
			for id, tg := range want {
				if _, ok := active[id]; ok || failed[tg] {
					continue
				}
				lctx, cancel := context.WithCancel(ctx)
				r := &running{target: tg, cancel: cancel, done: make(chan struct{})}
				active[id] = r
				go func() {
					defer close(r.done)
					if err := w.follow(lctx, tg); err != nil && lctx.Err() == nil {
						w.log().Warn("library folder is not being watched; scheduled scans still find changes",
							"library_id", tg.Library, "root", tg.Root, "error", err)
						mu.Lock()
						failed[tg] = true
						mu.Unlock()
					}
				}()
			}
			mu.Unlock()
		}
		// Forget libraries whose follower ended with an error, so their failure entry decides what happens next.
		for id, r := range active {
			select {
			case <-r.done:
				delete(active, id)
			default:
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// follow watches one root until ctx ends or watching fails.
func (w *Watcher) follow(ctx context.Context, tg Target) error {
	root, err := filepath.EvalSymlinks(tg.Root)
	if err != nil {
		return err
	}
	fw, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer fw.Close()
	if err := addTree(ctx, fw, root); err != nil {
		return err
	}
	w.log().Info("watching library folder", "library_id", tg.Library, "root", root)

	quiet := orDefault(w.Quiet, DefaultQuiet)
	maxWait := orDefault(w.MaxWait, DefaultMaxWait)
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	var first time.Time // when the oldest change not yet reported was seen; zero when nothing is waiting
	mark := func() {
		now := time.Now()
		if first.IsZero() {
			first = now
		}
		wait := quiet
		if left := maxWait - now.Sub(first); left < wait {
			wait = max(left, 0)
		}
		timer.Reset(wait)
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case ev, ok := <-fw.Events:
			if !ok {
				return errors.New("watcher closed")
			}
			if ignored(ev.Name) {
				continue
			}
			if ev.Has(fsnotify.Create) {
				// A new folder may already hold files by the time it is added, so the change is marked either way.
				if fi, err := os.Lstat(ev.Name); err == nil && fi.IsDir() {
					if err := addTree(ctx, fw, ev.Name); err != nil {
						return err
					}
				}
			}
			mark()
		case err, ok := <-fw.Errors:
			if !ok {
				return errors.New("watcher closed")
			}
			if errors.Is(err, fsnotify.ErrEventOverflow) {
				mark() // some events were lost: a scan finds whatever they were
				continue
			}
			w.log().Warn("folder watcher error", "library_id", tg.Library, "error", err)
			mark()
		case <-timer.C:
			if err := w.Fire(ctx, tg.Library); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				w.log().Warn("scan after a folder change was not started; trying again", "library_id", tg.Library, "error", err)
				timer.Reset(quiet)
				continue
			}
			first = time.Time{}
		}
	}
}

// addTree watches dir and every directory beneath it. Linked directories are skipped, as the scanner skips them. An
// unreadable subdirectory is skipped; running out of watches (the Linux inotify limit) fails the whole library, since a
// watcher that silently misses part of a library would be worse than none.
func addTree(ctx context.Context, fw *fsnotify.Watcher, dir string) error {
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			if p == dir {
				return err
			}
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		if p != dir && ignored(p) {
			return fs.SkipDir
		}
		if aerr := fw.Add(p); aerr != nil {
			if errors.Is(aerr, fs.ErrNotExist) || errors.Is(aerr, fs.ErrPermission) {
				return fs.SkipDir
			}
			return aerr
		}
		return nil
	})
}

// ignored reports names whose changes never matter to a scan, such as files a NAS or desktop keeps for itself.
func ignored(p string) bool {
	base := filepath.Base(p)
	switch strings.ToLower(base) {
	case ".ds_store", "thumbs.db", "desktop.ini", "@eadir", "#recycle", ".snapshot":
		return true
	}
	return false
}
