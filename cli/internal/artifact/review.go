package artifact

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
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
	fm, err := NewFrontmatter(data)
	if err != nil {
		return false, fmt.Errorf("plan.md: %w", err)
	}
	if fm.Value(fieldReview) != string(ReviewApproved) {
		return false, nil
	}
	if err := SetReview(dir, ReviewPending); err != nil {
		return false, err
	}
	return true, nil
}

// SetReview writes the review field in plan.md in dir. It edits only the line
// of the field, because writing the YAML again would lose comments and field
// order, and writes the file with a temporary file and a rename.
func SetReview(dir string, review Review) error {
	path := filepath.Join(dir, "plan.md")
	return updateFields(dir, path, []Field{{Name: fieldReview, Value: string(review)}}, false)
}

// updateFields writes the fields in the file at path and checks the result.
// It changes only the lines of the fields that it writes. A missing field is
// added before the closing delimiter when insertMissing is true.
func updateFields(dir, path string, updates []Field, insertMissing bool) error {
	file := filepath.Base(path)
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	fm, err := NewFrontmatter(data)
	if err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	updated, err := fm.Update(updates, insertMissing)
	if err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	if err := verifyFields(updated, updates); err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	return writeFile(dir, path, updated)
}

// verifyFields parses updated data again and checks that each update took effect.
func verifyFields(data []byte, updates []Field) error {
	fm, err := NewFrontmatter(data)
	if err != nil {
		return err
	}
	for _, update := range updates {
		if got := fm.Value(update.Name); got != update.Value {
			return fmt.Errorf("field %q: value %q after the write, want %q",
				update.Name, got, update.Value)
		}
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
