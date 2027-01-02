package tui

import (
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
)

// The keys and row actions shared by more than one place.
const (
	keyDown          = "down"
	keyEnter         = "enter"
	keyPgUp          = "pgup"
	keyPgDown        = "pgdown"
	keyRight         = "right"
	keyLeft          = "left"
	actionLink       = "link"
	actionSpec       = "spec"
	actionPhase      = "phase"
	actionItem       = "item"
	actionMore       = "more"
	actionWorktree   = "worktree"
	idWorktree       = "worktree"
	idWorktreeFolder = "worktree-folder"
	noticeNoTask     = "No task needs you."

	// overviewSelected names the overview row in a sidebar or header line.
	overviewSelected = "overview"
	// threeSpaces separates parts of a line with a wider gap.
	threeSpaces = "   "
)

// header holds the texts of the first lines of a screen.
type header struct {
	task   string
	title  string
	file   string
	phase  string
	phases string
	gap    string
}

// screen is one screen of the stack in the root model.
type screen interface {
	update(msg tea.Msg) tea.Cmd
	view(width, height int) string
	header(width int) header
	keys() []key.Binding
	prompt() string
	typing() bool
}

// tasksMsg gives the tasks and the time of the read to every screen.
type tasksMsg struct {
	tasks []app.TaskSummary
	now   time.Time
}

// noticeMsg asks the root to show a text in the last row.
type noticeMsg struct{ text string }

// noticeCmd returns a command that sends a notice to the root.
func noticeCmd(text string) tea.Cmd {
	return func() tea.Msg { return noticeMsg{text: text} }
}
