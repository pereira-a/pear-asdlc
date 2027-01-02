package markdown_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pereira-a/pear-asdlc/cli/internal/markdown"
)

func TestEscapeHTML(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "placeholder", in: "<task-id> and <branch>", want: `\<task-id> and \<branch>`},
		{name: "line breaks stay", in: "a<br>b<br/>c<br />d", want: "a<br>b<br/>c<br />d"},
		{name: "code stays", in: "`<task-id>` and\n\n```\n<div>\n```", want: "`<task-id>` and\n\n```\n<div>\n```"},
		{name: "html block", in: "<div>\n<span>x</span>\n</div>", want: "\\<div>\n\\<span>x\\</span>\n\\</div>"},
		{name: "comment", in: "<!-- note -->", want: `\<!-- note -->`},
		{name: "indented html", in: "  <div>\n  text\n  </div>", want: "  \\<div>\n  text\n  \\</div>"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, markdown.EscapeHTML(tc.in))
		})
	}
}

func TestEscapeCell(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "heading", in: "# title", want: `\# title`},
		{name: "heading without space stays", in: "#tag", want: "#tag"},
		{name: "quote", in: "> quote", want: `\> quote`},
		{name: "dash item", in: "- item", want: `\- item`},
		{name: "plus item", in: "+ item", want: `\+ item`},
		{name: "star item", in: "* item", want: `\* item`},
		{name: "bare marker", in: "-", want: `\-`},
		{name: "ordered dot", in: "1. item", want: `1\. item`},
		{name: "ordered parenthesis", in: "1) item", want: `1\) item`},
		{name: "number stays", in: "1.2", want: "1.2"},
		{name: "thematic dashes", in: "---", want: `\---`},
		{name: "thematic stars", in: "***", want: `\***`},
		{name: "thematic underscores", in: "___", want: `\___`},
		{name: "link definition", in: "[x]: https://example.com", want: `\[x]: https://example.com`},
		{name: "plain text", in: "DR-1 is fine", want: "DR-1 is fine"},
		{name: "second line", in: "fine\n# title", want: "fine\n\\# title"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, markdown.EscapeCell(tc.in))
		})
	}
}

func TestEscapeLinkDefinitions(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "definition", in: "[ref]: http://x.y", want: `\[ref]: http://x.y`},
		{name: "after a paragraph", in: "text\n\n[ref]: http://x.y", want: "text\n\n\\[ref]: http://x.y"},
		{name: "code stays", in: "`[ref]: http://x.y`", want: "`[ref]: http://x.y`"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, markdown.EscapeLinkDefinitions(tc.in))
		})
	}
}

func TestEscapeCellPipes(t *testing.T) {
	text := "Intro `a | b`.\n\n| A | B |\n|---|---|\n| `x | y` | one \\| two |\n| plain | row |\n\nAfter."
	want := "Intro `a | b`.\n\n| A | B |\n|---|---|\n| `x \\| y` | one \\| two |\n| plain | row |\n\nAfter."
	assert.Equal(t, want, markdown.EscapeCellPipes(text))
}
