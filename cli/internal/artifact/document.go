package artifact

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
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

// TextSection is one heading and the text below it.
type TextSection struct {
	Heading string
	Text    string
}

// Title returns the value of the task_title field, or an empty text when the
// field or the file does not exist.
func (d *Document) Title() string {
	if !d.exists || d.fields == nil || d.fields.fm == nil {
		return ""
	}
	return d.fields.fm.Value("task_title")
}

// Exists reports whether the file of the document exists.
func (d *Document) Exists() bool {
	return d.exists
}

// Phase returns the phase of the document.
func (d *Document) Phase() Phase {
	return d.phase
}

// Body returns the text after the frontmatter block, or the whole text when
// the frontmatter is absent or unfinished.
func (d *Document) Body() string {
	return bodyText(d.data)
}

// Fields returns the frontmatter fields in file order.
func (d *Document) Fields() []Field {
	if d.fields == nil {
		return nil
	}
	return slices.Clone(d.fields.fm.Order)
}

// Sections returns the sections of the document in file order.
func (d *Document) Sections() []TextSection {
	if !d.exists {
		return nil
	}
	var sections []TextSection
	for _, section := range documentSections(d.data) {
		sections = append(sections, TextSection{Heading: section.Heading, Text: section.Text})
	}
	return sections
}

// ReadDocuments reads the artifacts in a task folder. It returns a Document for
// each of the six phases, also when the file does not exist. It returns an
// error only when a file exists and pear cannot read it.
func ReadDocuments(dir string) (Documents, error) {
	docs := Documents{}
	taskID := filepath.Base(filepath.Clean(dir))
	var errs []error
	for _, phase := range Phases() {
		file := phase.File()
		doc := &Document{phase: phase, file: file}
		path := filepath.Join(dir, file)
		data, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			docs[phase] = doc
			continue
		}
		if err != nil {
			errs = append(errs, &FileError{File: file, Err: fmt.Errorf("read %s: %w", path, err)})
			docs[phase] = doc
			continue
		}
		f, err := newFields(file, taskID, string(phase), data)
		if err != nil {
			errs = append(errs, &FileError{File: file, Err: err})
			docs[phase] = doc
			continue
		}
		doc.data = data
		doc.exists = true
		doc.fields = f
		docs[phase] = doc
	}
	return docs, errors.Join(errs...)
}

// Count returns the value of a whole-number frontmatter field. A missing field is 0.
func (d *Document) Count(name string) (int, error) {
	if d.fields == nil || d.fields.fm == nil {
		return 0, nil
	}
	if _, ok := d.fields.fm.Values[name]; !ok {
		return 0, nil
	}
	f := *d.fields
	f.errs = nil
	n, ok := f.integer(name, 0, true)
	if !ok {
		return 0, errors.Join(f.errs...)
	}
	return n, nil
}

// Text returns the text of a section and why pear cannot read the section.
func (d *Document) Text(heading string) (text string, err error) {
	if !d.exists {
		return "", fmt.Errorf("%s does not exist", d.file)
	}
	text, ok := findSection(d.data, heading)
	if !ok {
		return "", fmt.Errorf("%s has no section %q", d.file, heading)
	}
	return text, nil
}
