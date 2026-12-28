package artifact

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

// SetReview writes the review field in plan.md in dir. It replaces only the
// line of the field and writes the file with a temporary file and a rename.
func SetReview(dir string, review Review) error {
	path := filepath.Join(dir, "plan.md")
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	block, err := frontmatter(data)
	if err != nil {
		return fmt.Errorf("plan.md: %w", err)
	}
	var values map[string]yaml.Node
	if err := yaml.Unmarshal(block, &values); err != nil {
		return fmt.Errorf("plan.md: read frontmatter: %w", err)
	}
	node, ok := values["review"]
	if !ok {
		return fmt.Errorf("plan.md: field %q: missing field", "review")
	}
	lines := strings.Split(string(data), "\n")
	if node.Line < 1 || node.Line >= len(lines) {
		return fmt.Errorf("plan.md: field %q: invalid line %d", "review", node.Line)
	}
	lines[node.Line] = "review: " + string(review)
	updated := []byte(strings.Join(lines, "\n"))
	if err := checkReview(updated, review); err != nil {
		return err
	}
	return writeFile(dir, path, updated)
}

// checkReview parses the new plan text and checks that review has the wanted value.
func checkReview(data []byte, review Review) error {
	block, err := frontmatter(data)
	if err != nil {
		return fmt.Errorf("plan.md: %w", err)
	}
	var values map[string]yaml.Node
	if err := yaml.Unmarshal(block, &values); err != nil {
		return fmt.Errorf("plan.md: read frontmatter: %w", err)
	}
	if got := values["review"].Value; got != string(review) {
		return fmt.Errorf("plan.md: field %q: value %q after the write, want %q", "review", got, review)
	}
	return nil
}

// writeFile writes data to a temporary file in dir, then renames it to path.
func writeFile(dir, path string, data []byte) error {
	tmp, err := os.CreateTemp(dir, "plan-*.tmp")
	if err != nil {
		return fmt.Errorf("write plan.md: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("write plan.md: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("write plan.md: %w", err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("write plan.md: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("write plan.md: %w", err)
	}
	return nil
}
