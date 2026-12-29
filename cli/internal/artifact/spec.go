package artifact

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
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
	block, err := frontmatter(data)
	if err != nil {
		return data
	}
	var values map[string]yaml.Node
	if err := yaml.Unmarshal(block, &values); err != nil {
		return data
	}
	lines := strings.Split(string(data), "\n")
	end := 0
	for i := 1; i < len(lines); i++ {
		if strings.TrimSuffix(lines[i], "\r") == "---" {
			end = i
			break
		}
	}
	kept := make([]string, 0, len(lines))
	kept = append(kept, lines[0])
	for i := 1; i < end; i++ {
		if ignoredSpecLine(lines[i]) {
			for i+1 < end && specContinuationLine(lines[i+1]) {
				i++
			}
			continue
		}
		kept = append(kept, lines[i])
	}
	kept = append(kept, lines[end:]...)
	return []byte(strings.Join(kept, "\n"))
}

// ignoredSpecLine reports whether line starts an ignored frontmatter field.
func ignoredSpecLine(line string) bool {
	key, _, ok := strings.Cut(line, ":")
	if !ok {
		return false
	}
	switch key {
	case "status", "dateModified", "completedDate":
		return true
	}
	return false
}

// specContinuationLine reports whether line continues the value of the field above it.
func specContinuationLine(line string) bool {
	return strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") || strings.HasPrefix(line, "- ")
}
