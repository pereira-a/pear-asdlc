// Package markdown reads the Markdown blocks and inline text of artifacts.
package markdown

import (
	"bytes"
	"fmt"
	"iter"
	"slices"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	gtext "github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Kind names the kind of a Markdown block.
type Kind string

// The kinds of Markdown blocks.
const (
	KindParagraph Kind = "paragraph"
	KindListItem  Kind = "list item"
	KindHeading   Kind = "heading"
	KindCode      Kind = "code"
	KindTable     Kind = "table"
)

// Block is one Markdown block.
type Block struct {
	Kind    Kind
	Text    string     // paragraph, list item and heading: one line. code: the original lines
	Level   int        // heading level
	Marker  string     // list marker, for example "-" or "2."
	Columns []string   // table header cells
	Rows    [][]string // table rows, each with the cells that it has
}

// blockParser reads the block kinds that artifacts use. Without the parsers for
// HTML, quotes and underlined headings, such lines stay paragraphs.
var blockParser = parser.NewParser(
	parser.WithBlockParsers(
		util.Prioritized(parser.NewThematicBreakParser(), 200),
		util.Prioritized(parser.NewListParser(), 300),
		util.Prioritized(parser.NewListItemParser(), 400),
		util.Prioritized(parser.NewCodeBlockParser(), 500),
		util.Prioritized(parser.NewATXHeadingParser(), 600),
		util.Prioritized(parser.NewFencedCodeBlockParser(), 700),
		util.Prioritized(parser.NewParagraphParser(), 1000),
	),
	parser.WithParagraphTransformers(
		util.Prioritized(extension.NewTableParagraphTransformer(), 200),
	),
)

// parse returns the syntax tree of text and the source that it refers to.
func parse(text string) (ast.Node, []byte) {
	source := []byte(strings.ReplaceAll(text, "\r\n", "\n"))
	return blockParser.Parse(gtext.NewReader(source)), source
}

// Blocks returns the Markdown blocks of text.
func Blocks(text string) []Block {
	root, source := parse(text)
	return childBlocks(root, source)
}

// childBlocks returns the blocks below parent. List items come one after the other.
func childBlocks(parent ast.Node, source []byte) []Block {
	var blocks []Block
	for node := range children(parent) {
		switch n := node.(type) {
		case *ast.Heading:
			blocks = append(blocks, Block{Kind: KindHeading, Level: n.Level, Text: oneLine(n, source)})
		case *ast.FencedCodeBlock, *ast.CodeBlock:
			code := strings.TrimSuffix(string(n.Lines().Value(source)), "\n")
			blocks = append(blocks, Block{Kind: KindCode, Text: code})
		case *ast.List:
			blocks = append(blocks, listBlocks(n, source)...)
		case *east.Table:
			blocks = append(blocks, tableBlock(n, source))
		case *ast.ThematicBreak:
			blocks = append(blocks, Block{Kind: KindParagraph, Text: "---"})
		default:
			blocks = append(blocks, Block{Kind: KindParagraph, Text: oneLine(n, source)})
		}
	}
	return blocks
}

// listBlocks returns the items of a list and the blocks inside each item.
func listBlocks(list *ast.List, source []byte) []Block {
	var blocks []Block
	number := list.Start
	for item := range children(list) {
		marker := string(list.Marker)
		if list.IsOrdered() {
			marker = fmt.Sprintf("%d%c", number, list.Marker)
			number++
		}
		inner := childBlocks(item, source)
		if len(inner) == 0 || inner[0].Kind != KindParagraph {
			inner = slices.Insert(inner, 0, Block{})
		}
		inner[0].Kind, inner[0].Marker = KindListItem, marker
		blocks = append(blocks, inner...)
	}
	return blocks
}

// children returns the direct children of a node.
func children(parent ast.Node) iter.Seq[ast.Node] {
	return func(yield func(ast.Node) bool) {
		for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
			if !yield(n) {
				return
			}
		}
	}
}

// oneLine returns the source lines of a node joined with spaces.
func oneLine(n ast.Node, source []byte) string {
	lines := strings.Split(strings.TrimSpace(string(n.Lines().Value(source))), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return strings.Join(lines, " ")
}

// Section is one heading and the text below it. A section with level 0 is
// the text above the first heading.
type Section struct {
	Heading string
	Level   int
	Text    string // the text below the heading
	Source  string // the original text with the heading line
}

// heading is a top-level heading and the source range of its line.
type heading struct {
	level      int
	text       string
	start, end int
}

// scanHeadings returns the source and its top-level headings.
func scanHeadings(text string) (string, []heading) {
	root, source := parse(text)
	var headings []heading
	for node := range children(root) {
		if h, ok := node.(*ast.Heading); ok {
			start := bytes.LastIndexByte(source[:h.Pos()], '\n') + 1
			line, _, _ := bytes.Cut(source[start:], []byte("\n"))
			headings = append(headings, heading{
				level: h.Level, text: oneLine(h, source),
				start: start, end: start + len(line),
			})
		}
	}
	return string(source), headings
}

// Sections splits text at the headings of at most maxLevel. Every heading of
// level 1 or 2 ends the section before it.
func Sections(text string, maxLevel int) []Section {
	source, headings := scanHeadings(text)
	headings = slices.DeleteFunc(headings, func(h heading) bool { return h.level > maxLevel })
	// The end of the text closes the last section, as a heading would.
	ends := append(headings, heading{start: len(source)})
	var sections []Section
	if above := strings.TrimSpace(source[:ends[0].start]); above != "" {
		sections = append(sections, Section{Text: above, Source: above})
	}
	for i, h := range headings {
		body := strings.TrimSpace(source[h.end:ends[i+1].start])
		sections = append(sections, Section{
			Heading: h.text, Level: h.level, Text: body,
			Source: strings.TrimSpace(source[h.start:ends[i+1].start]),
		})
	}
	return sections
}

// TrailingSection returns the text below the first heading with the given
// level and text, up to the end of text. Unlike Sections, inner headings do
// not end it. It reports whether the heading exists.
func TrailingSection(text string, level int, title string) (string, bool) {
	source, headings := scanHeadings(text)
	i := slices.IndexFunc(headings, func(h heading) bool { return h.level == level && h.text == title })
	if i < 0 {
		return "", false
	}
	return strings.TrimSpace(source[headings[i].end:]), true
}

// Intro returns the text above the first heading of level 3 or more, and the
// text of the headings at that level.
func Intro(text string) (intro string, titles []string) {
	source, headings := scanHeadings(text)
	first := slices.IndexFunc(headings, func(h heading) bool { return h.level >= 3 })
	if first < 0 {
		return strings.TrimSpace(source), nil
	}
	for _, h := range headings[first:] {
		if h.level == headings[first].level {
			titles = append(titles, h.text)
		}
	}
	return strings.TrimSpace(source[:headings[first].start]), titles
}
