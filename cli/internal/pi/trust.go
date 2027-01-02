package pi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// TrustOption returns the pi argument for the project trust saved for folder:
// "--approve", "--no-approve", or "" when there is no decision. data is the
// content of pi's trust file.
func TrustOption(data []byte, folder string) (string, error) {
	var entries map[string]*bool
	if err := json.Unmarshal(data, &entries); err != nil {
		return "", err
	}
	if entries == nil {
		return "", errors.New("trust file is not a JSON object")
	}
	byFolder := make(map[string]*bool, len(entries))
	for dir, value := range entries {
		byFolder[filepath.Clean(dir)] = value
	}
	dir := filepath.Clean(folder)
	for {
		if value, ok := byFolder[dir]; ok && value != nil {
			if *value {
				return "--approve", nil
			}
			return "--no-approve", nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", nil
		}
		dir = parent
	}
}

// ReadTrust reads pi's trust decision for folder from ~/.pi/agent/trust.json.
// A missing file gives no decision and no error.
func ReadTrust(folder string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home folder: %w", err)
	}
	path := filepath.Join(home, ".pi", "agent", "trust.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	resolved, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", folder, err)
	}
	option, err := TrustOption(data, resolved)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	return option, nil
}
