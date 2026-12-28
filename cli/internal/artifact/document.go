package artifact

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Document is one artifact file of a task.
type Document struct {
	phase  Phase
	file   string
	data   []byte
	exists bool
	fields *fields
}

// Documents holds the documents of the six phases of a task.
type Documents map[Phase]*Document

// ReadDocuments reads the artifacts in a task folder. It returns a Document for
// each of the six phases, also when the file does not exist. It returns an
// error only when a file exists and pear cannot read it.
func ReadDocuments(dir string) (Documents, error) {
	docs := Documents{}
	phases := []Phase{
		PhaseIngest, PhaseResearch, PhasePlan,
		PhaseImplement, PhaseVerify, PhasePR,
	}
	taskID := filepath.Base(filepath.Clean(dir))
	var errs []error
	for _, phase := range phases {
		file := string(phase) + ".md"
		doc := &Document{phase: phase, file: file}
		path := filepath.Join(dir, file)
		data, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			docs[phase] = doc
			continue
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("read %s: %w", path, err))
			docs[phase] = doc
			continue
		}
		f, err := newFields(file, taskID, string(phase), data)
		if err != nil {
			errs = append(errs, err)
			docs[phase] = doc
			continue
		}
		doc.data = data
		doc.exists = true
		doc.fields = f
		docs[phase] = doc
	}
	if len(errs) > 0 {
		return docs, errors.Join(errs...)
	}
	return docs, nil
}

// Text returns the text of a section and why pear cannot read the section.
func (d *Document) Text(heading string) (text, problem string) {
	if d == nil || !d.exists {
		name := "unknown.md"
		if d != nil {
			name = d.file
		}
		return "", name + " does not exist"
	}
	if !sectionExists(d.data, heading) {
		return "", fmt.Sprintf("%s has no section %q", d.file, heading)
	}
	return Section(d.data, heading), ""
}

// sectionExists reports whether data has the second-level heading outside a fence.
func sectionExists(data []byte, heading string) bool {
	lines := strings.Split(string(data), "\n")
	inFence := false
	var fenceCh byte
	fenceLen := 0
	for _, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		if inFence {
			if sectionFenceEnd(line, fenceCh, fenceLen) {
				inFence = false
			}
			continue
		}
		if ch, n, ok := sectionFenceStart(line); ok {
			inFence = true
			fenceCh = ch
			fenceLen = n
			continue
		}
		if line == "## "+heading {
			return true
		}
	}
	return false
}
