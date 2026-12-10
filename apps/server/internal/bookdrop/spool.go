package bookdrop

import (
	"os"
	"path/filepath"
)

// SpoolDirName is the hidden folder in the drop folder that holds uploads while they are read, when the system's
// temporary folder cannot be written (a read-only container root, as in the shipped compose file). The listing skips
// hidden folders, so nothing in it is ever offered.
const SpoolDirName = ".litara-uploads"

// writable reports whether a file can be created in dir.
func writable(dir string) bool {
	f, err := os.CreateTemp(dir, ".litara-check-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

// SpoolDir chooses where uploads are read to before they enter the drop folder. Go reads every multipart upload part
// larger than a few kilobytes into the process's temporary folder ($TMPDIR, else /tmp), so when that cannot be written
// every real upload fails. It returns "" when the system's temporary folder works, otherwise a folder inside the drop
// folder (created if needed), which the caller makes the process's temporary folder.
func SpoolDir(root string) (string, error) {
	if root == "" || writable(os.TempDir()) {
		return "", nil
	}
	dir := filepath.Join(root, SpoolDirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if !writable(dir) {
		return "", &os.PathError{Op: "write", Path: dir, Err: os.ErrPermission}
	}
	return dir, nil
}
