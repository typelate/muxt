package format

import (
	"testing"

	analysis "github.com/typelate/muxt/internal/analysis/html"
)

func TestRootModeOr(t *testing.T) {
	collapse := rootMode{}
	pre := rootMode{ws: analysis.WhiteSpacePreserve, why: ReasonCalledWhereKept}
	unknown := rootMode{ws: analysis.WhiteSpaceUnknown, why: ReasonSheetsUnread}
	verbatim := rootMode{ws: analysis.WhiteSpaceCollapse, verbatim: true, why: ReasonCalledFromRawText}
	for _, tt := range []struct {
		name string
		m, o rootMode
		want rootMode
	}{
		{"collapse then collapse", collapse, collapse, collapse},
		{"preserving beats collapse", collapse, pre, pre},
		{"collapse after preserving", pre, collapse, pre},
		{"more preserving wins", pre, unknown, unknown},
		{"first stays on a tie", unknown, rootMode{ws: analysis.WhiteSpaceUnknown, why: ReasonCalledWhereKept}, unknown},
		{"verbatim beats unknown", unknown, verbatim, rootMode{ws: analysis.WhiteSpaceUnknown, verbatim: true, why: ReasonCalledFromRawText}},
		{"verbatim stays when unknown follows", verbatim, unknown, rootMode{ws: analysis.WhiteSpaceUnknown, verbatim: true, why: ReasonCalledFromRawText}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.m.or(tt.o); got != tt.want {
				t.Errorf("%+v.or(%+v) = %+v, want %+v", tt.m, tt.o, got, tt.want)
			}
		})
	}
}
