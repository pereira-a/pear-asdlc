package tui

import (
	"context"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
)

func sampleSpecText() string {
	lines := []string{
		"# Headless PR phase",
		"",
		"The PR phase runs headless like the other phases. \x1b[31mpear\x1b[0m shows the prepared pull request, and I approve it or give feedback. After that, a second run opens it.",
		"",
	}
	for i := 1; i <= 40; i++ {
		lines = append(lines, fmt.Sprintf("- Requirement %02d", i))
	}
	return strings.Join(lines, "\n")
}

func specOverview() app.Overview {
	return app.Overview{
		ID:   "M9",
		Spec: app.Spec{Path: "/project/pear-asdlc/specs/M9.md", Name: "specs/M9.md", Text: sampleSpecText()},
	}
}

func newTestSpecScreen(width, height int, ov app.Overview, color bool) *specScreen {
	s := newSpecScreen(context.Background(), "/project/pear-asdlc", ov.ID, newStyles(color))
	s.update(tea.WindowSizeMsg{Width: width, Height: height})
	s.overview.tasks = sampleTasks(testNow)
	s.overview.now = testNow
	s.update(overviewMsg{owner: s.overview, ov: ov})
	return s
}

func newTestSpecRoot(t *testing.T, width, height int, ov app.Overview, st styles) *rootModel {
	t.Helper()
	m := newRoot(context.Background(), "/project/pear-asdlc", app.NewTaskList("/project/pear-asdlc"), st)
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	m.Update(readMsg{tasks: sampleTasks(testNow), at: testNow})
	s := newTestSpecScreen(width, height, ov, st.color)
	m.screens = append(m.screens, s)
	return m
}

func TestSpecScreens(t *testing.T) {
	cases := []struct {
		name   string
		width  int
		height int
		file   string
	}{
		{name: "120 by 34", width: 120, height: 34, file: "spec-120x34.txt"},
		{name: "80 by 24", width: 80, height: 24, file: "spec-80x24.txt"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newTestSpecRoot(t, tc.width, tc.height, specOverview(), newStyles(true))

			got := trimmedLines(ansi.Strip(m.View().Content))

			assert.Equal(t, readScreen(t, tc.file), got)
		})
	}
}

func TestSpecScreen(t *testing.T) {
	t.Run("each line is visible while you scroll", func(t *testing.T) {
		s := newTestSpecScreen(80, 24, specOverview(), false)
		require.NotEmpty(t, s.lines)
		visible := map[string]bool{}
		last := -1
		for {
			body := ansi.Strip(s.view(80, s.bodyHeight()))
			for line := range strings.SplitSeq(body, "\n") {
				line = strings.TrimRight(strings.ReplaceAll(line, "┃", ""), " ")
				visible[line] = true
			}
			if s.offset == last {
				break
			}
			last = s.offset
			s.handleKey(keyCode(tea.KeyDown))
		}
		for _, line := range s.lines {
			plain := ansi.Strip(line)
			assert.True(t, visible[strings.TrimRight(plain, " ")], "line %q was not visible", line)
		}
	})

	t.Run("scroll bar follows offset", func(t *testing.T) {
		s := newTestSpecScreen(80, 24, specOverview(), false)
		first := strings.Split(s.view(80, s.bodyHeight()), "\n")
		assert.True(t, strings.HasSuffix(first[0], "┃"), "bar starts at the top")

		s.scroll(1000)
		require.Greater(t, s.offset, 0)
		last := strings.Split(s.view(80, s.bodyHeight()), "\n")
		assert.False(t, strings.Contains(last[0], "┃"), "bar leaves the top")
		assert.True(t, strings.HasSuffix(last[len(last)-1], "┃"), "bar reaches the bottom")
	})

	t.Run("frontmatter stays as a code block", func(t *testing.T) {
		ov := specOverview()
		ov.Spec.Text = "---\nstatus: open\ndescription: Retry\n---\n\n# Title\n\nText."
		s := newTestSpecScreen(80, 24, ov, false)
		body := ansi.Strip(s.view(80, s.bodyHeight()))
		assert.Contains(t, body, "status: open")
		assert.Contains(t, body, "description: Retry")
		assert.Contains(t, body, "Title")
		assert.Contains(t, body, "Text.")
	})

	t.Run("no escape code and no U+009B", func(t *testing.T) {
		ov := specOverview()
		ov.Spec.Text = "\x1b[31mred\x1b[0m \u009b[31mblue\nnext"
		s := newTestSpecScreen(80, 24, ov, false)
		body := s.view(80, s.bodyHeight())
		assert.NotContains(t, body, "\x1b")
		assert.NotContains(t, body, "\u009b")
		assert.Contains(t, body, "red")
		assert.Contains(t, body, "blue")
		assert.Contains(t, body, "next")
	})

	t.Run("esc goes back to the row Spec", func(t *testing.T) {
		ov := overviewPR()
		ov.Spec.Text = "spec text"
		m := newTestOverviewRoot(t, 80, 24, ov, newStyles(false))
		overview := m.topScreen().(*overviewScreen)
		selectOverviewRow(t, overview, "spec")

		_, cmd := m.Update(keyCode(tea.KeyEnter))
		require.NotNil(t, cmd)
		m.Update(cmd())
		require.Len(t, m.screens, 3)

		m.Update(keyCode(tea.KeyEsc))
		require.Len(t, m.screens, 2)
		assert.Equal(t, overview, m.topScreen())
		assert.Equal(t, "spec", overview.currentRow().id)
	})

	t.Run("copy and long path in the header", func(t *testing.T) {
		ov := specOverview()
		ov.Spec.Copy = true
		s := newTestSpecScreen(80, 24, ov, false)
		assert.Equal(t, "specs/M9.md (copy)", s.header(80).file)

		long := "a/" + strings.Repeat("very-long-folder/", 10) + "spec.md"
		ov.Spec = app.Spec{Path: "/x", Name: long, Text: "text"}
		s = newTestSpecScreen(80, 24, ov, false)
		got := s.header(80).file
		assert.LessOrEqual(t, ansi.StringWidth(got), 80-8-2-3)
		assert.True(t, strings.HasPrefix(got, "…"))
		assert.True(t, strings.HasSuffix(got, "spec.md"))
	})

	t.Run("new content and offset in its limits", func(t *testing.T) {
		ov := specOverview()
		ov.Spec.Text = "old text\nline two\nline three"
		s := newTestSpecScreen(80, 24, ov, false)
		assert.Contains(t, s.view(80, s.bodyHeight()), "old text")

		s.offset = 100
		next := ov
		next.Spec.Text = "new text"
		s.update(overviewMsg{owner: s.overview, ov: next})
		body := s.view(80, s.bodyHeight())
		assert.Contains(t, body, "new text")
		assert.NotContains(t, body, "old text")
		assert.Equal(t, 0, s.offset)
	})
}
