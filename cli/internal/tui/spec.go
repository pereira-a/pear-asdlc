package tui

import (
	"context"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// specScreen shows the text of the spec file of a task.
type specScreen struct {
	styles   styles
	overview *overviewScreen
	prose    *prose
	lines    []string
	text     string
	width    int
	offset   int
}

// newSpecScreen returns the spec screen of one task.
func newSpecScreen(ctx context.Context, root, id string, st styles) *specScreen {
	return &specScreen{
		styles: st, overview: newOverviewScreen(ctx, root, id, st),
		prose: newProse(st.color),
	}
}

// update handles one message of the spec screen.
func (m *specScreen) update(msg tea.Msg) tea.Cmd {
	if press, ok := msg.(tea.KeyPressMsg); ok {
		return m.handleKey(press)
	}
	cmd := m.overview.update(msg)
	m.refresh()
	return cmd
}

// refresh renders the text again only for new text or a new width.
func (m *specScreen) refresh() {
	width := max(m.overview.width-1, 1)
	text := cleanText(m.overview.ov.Spec.Text)
	if text != m.text || width != m.width || m.lines == nil {
		m.text = text
		m.width = width
		m.lines = m.prose.block(fenceFrontmatter(text), width)
	}
	maxOffset := max(len(m.lines)-m.bodyHeight(), 0)
	m.offset = clampOffset(m.offset, maxOffset)
}

// fenceFrontmatter puts a frontmatter block into a code fence, so that its
// lines stay as they are.
func fenceFrontmatter(text string) string {
	lines := strings.Split(text, "\n")
	if len(lines) < 2 || strings.TrimSpace(lines[0]) != "---" {
		return text
	}
	end := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		return text
	}
	var b strings.Builder
	b.WriteString("```\n")
	for _, line := range lines[:end+1] {
		b.WriteString(line)
		b.WriteString("\n")
	}
	b.WriteString("```")
	if end+1 < len(lines) {
		b.WriteString("\n")
		b.WriteString(strings.Join(lines[end+1:], "\n"))
	}
	return b.String()
}

// handleKey handles one key press of the spec screen.
func (m *specScreen) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "up", "k":
		m.scroll(-1)
	case keyDown, "j":
		m.scroll(1)
	case keyPgUp:
		m.scroll(-m.bodyHeight())
	case keyPgDown:
		m.scroll(m.bodyHeight())
	case keyEnter, keyRight, "l":
		return noticeCmd("There is nothing to open here yet.")
	case "o":
		if m.overview.ov.Spec.Path == "" {
			if m.overview.ov.Spec.Problem != "" {
				return noticeCmd(m.overview.ov.Spec.Problem)
			}
			return noticeCmd("There is no file to open here.")
		}
		return openFile(m.overview.ctx, m.overview.ov.Spec.Path)
	case "w":
		task, notice := nextTask(m.overview.tasks, m.overview.id, false)
		if notice != "" {
			return noticeCmd(notice)
		}
		return openTaskCmd(task.ID)
	case "q", "/":
		return noticeCmd("This key works only in the task list.")
	}
	return nil
}

// scroll moves the offset by a number of lines within its limits.
func (m *specScreen) scroll(delta int) {
	maxOffset := max(len(m.lines)-m.bodyHeight(), 0)
	m.offset = clampOffset(m.offset+delta, maxOffset)
}

// header returns the task and the path of the spec file.
func (m *specScreen) header(width int) header {
	task := m.overview.ov.ID
	if task == "" {
		task = m.overview.id
	}
	task = cleanText(task)
	file := cleanText(m.overview.ov.Spec.Name)
	if m.overview.ov.Spec.Copy {
		file += " (copy)"
	}
	available := max(width-8-ansi.StringWidth(task)-3, 1)
	if ansi.StringWidth(file) > available {
		remove := ansi.StringWidth(file) - available + 1
		file = ansi.TruncateLeft(file, remove, "…")
	}
	return header{task: task, file: file}
}

// keys returns the key bindings of the last row.
func (m *specScreen) keys() []key.Binding {
	return []key.Binding{
		key.NewBinding(key.WithKeys("up", "k", "down", "j"), key.WithHelp("↑↓", "scroll")),
		key.NewBinding(key.WithKeys("pgup", "pgdown"), key.WithHelp("pgup pgdn", "page")),
		key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "editor")),
		key.NewBinding(key.WithKeys(keyEsc), key.WithHelp(keyEsc, "back")),
		key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "keys")),
	}
}

// prompt returns an empty prompt.
func (m *specScreen) prompt() string { return "" }

// typing reports that the spec screen has no text input.
func (m *specScreen) typing() bool { return false }

// bodyHeight returns the number of lines in the body.
func (m *specScreen) bodyHeight() int {
	return max(m.overview.height-5, 1)
}

// view renders the visible lines of the spec.
func (m *specScreen) view(width, height int) string {
	if height <= 0 {
		return ""
	}
	m.refresh()
	maxOffset := max(len(m.lines)-height, 0)
	offset := clampOffset(m.offset, maxOffset)
	barStart, barEnd := scrollBarBounds(len(m.lines), height, offset)
	out := make([]string, 0, height)
	for i := range height {
		index := offset + i
		line := ""
		if index >= 0 && index < len(m.lines) {
			line = m.lines[index]
		}
		if i >= barStart && i < barEnd {
			target := max(width-1, 0)
			if ansi.StringWidth(line) > target {
				line = ansi.Truncate(line, target, "")
			}
			if pad := target - ansi.StringWidth(line); pad > 0 {
				line += strings.Repeat(" ", pad)
			}
			line += "┃"
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}
