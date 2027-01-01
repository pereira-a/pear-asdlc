package tui

import (
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
)

// screen is one screen of the stack in the root model.
type screen interface {
	update(msg tea.Msg) tea.Cmd
	view(width, height int) string
	keys() []key.Binding
	prompt() string
	typing() bool
}

// tasksMsg gives the tasks and the time of the read to every screen.
type tasksMsg struct {
	tasks []app.TaskSummary
	now   time.Time
}
