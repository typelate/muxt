package output

import (
	"go/token"

	"github.com/typelate/muxt/command/schema0"
)

// Position is p as a schema0 position. The column counts bytes, as go/token
// does, and agrees with the offset.
func Position(p token.Position) schema0.Position {
	return schema0.Position{File: p.Filename, Line: p.Line, Column: p.Column, Offset: p.Offset}
}

// Span is the stretch from start to end, where end is the position of the byte
// after the last one.
func Span(start, end token.Position) schema0.Position {
	pos := Position(start)
	pos.EndLine, pos.EndColumn, pos.EndOffset = end.Line, end.Column, end.Offset
	return pos
}
