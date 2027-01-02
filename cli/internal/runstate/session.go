package runstate

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/pereira-a/pear-asdlc/cli/internal/atomicfile"
)

// The values of Session.Result.
const (
	SessionFinished = "finished"
	SessionFailed   = "failed"
	SessionStopped  = "stopped"
)

// Session is the small record of one agent session, stored next to its log.
type Session struct {
	Phase            string            `json:"phase"`
	Why              string            `json:"why"`
	Model            string            `json:"model"`
	StartedAt        time.Time         `json:"started_at"`
	EndedAt          time.Time         `json:"ended_at,omitzero"`
	Result           string            `json:"result,omitempty"`
	Reason           string            `json:"reason,omitempty"`
	Feedback         string            `json:"feedback,omitempty"`
	Version          int               `json:"version,omitempty"`
	Fingerprints     map[string]string `json:"fingerprints"`
	FingerprintAfter string            `json:"fingerprint_after,omitempty"`
	Commits          []SessionCommit   `json:"commits,omitzero"`
}

// SessionCommit is one commit made or observed during a session.
type SessionCommit struct {
	Hash  string `json:"hash"`
	Agent bool   `json:"agent"`
}

// SessionPath returns the path of the session file for the log at logPath.
func SessionPath(logPath string) string {
	return strings.TrimSuffix(logPath, ".jsonl") + ".json"
}

// ReadSession returns the session in path. A missing or invalid file gives
// false and no error.
func ReadSession(path string) (Session, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Session{}, false, nil
	}
	if err != nil {
		return Session{}, false, fmt.Errorf("read %s: %w", path, err)
	}
	var session Session
	if err := json.Unmarshal(data, &session); err != nil {
		return Session{}, false, nil
	}
	return session, true, nil
}

// WriteSession writes session to the file at path through a temporary file and
// a rename. It creates the folder when it is missing.
func WriteSession(path string, session Session) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create session folder for %s: %w", path, err)
	}
	session.StartedAt = session.StartedAt.UTC()
	if !session.EndedAt.IsZero() {
		session.EndedAt = session.EndedAt.UTC()
	}
	if session.Fingerprints == nil {
		session.Fingerprints = map[string]string{}
	}
	data, err := json.MarshalIndent(session, "", "  ")
	if err != nil {
		return fmt.Errorf("write %s: %w", filepath.Base(path), err)
	}
	data = append(data, '\n')
	if err := atomicfile.Write(path, data); err != nil {
		return fmt.Errorf("write %s: %w", filepath.Base(path), err)
	}
	return nil
}

// SessionFiles returns the paths of the session files in the logs folder of
// dir, sorted by name. It ignores live output files.
func SessionFiles(dir string) ([]string, error) {
	logDir := filepath.Join(dir, "logs")
	entries, err := os.ReadDir(logDir)
	if err != nil {
		return nil, fmt.Errorf("read log folder %s: %w", logDir, err)
	}
	var paths []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".live.json") {
			continue
		}
		paths = append(paths, filepath.Join(logDir, name))
	}
	return paths, nil
}

// Sessions returns all sessions of the task in dir, sorted by start. It reads
// only the session files, not their live tool output, and skips a file that is
// not valid JSON. It creates the logs folder when it is missing.
func Sessions(dir string) ([]Session, error) {
	logDir := filepath.Join(dir, "logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return nil, fmt.Errorf("create log folder %s: %w", logDir, err)
	}
	paths, err := SessionFiles(dir)
	if err != nil {
		return nil, err
	}
	type namedSession struct {
		name    string
		session Session
	}
	var found []namedSession
	for _, path := range paths {
		session, ok, err := ReadSession(path)
		if err != nil {
			return nil, err
		}
		if ok {
			found = append(found, namedSession{name: filepath.Base(path), session: session})
		}
	}
	slices.SortStableFunc(found, func(a, b namedSession) int {
		if c := a.session.StartedAt.Compare(b.session.StartedAt); c != 0 {
			return c
		}
		return cmp.Compare(a.name, b.name)
	})
	sessions := make([]Session, 0, len(found))
	for _, item := range found {
		sessions = append(sessions, item.session)
	}
	return sessions, nil
}
