package artifact

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

// FindRoot returns the nearest folder, from start up, that contains .git as a folder or a file.
func FindRoot(start string) (string, error) {
	abs, err := filepath.Abs(start)
	if err != nil {
		return "", fmt.Errorf("find root from %s: %w", start, err)
	}
	dir := abs
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("find project root: no .git in %s or its parents", abs)
		}
		dir = parent
	}
}

// taskIDPattern is the allowed form of a task ID.
var taskIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// validateTaskID rejects a task ID that is not of the allowed form.
func validateTaskID(taskID string) error {
	if !taskIDPattern.MatchString(taskID) {
		return fmt.Errorf("invalid task ID %q", taskID)
	}
	return nil
}

// CreateTaskDir creates the folder of a task under root and returns its path.
// It rejects a task ID that does not match the allowed form.
func CreateTaskDir(root, taskID string) (string, error) {
	if err := validateTaskID(taskID); err != nil {
		return "", err
	}
	dir := filepath.Join(root, ".agents", "work", taskID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create task folder %s: %w", dir, err)
	}
	return dir, nil
}

// TaskDir returns the folder of a task under root.
// It rejects a task ID that does not match the allowed form.
func TaskDir(root, taskID string) (string, error) {
	if err := validateTaskID(taskID); err != nil {
		return "", err
	}
	dir := filepath.Join(root, ".agents", "work", taskID)
	info, err := os.Stat(dir)
	if err != nil {
		return "", fmt.Errorf("task folder %s: %w", dir, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("task folder %s is not a directory", dir)
	}
	return dir, nil
}
