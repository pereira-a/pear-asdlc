package markdown_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/markdown"
)

func TestBlocks(t *testing.T) {
	t.Run("each block kind", func(t *testing.T) {
		text := "# Title\n\n" +
			"A paragraph\ncontinues here.\n\n" +
			"- item one\n  item continuation\n\n" +
			"```go\ncode line\n```\n\n" +
			"| A | B |\n|---|---|\n| 1 | 2 |\n"

		got := markdown.Blocks(text)

		require.Len(t, got, 5)
		assert.Equal(t, markdown.KindHeading, got[0].Kind)
		assert.Equal(t, 1, got[0].Level)
		assert.Equal(t, "Title", got[0].Text)

		assert.Equal(t, markdown.KindParagraph, got[1].Kind)
		assert.Equal(t, "A paragraph continues here.", got[1].Text)

		assert.Equal(t, markdown.KindListItem, got[2].Kind)
		assert.Equal(t, "-", got[2].Marker)
		assert.Equal(t, 0, got[2].Level)
		assert.Equal(t, "item one item continuation", got[2].Text)

		assert.Equal(t, markdown.KindCode, got[3].Kind)
		assert.Equal(t, "code line", got[3].Text)

		assert.Equal(t, markdown.KindTable, got[4].Kind)
		assert.Equal(t, []string{"A", "B"}, got[4].Columns)
		assert.Equal(t, [][]string{{"1", "2"}}, got[4].Rows)
	})

	t.Run("CRLF", func(t *testing.T) {
		got := markdown.Blocks("one\r\ntwo\r\n")
		require.Len(t, got, 1)
		assert.Equal(t, markdown.KindParagraph, got[0].Kind)
		assert.Equal(t, "one two", got[0].Text)
	})

	t.Run("escaped pipe", func(t *testing.T) {
		got := markdown.Blocks("| A | B |\n|---|---|\n| x \\| y | z |")
		require.Len(t, got, 1)
		assert.Equal(t, [][]string{{"x | y", "z"}}, got[0].Rows)
	})

	t.Run("pipe in a code span", func(t *testing.T) {
		got := markdown.Blocks("| A | B |\n|---|---|\n| `x|y` | z |")
		require.Len(t, got, 1)
		assert.Equal(t, [][]string{{"`x|y`", "z"}}, got[0].Rows)
	})

	t.Run("escaped pipe in a code span", func(t *testing.T) {
		got := markdown.Blocks("| A | B |\n|---|---|\n| `x\\|y` | z |")
		require.Len(t, got, 1)
		assert.Equal(t, [][]string{{"`x|y`", "z"}}, got[0].Rows)
	})

	t.Run("row with more cells", func(t *testing.T) {
		got := markdown.Blocks("| A | B |\n|---|---|\n| 1 | 2 | 3 |")
		require.Len(t, got, 1)
		assert.Equal(t, [][]string{{"1", "2", "3"}}, got[0].Rows)
	})

	t.Run("heading in a fence", func(t *testing.T) {
		got := markdown.Blocks("```\n## Example\n```")
		require.Len(t, got, 1)
		assert.Equal(t, markdown.KindCode, got[0].Kind)
		assert.Equal(t, "## Example", got[0].Text)
	})
}

func TestPlain(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "code span", in: "use `snake_case` here", want: "use snake_case here"},
		{name: "bold with stars", in: "**bold** text", want: "bold text"},
		{name: "bold with underscores", in: "__bold__ text", want: "bold text"},
		{name: "italic with star", in: "*italic* text", want: "italic text"},
		{name: "italic with underscore", in: "_italic_ text", want: "italic text"},
		{name: "strike", in: "~~gone~~ text", want: "gone text"},
		{name: "link", in: "[text](url)", want: "text (url)"},
		{name: "link with equal text and url", in: "[https://x](https://x)", want: "https://x"},
		{name: "autolink", in: "<https://x>", want: "https://x"},
		{name: "line break tag", in: "a<br>b", want: "a b"},
		{name: "backslash punctuation", in: "\\*stars\\*", want: "*stars*"},
		{name: "snake_case stays", in: "snake_case", want: "snake_case"},
		{name: "glob stays", in: "*.go", want: "*.go"},
		{name: "angle text stays", in: "<task-id>", want: "<task-id>"},
		{name: "opening after a letter stays", in: "a*b*", want: "a*b*"},
		{name: "space after opening stays", in: "* x*", want: "* x*"},
		{name: "space before closing stays", in: "*x *", want: "*x *"},
		{name: "mixed markers", in: "The **bold** and *it*", want: "The bold and it"},
		{name: "link after bracket", in: "[x] done, see [docs](u)", want: "[x] done, see docs (u)"},
		{name: "link after array index", in: "arr[0] and [docs](u)", want: "arr[0] and docs (u)"},
		{name: "emphasis across a code span", in: "**a `**` b**", want: "a ** b"},
		{name: "link with brackets in a label", in: "[a [b] c](u)", want: "a [b] c (u)"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, markdown.Plain(tc.in))
		})
	}
}

func TestIntro(t *testing.T) {
	t.Run("no heading", func(t *testing.T) {
		intro, headings := markdown.Intro("Just text.\n\nMore.")
		assert.Equal(t, "Just text.\n\nMore.", intro)
		assert.Empty(t, headings)
	})

	t.Run("two headings", func(t *testing.T) {
		intro, headings := markdown.Intro("Intro paragraph.\n\n### Detail one\n\nBody.\n\n### Detail two\n\nBody.")
		assert.Equal(t, "Intro paragraph.", intro)
		assert.Equal(t, []string{"Detail one", "Detail two"}, headings)
	})

	t.Run("heading in a fence", func(t *testing.T) {
		intro, headings := markdown.Intro("```\n### Not heading\n```\n\n### Real\n\nBody.")
		assert.Equal(t, "```\n### Not heading\n```", intro)
		assert.Equal(t, []string{"Real"}, headings)
	})
}
