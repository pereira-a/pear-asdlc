package markdown

import (
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	gtext "github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// textParser reads each line as text. The paragraph parser of goldmark skips a
// line with an indent of 4 spaces, and without a code parser its text is lost.
type textParser struct{ parser.BlockParser }

func (textParser) CanAcceptIndentedLine() bool { return true }

// textOnly reads text as paragraphs only, so "# x" and "- x" stay text.
var textOnly = parser.WithBlockParsers(
	util.Prioritized(textParser{parser.NewParagraphParser()}, 1000))

var inlineParser = parser.NewParser(textOnly,
	parser.WithInlineParsers(append(parser.DefaultInlineParsers(),
		util.Prioritized(extension.NewStrikethroughParser(), 500))...))

// Plain returns text without inline Markdown characters.
func Plain(text string) string {
	source := []byte(text)
	var paragraphs []string
	for node := range children(inlineParser.Parse(gtext.NewReader(source))) {
		paragraphs = append(paragraphs, plainNode(node, source))
	}
	return strings.Join(paragraphs, "\n\n")
}

// plainNode returns the text of the inline nodes below parent.
func plainNode(parent ast.Node, source []byte) string {
	var b strings.Builder
	for node := range children(parent) {
		switch n := node.(type) {
		case *ast.Text:
			value := n.Segment.Value(source)
			if parent.Kind() != ast.KindCodeSpan {
				value = util.UnescapePunctuations(value)
			}
			b.Write(value)
			if n.SoftLineBreak() || n.HardLineBreak() {
				b.WriteByte('\n')
			}
		case *ast.AutoLink:
			b.Write(n.Label(source))
		case *ast.RawHTML:
			tag := string(n.Segments.Value(source))
			if tag == "<br>" {
				tag = " "
			}
			b.WriteString(tag)
		case *ast.Link:
			b.WriteString(plainLink(n, n.Destination, source))
		case *ast.Image:
			b.WriteString(plainLink(n, n.Destination, source))
		default:
			b.WriteString(plainNode(n, source))
		}
	}
	return b.String()
}

// plainLink returns the label of a link and its URL when that is different.
func plainLink(link ast.Node, destination, source []byte) string {
	label, url := plainNode(link, source), string(destination)
	if label == url {
		return label
	}
	return label + " (" + url + ")"
}

// CodeSpan returns the content of text when it is exactly one code span on one line.
func CodeSpan(text string) (string, bool) {
	source := []byte(text)
	paragraph := inlineParser.Parse(gtext.NewReader(source)).FirstChild()
	if paragraph == nil || paragraph.NextSibling() != nil || paragraph.ChildCount() != 1 ||
		paragraph.FirstChild().Kind() != ast.KindCodeSpan || strings.Contains(text, "\n") {
		return "", false
	}
	return plainNode(paragraph.FirstChild(), source), true
}
