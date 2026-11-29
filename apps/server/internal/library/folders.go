package library

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// Folder browsing for choosing a library root (ADR-0119). It lists folder names only, and only inside the folders the
// server is allowed to open files from.

// MaxFolders is how many folders one listing returns.
const MaxFolders = 1000

var (
	errBrowseUnavailable    = apperr.New(http.StatusConflict, "browse_unavailable", "This server has no media folder set, so folders cannot be browsed. Type the path instead.")
	errWriteTestUnavailable = apperr.New(http.StatusConflict, "write_test_unavailable", "This server has no media folder set, so writing cannot be tested here.")
	// A folder that is missing, unreadable or outside the allowed folders gets the same answer.
	errFolderNotFound = apperr.New(http.StatusNotFound, "folder_not_found", "That folder cannot be browsed. It may not exist, or it is outside the server's media folder.")
)

// inside reports whether p is root or lies below it. Both must be clean.
func inside(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func cleanRoots(allowed []string) []string {
	var roots []string
	for _, r := range allowed {
		if r != "" {
			roots = append(roots, filepath.Clean(r))
		}
	}
	return roots
}

// within checks that dir is an existing path inside an allowed folder, following links. It returns the cleaned path, the
// allowed folder it is in and the path with links resolved, which is the one to use on disk.
func within(roots []string, dir string) (clean, root, resolved string, err error) {
	if !filepath.IsAbs(dir) || strings.ContainsRune(dir, 0) {
		return "", "", "", errFolderNotFound
	}
	clean = filepath.Clean(dir)
	at := slices.IndexFunc(roots, func(r string) bool { return inside(r, clean) })
	if at < 0 {
		return "", "", "", errFolderNotFound
	}
	realRoot, err := filepath.EvalSymlinks(roots[at])
	if err != nil {
		return "", "", "", errFolderNotFound
	}
	resolved, err = filepath.EvalSymlinks(clean)
	if err != nil || !inside(realRoot, resolved) {
		return "", "", "", errFolderNotFound
	}
	return clean, roots[at], resolved, nil
}

// Browse lists the folders in dir. An empty dir means the starting point: the only allowed folder, or the list of them.
// Hidden folders and links are left out, and a path that leads outside through a link is refused.
func Browse(allowed []string, dir string) (wire.FolderList, error) {
	roots := cleanRoots(allowed)
	out := wire.FolderList{Folders: []wire.Folder{}}
	if len(roots) == 0 {
		return out, errBrowseUnavailable
	}
	if dir == "" {
		if len(roots) > 1 {
			for _, r := range roots {
				out.Folders = append(out.Folders, wire.Folder{Name: r, Path: r})
			}
			return out, nil
		}
		dir = roots[0]
	}
	dir, root, realDir, err := within(roots, dir)
	if err != nil {
		return out, err
	}
	entries, err := os.ReadDir(realDir)
	if err != nil && !errors.Is(err, os.ErrPermission) {
		return out, errFolderNotFound
	}
	if err != nil {
		return out, apperr.New(http.StatusNotFound, "folder_not_readable", "The server is not allowed to read that folder.")
	}
	var names []string
	for _, e := range entries {
		// IsDir is false for links, so they are never offered.
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			names = append(names, e.Name())
		}
	}
	slices.SortFunc(names, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	if len(names) > MaxFolders {
		names, out.Truncated = names[:MaxFolders], true
	}
	for _, n := range names {
		out.Folders = append(out.Folders, wire.Folder{Name: n, Path: filepath.Join(dir, n)})
	}
	out.Path = dir
	// Above an allowed folder there is only the list of them, when there is more than one.
	switch {
	case dir != root:
		parent := filepath.Dir(dir)
		out.Parent = &parent
	case len(roots) > 1:
		top := ""
		out.Parent = &top
	}
	return out, nil
}
