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
// The comparison ignores the frontmatter fields status, dateModified and completedDate.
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
	return !bytes.Equal(specContent(spec), specContent(data)), nil
}

// specContent removes the frontmatter fields status, dateModified and completedDate
// from data and returns the remaining text. It returns data unchanged when the
// frontmatter is missing, malformed or does not decode into a mapping.
func specContent(data []byte) []byte {
	fm, err := NewFrontmatter(data)
	if err != nil {
		return data
	}
	return fm.Without("status", "dateModified", "completedDate")
}
