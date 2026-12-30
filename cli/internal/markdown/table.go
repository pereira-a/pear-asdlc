package markdown

import (
	"bytes"
	"strings"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	gtext "github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// tableBlock returns the rows of a table with every cell that they have.
// goldmark drops the cells that a row has too many, and pear must report them.
func tableBlock(table *east.Table, source []byte) Block {
	block := Block{Kind: KindTable}
	for row := range children(table) {
		line, _, _ := bytes.Cut(source[row.Pos():], []byte("\n"))
		cells := rowCells(line)
		if row.Kind() == east.KindTableHeader {
			block.Columns = cells
		} else {
			block.Rows = append(block.Rows, cells)
		}
	}
	return block
}

// rowParser finds the pipes that separate cells. goldmark skips an escaped pipe,
// and the code span parser takes the pipes inside code before pipeParser sees them.
var rowParser = parser.NewParser(
	textOnly,
	parser.WithInlineParsers(
		util.Prioritized(parser.NewCodeSpanParser(), 100),
		util.Prioritized(pipeParser{}, 200),
	),
)

// rowCells returns the cells of a table row.
func rowCells(line []byte) []string {
	line = bytes.TrimSpace(line)
	var cells []string
	start := 0
	add := func(end int) {
		cell := strings.TrimSpace(string(line[start:end]))
		cells = append(cells, strings.ReplaceAll(cell, `\|`, "|"))
		start = end + 1
	}
	for paragraph := range children(rowParser.Parse(gtext.NewReader(line))) {
		for node := range children(paragraph) {
			if node.Kind() != kindPipe {
				continue
			}
			if node.Pos() > 0 { // the first pipe opens the row
				add(node.Pos())
			} else {
				start = 1
			}
		}
	}
	if start < len(line) {
		add(len(line))
	}
	return cells
}

// kindPipe is the kind of a pipe that separates two cells.
var kindPipe = ast.NewNodeKind("Pipe")

type pipe struct{ ast.BaseInline }

func (*pipe) Kind() ast.NodeKind { return kindPipe }

func (p *pipe) Dump(source []byte, level int) { ast.DumpHelper(p, source, level, nil, nil) }

// pipeParser is the goldmark inline parser for pipe.
type pipeParser struct{}

func (pipeParser) Trigger() []byte { return []byte{'|'} }

func (pipeParser) Parse(_ ast.Node, block gtext.Reader, _ parser.Context) ast.Node {
	block.Advance(1)
	return &pipe{}
}
