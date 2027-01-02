// Package gateview chooses what each gate and pear show shows.
package gateview

import (
	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

// The titles of the groups that appear more than once in a view.
const (
	titleBlockers    = "Blockers"
	titleNotes       = "Notes"
	titleDescription = "Description"
)

// View is what one gate shows.
type View struct {
	Title    string // first line of a pear show view
	Summary  string
	Reason   string
	Warnings []string // count problems
	Fields   []Group  // frontmatter groups before Needs
	Needs    []Group  // what needs the user
	More     []Group  // what helps the user to decide
	Artifact string   // path of the artifact, or ""
}

// Group is one titled group of a view.
type Group struct {
	Title      string
	Agent      bool   // the text comes from an artifact and is Markdown
	Text       string // prose
	Entries    []Entry
	LongFields bool   // the fields of the entries are long text
	Note       string // pear text at the end of the group
	Problem    string // why pear cannot read the section, or ""
	Raw        string // original text of that section
	Noun       string // the name of one entry, or "" for "item"
}

// Entry is one item of a group.
type Entry struct {
	ID     string
	Text   string
	Fields []Field
}

// Field is one labelled value of an entry.
type Field struct{ Label, Text string }

// Author is who wrote a commit: the agent, the user or unknown.
type Author string

// The commit authors.
const (
	AuthorAgent   Author = "agent"
	AuthorYou     Author = "you"
	AuthorUnknown Author = "unknown"
)

// Commit is one task commit shown at the final review.
type Commit struct {
	Hash, Subject string
	Author        Author
	Verified      bool
}

// Input is the data that Build needs.
type Input struct {
	Dir       string
	Task      artifact.Task
	Action    pipeline.Action
	Documents artifact.Documents
	Commits   []Commit
}
