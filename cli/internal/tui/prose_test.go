package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProse(t *testing.T) {
	t.Run("no OSC sequence", func(t *testing.T) {
		p := newProse(true)
		lines := p.block("See [the docs](https://example.com/docs) and https://example.org.", 80)
		require.NotEmpty(t, lines)
		for _, line := range lines {
			assert.NotContains(t, line, "\x1b]")
		}
		text := strings.Join(lines, "\n")
		assert.Contains(t, ansi.Strip(text), "the docs")
		assert.Contains(t, ansi.Strip(text), "https://example.com/docs")
	})

	t.Run("escaped input and placeholders stay plain text", func(t *testing.T) {
		p := newProse(true)
		text := strings.Join(p.block("\x1b[2J\x1b]52;c;abc\x07\n\nUse <task-id> here.", 80), "\n")
		plain := ansi.Strip(text)
		assert.NotContains(t, text, "\x1b[2J")
		assert.NotContains(t, text, "\x1b]52")
		assert.Contains(t, plain, "<task-id>")
		assert.Contains(t, plain, "here.")
	})

	t.Run("a long word is complete", func(t *testing.T) {
		word := strings.Repeat("a", 300)
		p := newProse(false)
		lines := p.block(word, 80)
		var got strings.Builder
		for _, line := range lines {
			got.WriteString(ansi.Strip(line))
		}
		assert.Equal(t, word, got.String())
	})

	t.Run("no color without color", func(t *testing.T) {
		p := newProse(false)
		text := strings.Join(p.block("# Title\n\nUse `code` and **bold** and *italic*.", 80), "\n")
		assert.NotRegexp(t, `\x1b\[(3[0-7]|9[0-7])(?:;|m)`, text)
		assert.Contains(t, ansi.Strip(text), "Title")
		assert.Contains(t, ansi.Strip(text), "code")
	})

	t.Run("code is cyan with color", func(t *testing.T) {
		p := newProse(true)
		text := strings.Join(p.block("Use `code` here.", 80), "\n")
		assert.Contains(t, text, "6")
		assert.Contains(t, ansi.Strip(text), "code")
	})

	t.Run("headings have no hashes and items use a dash", func(t *testing.T) {
		p := newProse(false)
		lines := p.block("# Heading\n\n## Next\n\n- one\n- two", 80)
		text := ansi.Strip(strings.Join(lines, "\n"))
		assert.Contains(t, text, "Heading")
		assert.NotContains(t, text, "#")
		assert.Contains(t, text, "- one")
	})

	t.Run("cells escape block starts", func(t *testing.T) {
		p := newProse(false)
		text := ansi.Strip(strings.Join(p.cell("# Title\n- item", 80), "\n"))
		assert.Contains(t, text, "# Title")
		assert.Contains(t, text, "- item")
	})

	t.Run("ordered list keeps the number and the dot", func(t *testing.T) {
		p := newProse(false)
		text := stripPlain(strings.Join(p.block("1. Run it.\n2. Stop it.", 80), "\n"))
		assert.Contains(t, text, "1. Run it.")
		assert.Contains(t, text, "2. Stop it.")
	})

	t.Run("task list keeps the boxes", func(t *testing.T) {
		p := newProse(false)
		text := stripPlain(strings.Join(p.block("- [x] done\n- [ ] open", 80), "\n"))
		assert.Contains(t, text, "[x] done")
		assert.Contains(t, text, "[ ] open")
	})

	t.Run("nested list keeps the level", func(t *testing.T) {
		p := newProse(false)
		text := stripPlain(strings.Join(p.block("- outer\n  - inner", 80), "\n"))
		assert.Contains(t, text, "outer")
		assert.Contains(t, text, "inner")
		assert.Contains(t, strings.Split(text, "\n")[1], "  - inner")
	})

	t.Run("empty line after a heading", func(t *testing.T) {
		p := newProse(false)
		lines := p.block("## Summary\n\nText.", 80)
		require.GreaterOrEqual(t, len(lines), 3)
		assert.Equal(t, "Summary", ansi.Strip(lines[0]))
		assert.Equal(t, "", ansi.Strip(lines[1]))
		assert.Equal(t, "Text.", ansi.Strip(lines[2]))
	})

	t.Run("link definition stays as text", func(t *testing.T) {
		p := newProse(false)
		text := stripPlain(strings.Join(p.block("See\n\n[ref]: http://x.y", 80), "\n"))
		assert.Contains(t, text, "[ref]: http://x.y")
	})

	t.Run("indented html has no visible backslash", func(t *testing.T) {
		p := newProse(false)
		text := stripPlain(strings.Join(p.block("  <div>", 80), "\n"))
		assert.Contains(t, text, "<div>")
		assert.NotContains(t, text, "\\")
	})

	t.Run("cache returns the same lines", func(t *testing.T) {
		p := newProse(false)
		one := p.block("Same text", 40)
		two := p.block("Same text", 40)
		require.NotEmpty(t, one)
		assert.Equal(t, one, two)
	})
}

func stripPlain(text string) string { return ansi.Strip(text) }
