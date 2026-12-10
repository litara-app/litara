// Package storage finds the folders the server writes to and checks that it can write there (ADR-0166): the cache,
// the temporary folder, the book drop and each managed library's root. A read-only container root or a mount the
// server's user cannot write used to show up only as a failing request; these checks name the folder and the cause.
package storage

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// States of one folder.
const (
	StateOK          = "ok"           // the server can create, write and remove a file there
	StateFallback    = "fallback"     // the configured folder cannot be used; the server uses another one
	StateNotWritable = "not_writable" // the folder exists but the server cannot write there
	StateMissing     = "missing"      // the folder does not exist or cannot be reached
	StateUnavailable = "unavailable"  // no usable folder was found; the features that need it are off
)

// probePattern names the file a check makes. It is hidden, and the random part means it never replaces one.
const probePattern = ".litara-write-check-*"

// Probe reports whether the server can create, write and remove a file in dir. With create, a missing dir (and its
// parents) is made first, as the cache's own folder is. The message never repeats system errors, which can name paths.
func Probe(dir string, create bool) (state, message string) {
	if create {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return StateNotWritable, Why(err)
		}
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return StateMissing, "The folder does not exist or cannot be reached. In Docker, check that it is mounted."
	}
	f, err := os.CreateTemp(dir, probePattern)
	if err != nil {
		return StateNotWritable, Why(err)
	}
	_, werr := f.WriteString("Litara write check\n")
	cerr := f.Close()
	rerr := os.Remove(f.Name())
	switch {
	case werr != nil || cerr != nil:
		return StateNotWritable, Why(errors.Join(werr, cerr))
	case rerr != nil:
		return StateNotWritable, "The server could create a file here but not remove it. Delete the file whose name starts with .litara-write-check-."
	}
	return StateOK, "The server can write here."
}

// Why explains a write failure in plain words.
func Why(err error) string {
	switch {
	case errors.Is(err, syscall.EROFS):
		return "This folder is on a read-only file system. In Docker, mount a volume or a host folder here, or give it a writable path."
	case errors.Is(err, fs.ErrPermission):
		return "The server's user is not allowed to write here. In Docker, set PUID and PGID to the folder's owner."
	case errors.Is(err, syscall.ENOSPC):
		return "There is no space left on this disk."
	}
	return "The server could not write here."
}

// Cache is where regenerable derived files (web reader copies, comic pages) go, and how that folder was chosen.
type Cache struct {
	Dir        string // the folder in use; empty when none could be written
	Configured string // LITARA_CACHE_DIR as set; empty when unset
	State      string
	Message    string
}

// ResolveCache picks the cache folder: LITARA_CACHE_DIR when set, otherwise the user's cache folder, and when the
// chosen one cannot be written, a litara-cache folder in the temporary folder. A read-only root used to leave the
// server pointed at an unwritable /.cache, so every reader copy failed with a 503.
func ResolveCache(configured string, userCacheDir func() (string, error), tempDir string) Cache {
	c := Cache{Configured: configured}
	var first, firstMsg string
	if configured != "" {
		first = configured
	} else if d, err := userCacheDir(); err == nil && d != "" {
		first = filepath.Join(d, "litara")
	}
	if first != "" {
		state, msg := Probe(first, true)
		if state == StateOK {
			c.Dir, c.State = first, StateOK
			c.Message = "Web reader copies and comic pages are kept here."
			return c
		}
		firstMsg = msg
	}
	if tempDir != "" {
		alt := filepath.Join(tempDir, "litara-cache")
		if alt != first {
			if state, _ := Probe(alt, true); state == StateOK {
				c.Dir, c.State = alt, StateFallback
				c.Message = "Using a folder in the temporary folder"
				if first != "" {
					c.Message += ", because " + first + " cannot be written: " + firstMsg
				} else {
					c.Message += "."
				}
				c.Message += " Set LITARA_CACHE_DIR to a writable folder (the shipped compose file mounts a cache volume at /cache) to keep the cache between restarts."
				return c
			}
		}
	}
	c.State = StateUnavailable
	c.Message = "No folder could be written, so web reader copies of EPUB and FB2 books and comic pages are unavailable."
	if firstMsg != "" {
		c.Message += " " + first + ": " + firstMsg
	}
	c.Message += " Set LITARA_CACHE_DIR to a writable folder (the shipped compose file mounts a cache volume at /cache)."
	return c
}
