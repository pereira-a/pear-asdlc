package artifact

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// SpecChanged reports whether spec.md in dir differs from the file at link.
// A missing spec.md counts as changed. A missing or empty file at link is an error.
func SpecChanged(dir, link string) (bool, error) {
	path := filepath.Join(dir, "spec.md")
	spec, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s: %w", path, err)
	}
	data, err := os.ReadFile(link)
	if err != nil {
		return false, fmt.Errorf("read task spec %s: %w", link, err)
	}
	if len(data) == 0 {
		return false, fmt.Errorf("read task spec %s: empty file", link)
	}
	return !bytes.Equal(spec, data), nil
}
