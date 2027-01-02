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

func TestBlocksKeepText(t *testing.T) {
	paragraph := func(text string) markdown.Block {
		return markdown.Block{Kind: markdown.KindParagraph, Text: text}
	}
	cases := []struct {
		name string
		in   string
		want []markdown.Block
	}{
		{name: "dashes below a line", in: "Title\n---\nText", want: []markdown.Block{
			paragraph("Title"), paragraph("---"), paragraph("Text"),
		}},
		{name: "two dashes below a line", in: "Title\n--\nText", want: []markdown.Block{{
			Kind: markdown.KindTable, Columns: []string{"Title"}, Rows: [][]string{{"Text"}},
		}}},
		{name: "two dashes with a colon below a line", in: "Title\n:--\n", want: []markdown.Block{{
			Kind: markdown.KindTable, Columns: []string{"Title"},
		}}},
		{name: "indented line", in: "    indented", want: []markdown.Block{{
			Kind: markdown.KindCode, Text: "indented",
		}}},
		{name: "indented line after a paragraph", in: "Text\n    indented", want: []markdown.Block{
			paragraph("Text indented"),
		}},
		{name: "HTML comment", in: "<!-- note -->\nText", want: []markdown.Block{
			paragraph("<!-- note --> Text"),
		}},
		{name: "link definition", in: "[a]: https://example.com", want: []markdown.Block{
			paragraph("[a]: https://example.com"),
		}},
		{name: "quote", in: "> quote", want: []markdown.Block{paragraph("> quote")}},
		{name: "text below a table", in: "| A | B |\n|---|---|\n| 1 | 2 |\nMore text", want: []markdown.Block{{
			Kind: markdown.KindTable, Columns: []string{"A", "B"},
			Rows: [][]string{{"1", "2"}, {"More text"}},
		}}},
		{name: "row with one cell", in: "| A | B |\n|---|---|\n| 1 |", want: []markdown.Block{{
			Kind: markdown.KindTable, Columns: []string{"A", "B"}, Rows: [][]string{{"1"}},
		}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, markdown.Blocks(tc.in))
		})
	}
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
		{name: "star after a letter is emphasis", in: "a*b*", want: "ab"},
		{name: "space after opening stays", in: "* x*", want: "* x*"},
		{name: "space before closing stays", in: "*x *", want: "*x *"},
		{name: "mixed markers", in: "The **bold** and *it*", want: "The bold and it"},
		{name: "link after bracket", in: "[x] done, see [docs](u)", want: "[x] done, see docs (u)"},
		{name: "link after array index", in: "arr[0] and [docs](u)", want: "arr[0] and docs (u)"},
		{name: "emphasis across a code span", in: "**a `**` b**", want: "a ** b"},
		{name: "link with brackets in a label", in: "[a [b] c](u)", want: "a [b] c (u)"},
		{name: "indented text", in: "    indented", want: "indented"},
		{name: "indented text after a blank line", in: "a\n\n    b", want: "a\n\nb"},
		{name: "angle text with a branch name", in: "<branch>", want: "<branch>"},
		{name: "link definition stays", in: "[a]: url", want: "[a]: url"},
		{name: "heading marker stays", in: "# x", want: "# x"},
		{name: "escaped brackets in code spans", in: "`[` and `](`", want: "[ and ]("},
		{name: "stars between digits", in: "2*3*4", want: "234"},
		{name: "bold italic", in: "***x***", want: "x"},
		{name: "spaces in a code span", in: "` x `", want: "x"},
		{name: "link with a title", in: "[a](url \"title\")", want: "a (url)"},
		{name: "image", in: "![a](url)", want: "a (url)"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, markdown.Plain(tc.in))
		})
	}
}

func TestSections(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []markdown.Section
	}{
		{
			name: "heading with closing hashes",
			in:   "## Title ##\n\nText.",
			want: []markdown.Section{{
				Heading: "Title", Level: 2, Text: "Text.", Source: "## Title ##\n\nText.",
			}},
		},
		{
			name: "text above a heading with CRLF",
			in:   "Above.\r\n\r\n# Top\r\n\r\nText.",
			want: []markdown.Section{
				{Text: "Above.", Source: "Above."},
				{Heading: "Top", Level: 1, Text: "Text.", Source: "# Top\n\nText."},
			},
		},
		{
			name: "heading in a list item",
			in:   "## A\n\n- item\n\n  ## B\n\nEnd.",
			want: []markdown.Section{{
				Heading: "A", Level: 2, Text: "- item\n\n  ## B\n\nEnd.",
				Source: "## A\n\n- item\n\n  ## B\n\nEnd.",
			}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, markdown.Sections(tc.in, 2))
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

func TestSplitTables(t *testing.T) {
	table := markdown.Block{
		Kind: markdown.KindTable, Columns: []string{"A", "B"},
		Rows: [][]string{{"1", "2"}},
	}
	cases := []struct {
		name   string
		in     string
		rest   string
		tables []markdown.Block
	}{
		{
			name:   "text before and after a table",
			in:     "Before.\n\n| A | B |\n|---|---|\n| 1 | 2 |\n\nAfter.\n",
			rest:   "Before.\n\nAfter.",
			tables: []markdown.Block{table},
		},
		{
			name: "two tables",
			in: "| A | B |\n|---|---|\n| 1 | 2 |\n\nMiddle.\n\n" +
				"| C | D |\n|---|---|\n| 3 | 4 |\n",
			rest: "Middle.",
			tables: []markdown.Block{
				table,
				{Kind: markdown.KindTable, Columns: []string{"C", "D"}, Rows: [][]string{{"3", "4"}}},
			},
		},
		{
			name:   "table directly below a paragraph line",
			in:     "Text line\n| A | B |\n|---|---|\n| 1 | 2 |\n",
			rest:   "Text line",
			tables: []markdown.Block{table},
		},
		{
			name: "table in a code fence stays text",
			in:   "```\n| A | B |\n|---|---|\n| 1 | 2 |\n```\n",
			rest: "```\n| A | B |\n|---|---|\n| 1 | 2 |\n```",
		},
		{
			name: "table without rows stays text",
			in:   "| A | B |\n|---|---|\n",
			rest: "| A | B |\n|---|---|",
		},
		{
			name: "row with too many cells",
			in:   "| A | B |\n|---|---|\n| 1 | 2 | 3 |\n",
			rest: "",
			tables: []markdown.Block{{
				Kind: markdown.KindTable, Columns: []string{"A", "B"},
				Rows: [][]string{{"1", "2", "3"}},
			}},
		},
		{
			name:   "CRLF line ends",
			in:     "Before.\r\n\r\n| A | B |\r\n|---|---|\r\n| 1 | 2 |\r\n\r\nAfter.\r\n",
			rest:   "Before.\n\nAfter.",
			tables: []markdown.Block{table},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rest, tables := markdown.SplitTables(tc.in)
			assert.Equal(t, tc.rest, rest)
			assert.Equal(t, tc.tables, tables)
		})
	}
}
