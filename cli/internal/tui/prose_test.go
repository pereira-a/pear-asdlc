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

	t.Run("cache returns the same lines", func(t *testing.T) {
		p := newProse(false)
		one := p.block("Same text", 40)
		two := p.block("Same text", 40)
		require.NotEmpty(t, one)
		assert.Equal(t, one, two)
	})
}
