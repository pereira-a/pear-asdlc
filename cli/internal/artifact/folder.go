package artifact

import (
	"fmt"
	"os"
	"path/filepath"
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

// TaskDir returns the folder of a task under root.
// It rejects a task ID that leaves the work folder.
func TaskDir(root, taskID string) (string, error) {
	if !filepath.IsLocal(taskID) || filepath.Base(taskID) != taskID || taskID == "." {
		return "", fmt.Errorf("invalid task ID %q", taskID)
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
