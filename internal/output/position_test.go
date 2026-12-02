package output_test

import (
	"go/token"
	"testing"

	"github.com/typelate/muxt/command/schema0"
	"github.com/typelate/muxt/internal/output"
)

func TestPosition(t *testing.T) {
	got := output.Position(token.Position{Filename: "/m/a.gohtml", Line: 3, Column: 5, Offset: 40})
	want := schema0.Position{File: "/m/a.gohtml", Line: 3, Column: 5, Offset: 40}
	if got != want {
		t.Errorf("Position() = %+v, want %+v", got, want)
	}
}

func TestSpan(t *testing.T) {
	start := token.Position{Filename: "/m/a.gohtml", Line: 3, Column: 5, Offset: 40}
	end := token.Position{Filename: "/m/a.gohtml", Line: 4, Column: 2, Offset: 51}
	got := output.Span(start, end)
	want := schema0.Position{File: "/m/a.gohtml", Line: 3, Column: 5, Offset: 40, EndLine: 4, EndColumn: 2, EndOffset: 51}
	if got != want {
		t.Errorf("Span() = %+v, want %+v", got, want)
	}
}
