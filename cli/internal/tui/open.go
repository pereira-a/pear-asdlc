package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/browser"
	"github.com/pereira-a/pear-asdlc/cli/internal/editor"
)

// openTaskMsg asks the root to open the overview of a task.
type openTaskMsg struct{ id string }

// openPhaseMsg asks the root to open the phase screen of a task.
type openPhaseMsg struct {
	phase    artifact.Phase
	item     string
	key      string
	allNeeds bool
}

// openPhaseCmd returns a command that opens one phase of the current task.
func openPhaseCmd(phase artifact.Phase, item string) tea.Cmd {
	return func() tea.Msg { return openPhaseMsg{phase: phase, item: item} }
}

// openPhaseNodeCmd returns a command that opens a phase at one node key.
func openPhaseNodeCmd(phase artifact.Phase, key string) tea.Cmd {
	return func() tea.Msg { return openPhaseMsg{phase: phase, key: key} }
}

// openPhaseNeedsCmd returns a command that opens a phase with its sections
// that need the user open.
func openPhaseNeedsCmd(phase artifact.Phase) tea.Cmd {
	return func() tea.Msg { return openPhaseMsg{phase: phase, allNeeds: true} }
}

// openSpecMsg asks the root to open the spec screen of a task.
type openSpecMsg struct {
	id string
	ov app.Overview
}

// overviewMsg carries the result of one overview read.
type overviewMsg struct {
	owner *overviewScreen
	ov    app.Overview
	err   error
}

// editorMsg reports that the editor closed.
type editorMsg struct{ err error }

// openTaskCmd returns a command that opens the overview of a task.
func openTaskCmd(id string) tea.Cmd {
	return func() tea.Msg { return openTaskMsg{id: id} }
}

// openSpecCmd returns a command that opens the spec screen of a task.
func openSpecCmd(id string, ov app.Overview) tea.Cmd {
	return func() tea.Msg { return openSpecMsg{id: id, ov: ov} }
}

// openFile opens path in the editor of the user.
func openFile(ctx context.Context, path string) tea.Cmd {
	cmd, err := editor.Command(ctx, path)
	if err != nil {
		return func() tea.Msg { return editorMsg{err: err} }
	}
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		return editorMsg{err: err}
	})
}

// openLink opens a web link in the browser of the user.
func openLink(ctx context.Context, link string) tea.Cmd {
	return func() tea.Msg {
		if err := browser.Open(ctx, link); err != nil {
			return noticeMsg{text: err.Error()}
		}
		return nil
	}
}

// nextTask returns the next task that needs the user. For the list it starts
// at the cursor task when that task needs the user. For an open task it starts
// after the current task and then starts at the first task again.
func nextTask(tasks []app.TaskSummary, currentID string, inList bool) (app.TaskSummary, string) {
	if inList {
		return nextTaskInList(tasks, currentID)
	}
	return nextTaskAfter(tasks, currentID)
}

// nextTaskInList returns the cursor task when it needs the user, or the first one that does.
func nextTaskInList(tasks []app.TaskSummary, currentID string) (app.TaskSummary, string) {
	for _, task := range tasks {
		if task.ID == currentID {
			if task.Group == app.GroupNeedsYou {
				return task, ""
			}
			break
		}
	}
	needs := tasksInGroup(tasks, app.GroupNeedsYou)
	if len(needs) == 0 {
		return app.TaskSummary{}, noticeNoTask
	}
	return needs[0], ""
}

// nextTaskAfter returns the next task that needs the user after the current task.
func nextTaskAfter(tasks []app.TaskSummary, currentID string) (app.TaskSummary, string) {
	needs := tasksInGroup(tasks, app.GroupNeedsYou)
	if len(needs) == 0 {
		return app.TaskSummary{}, noticeNoTask
	}
	if len(needs) == 1 && needs[0].ID == currentID {
		return app.TaskSummary{}, "No other task needs you."
	}
	start := 0
	for i, task := range tasks {
		if task.ID == currentID {
			start = i + 1
			break
		}
	}
	for offset := range len(tasks) {
		task := tasks[(start+offset)%len(tasks)]
		if task.ID != currentID && task.Group == app.GroupNeedsYou {
			return task, ""
		}
	}
	return app.TaskSummary{}, noticeNoTask
}
