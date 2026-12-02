package output

import (
	"go/token"

	"github.com/typelate/muxt/output/schema1"
)

// Position is p as a schema1 position. The column counts bytes, as go/token
// does, and agrees with the offset.
func Position(p token.Position) schema1.Position {
	return schema1.Position{File: p.Filename, Line: p.Line, Column: p.Column, Offset: p.Offset}
}

// Span is the stretch from start to end, where end is the position of the byte
// after the last one.
func Span(start, end token.Position) schema1.Position {
	pos := Position(start)
	pos.EndLine, pos.EndColumn, pos.EndOffset = end.Line, end.Column, end.Offset
	return pos
}
