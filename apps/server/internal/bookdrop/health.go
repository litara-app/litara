package bookdrop

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/ingest"
)

// Folder states reported to the administrator in Setup > Book drop (ADR-0157).
const (
	FolderUnset         = "unset"          // LITARA_BOOK_DROP_PATH is not set
	FolderMissing       = "missing"        // the path does not exist or cannot be reached
	FolderNotFolder     = "not_folder"     // the path is a file
	FolderNotWritable   = "not_writable"   // the server cannot write there
	FolderInsideLibrary = "inside_library" // it contains, or lies inside, a library root
	FolderOK            = "ok"
)

// Health is what the server can tell about the drop folder right now.
type Health struct {
	Path    string // as configured; empty when unset
	State   string
	Message string
	Library string // with FolderInsideLibrary, the overlapping library root
}

// Check reads the drop folder's state: whether it is set, reachable, a folder and writable, and whether it overlaps a
// library root (whose files a drop import would remove). It writes and removes one hidden file to test writing.
func (s *Service) Check(libraryRoots []string) Health {
	if s == nil || s.Root == "" {
		return Health{State: FolderUnset, Message: "LITARA_BOOK_DROP_PATH is not set. Set it to a folder the server can write to (the shipped compose file uses /bookdrop) and restart Litara."}
	}
	h := Health{Path: s.Root}
	root, err := ingest.CanonicalRoot(s.Root)
	if err != nil {
		h.State, h.Message = FolderMissing, "The server cannot reach this folder. Check that it exists and, in Docker, that it is mounted."
		return h
	}
	fi, err := os.Stat(root)
	if err != nil {
		h.State, h.Message = FolderMissing, "The server cannot reach this folder. Check that it exists and, in Docker, that it is mounted."
		return h
	}
	if !fi.IsDir() {
		h.State, h.Message = FolderNotFolder, "This path is a file, not a folder."
		return h
	}
	for _, lr := range libraryRoots {
		l, err := ingest.CanonicalRoot(lr)
		if err != nil {
			continue
		}
		if within(l, root) || within(root, l) {
			h.State, h.Library = FolderInsideLibrary, lr
			h.Message = "This folder overlaps the library folder " + lr + ". Imported files are removed from the book drop, so it must be a folder of its own."
			return h
		}
	}
	probe := filepath.Join(root, ".litara-check-"+uuid.NewString()+".part")
	f, err := os.OpenFile(probe, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		h.State, h.Message = FolderNotWritable, "The server cannot write to this folder, so uploads and removing imported files would fail. Mount it read-write and give the server's user write access."
		return h
	}
	_ = f.Close()
	_ = os.Remove(probe)
	h.State, h.Message = FolderOK, "The folder is reachable and writable."
	return h
}

func within(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel))
}
