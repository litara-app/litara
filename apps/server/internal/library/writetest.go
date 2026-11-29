package library

import (
	"errors"
	"io/fs"
	"os"
	"syscall"

	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// writeTestPattern names the file the write test makes. It is hidden, and the random part means it never replaces one.
const writeTestPattern = ".litara-write-test-*"

// TestWrite tries to write in a folder, as a managed library will need to (ADR-0119): it creates a small new file and
// removes it again. Like browsing, it works only inside the folders the server may serve from. A folder that cannot be
// written is an answer, not an error.
func TestWrite(allowed []string, dir string) (wire.WriteTest, error) {
	roots := cleanRoots(allowed)
	if len(roots) == 0 {
		return wire.WriteTest{}, errWriteTestUnavailable
	}
	clean, _, resolved, err := within(roots, dir)
	if err != nil {
		return wire.WriteTest{}, errFolderNotFound
	}
	if info, err := os.Stat(resolved); err != nil || !info.IsDir() {
		return wire.WriteTest{}, errFolderNotFound
	}
	out := wire.WriteTest{Path: clean}
	file, err := os.CreateTemp(resolved, writeTestPattern)
	if err != nil {
		out.Detail = whyNotWritable(err)
		return out, nil
	}
	// Writing as well as creating finds a full disk or a spent quota.
	_, writeErr := file.WriteString("Litara write test\n")
	closeErr := file.Close()
	removeErr := os.Remove(file.Name())
	switch {
	case writeErr != nil || closeErr != nil:
		out.Detail = whyNotWritable(errors.Join(writeErr, closeErr))
	case removeErr != nil:
		out.Detail = "The server could create a file here but not remove it. Delete the file whose name starts with .litara-write-test-."
	default:
		out.Writable = true
		out.Detail = "The server can create, write and delete files in this folder."
	}
	if (writeErr != nil || closeErr != nil) && removeErr != nil {
		out.Detail += " A file whose name starts with .litara-write-test- was left behind."
	}
	return out, nil
}

// whyNotWritable explains a failure without repeating system messages, which can name paths.
func whyNotWritable(err error) string {
	switch {
	case errors.Is(err, syscall.EROFS):
		return "This folder is read-only for the server."
	case errors.Is(err, fs.ErrPermission):
		return "The server's account is not allowed to write in this folder."
	case errors.Is(err, syscall.ENOSPC):
		return "There is no space left on this disk."
	}
	return "The server could not write in this folder."
}
