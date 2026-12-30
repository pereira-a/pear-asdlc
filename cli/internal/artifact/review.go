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

// RejectApproval sets the review field of plan.md in dir back to pending when
// the file changed from before and its review field is approved. It reports
// whether it wrote the file.
//
// It runs after feedback, not after a fresh plan run. A new plan that the
// agent marks as approved is trusted on purpose (DR-11); only the user should
// approve a plan, but pear does not check who wrote a new approval.
func RejectApproval(dir string, before []byte) (bool, error) {
	path := filepath.Join(dir, "plan.md")
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s: %w", path, err)
	}
	if bytes.Equal(data, before) {
		return false, nil
	}
	block, err := frontmatter(data)
	if err != nil {
		return false, fmt.Errorf("plan.md: %w", err)
	}
	var values map[string]yaml.Node
	if err := yaml.Unmarshal(block, &values); err != nil {
		return false, fmt.Errorf("plan.md: read frontmatter: %w", err)
	}
	if values["review"].Value != string(ReviewApproved) {
		return false, nil
	}
	if err := SetReview(dir, ReviewPending); err != nil {
		return false, err
	}
	return true, nil
}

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
	base := filepath.Base(path)
	tmp, err := os.CreateTemp(dir, base+"-*.tmp")
	if err != nil {
		return fmt.Errorf("write %s: %w", base, err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("write %s: %w", base, err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("write %s: %w", base, err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("write %s: %w", base, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("write %s: %w", base, err)
	}
	return nil
}
