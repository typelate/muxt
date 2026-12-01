package format

import (
	"testing"

	"github.com/typelate/htt"

	analysis "github.com/typelate/muxt/internal/analysis/html"
)

func TestReasonOf(t *testing.T) {
	for _, tt := range []struct {
		cause analysis.UnknownCause
		want  Reason
	}{
		{analysis.CauseNone, ReasonNone},
		{analysis.CauseSheetsUnread, ReasonSheetsUnread},
		{analysis.CauseRuleMayMatch, ReasonRuleMayMatch},
		{analysis.CauseStyleMayChange, ReasonStyleMayChange},
		{analysis.CauseNoPackage, ReasonNoPackage},
	} {
		if got := reasonOf(tt.cause); got != tt.want {
			t.Errorf("reasonOf(%d) = %v, want %v", tt.cause, got, tt.want)
		}
	}
}

func TestCausesFirstStays(t *testing.T) {
	collapse := analysis.Whitespace{Display: analysis.DisplayBlock, WhiteSpace: analysis.WhiteSpaceCollapse}
	preserve := analysis.Whitespace{Display: analysis.DisplayBlock, WhiteSpace: analysis.WhiteSpacePreserve}
	later := blame{reason: ReasonMisnested, at: 7}
	for _, tt := range []struct {
		name      string
		style     *analysis.Whitespace // nil: the element has no style
		before    *blame               // the entry the element has already
		want      blame
		wantKnown bool // the element has an entry afterwards
		wantWS    analysis.WhiteSpace
	}{
		{"first reason is recorded", &collapse, nil, later, true, analysis.WhiteSpaceUnknown},
		{"first reason stays", &collapse, &blame{reason: ReasonRuleMayMatch, at: noPlace}, blame{reason: ReasonRuleMayMatch, at: noPlace}, true, analysis.WhiteSpaceUnknown},
		{"preserved by CSS is derived, not recorded", &preserve, nil, blame{}, false, analysis.WhiteSpaceUnknown},
		{"an element with no style is not recorded", nil, nil, blame{}, false, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			el := new(htt.HTMLElementNode)
			styles := analysis.Whitespaces{}
			if tt.style != nil {
				styles[el] = *tt.style
			}
			why := causes{}
			if tt.before != nil {
				why[el] = *tt.before
			}
			why.unsure(styles, el, later)
			got, known := why[el]
			if known != tt.wantKnown || got != tt.want {
				t.Errorf("causes.unsure recorded %+v (entry %t), want %+v (entry %t)", got, known, tt.want, tt.wantKnown)
			}
			if tt.style != nil && styles[el].WhiteSpace != tt.wantWS {
				t.Errorf("causes.unsure left white-space %v, want %v", styles[el].WhiteSpace, tt.wantWS)
			}
		})
	}
}

func TestCausesRaisedFirstStays(t *testing.T) {
	first := blame{reason: ReasonRuleMayMatch, at: noPlace}
	raise := blame{reason: ReasonCalledWhereKept, at: noPlace}
	for _, tt := range []struct {
		name   string
		before *blame
		want   blame
	}{
		{"recorded", nil, raise},
		{"first stays", &first, first},
	} {
		t.Run(tt.name, func(t *testing.T) {
			el := new(htt.HTMLElementNode)
			why := causes{}
			if tt.before != nil {
				why[el] = *tt.before
			}
			why.raised(el, raise)
			if got := why[el]; got != tt.want {
				t.Errorf("causes.raised recorded %+v, want %+v", got, tt.want)
			}
		})
	}
}
