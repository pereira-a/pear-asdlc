// Package atomicfile writes files through a temporary file and a rename.
package atomicfile

import (
	"errors"
	"os"
	"path/filepath"
)

// Write writes data to path through a temporary file in the same folder and a
// rename, so that a reader never sees a half-written file.
func Write(path string, data []byte) error {
	dir := filepath.Dir(path)
	base := filepath.Base(path)
	tmp, err := os.CreateTemp(dir, base+"-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer func() { _ = os.Remove(name) }() // after the rename there is nothing to remove
	_, writeErr := tmp.Write(data)
	if err := errors.Join(writeErr, tmp.Close(), os.Chmod(name, 0o644)); err != nil {
		return err
	}
	return os.Rename(name, path)
}
