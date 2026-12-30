package pi

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// ErrSessionNotFound is returned when pi cannot find the session to continue.
var ErrSessionNotFound = errors.New("pi session not found")

// SavedSession is the last session of a phase found in the logs.
type SavedSession struct {
	ID      string
	LastRun time.Time
}

// LastSession returns the ID and modification time of the newest log of phase
// in logDir that starts with a session header. A missing folder or no match
// gives an empty SavedSession and no error.
func LastSession(logDir, phase string) (SavedSession, error) {
	entries, err := os.ReadDir(logDir)
	if errors.Is(err, fs.ErrNotExist) {
		return SavedSession{}, nil
	}
	if err != nil {
		return SavedSession{}, fmt.Errorf("read log folder %s: %w", logDir, err)
	}
	prefix := phase + "-"
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, prefix) && strings.HasSuffix(name, ".jsonl") {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	for _, name := range slices.Backward(names) {
		path := filepath.Join(logDir, name)
		id, err := firstSessionID(path)
		if err != nil {
			return SavedSession{}, err
		}
		if id == "" {
			continue
		}
		info, err := os.Stat(path)
		if err != nil {
			return SavedSession{}, fmt.Errorf("stat log %s: %w", path, err)
		}
		return SavedSession{ID: id, LastRun: info.ModTime()}, nil
	}
	return SavedSession{}, nil
}

// firstSessionID returns the id of the session header in the first line of a log.
func firstSessionID(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("read log %s: %w", path, err)
	}
	defer func() { _ = file.Close() }()
	line, err := bufio.NewReader(file).ReadBytes('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read log %s: %w", path, err)
	}
	var header struct {
		Type string `json:"type"`
		ID   string `json:"id"`
	}
	if len(line) == 0 || json.Unmarshal(line, &header) != nil {
		return "", nil
	}
	if header.Type != "session" {
		return "", nil
	}
	return header.ID, nil
}
