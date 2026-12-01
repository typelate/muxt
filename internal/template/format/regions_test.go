package format

import (
	"slices"
	"testing"
)

func TestPlaceRegions(t *testing.T) {
	const src = "ab\ncd\nef\ngh\n"
	for _, tt := range []struct {
		name  string
		spans []keptSpan
		want  []Region
	}{
		{"none", nil, nil},
		{"offset becomes line and column", []keptSpan{{start: 4, end: 7, reason: ReasonRawText}}, []Region{{Line: 2, Col: 2, Reason: ReasonRawText}}},
		{"first byte is 1:1", []keptSpan{{start: 0, end: 3, reason: ReasonNoElement}}, []Region{{Line: 1, Col: 1, Reason: ReasonNoElement}}},
		{"in source order", []keptSpan{{start: 9, end: 12, reason: ReasonCustomElement}, {start: 3, end: 6, reason: ReasonShadowHost}}, []Region{
			{Line: 2, Col: 1, Reason: ReasonShadowHost},
			{Line: 4, Col: 1, Reason: ReasonCustomElement},
		}},
		{"inside an earlier span is dropped", []keptSpan{{start: 3, end: 12, reason: ReasonRawText}, {start: 6, end: 9, reason: ReasonSVGText}}, []Region{{Line: 2, Col: 1, Reason: ReasonRawText}}},
		{"inner recorded first is dropped", []keptSpan{{start: 6, end: 9, reason: ReasonSVGText}, {start: 3, end: 12, reason: ReasonRawText}}, []Region{{Line: 2, Col: 1, Reason: ReasonRawText}}},
		{"same start keeps the first recorded", []keptSpan{{start: 3, end: 9, reason: ReasonRuleMayMatch}, {start: 3, end: 9, reason: ReasonRawText}}, []Region{{Line: 2, Col: 1, Reason: ReasonRuleMayMatch}}},
		{"verb and also carry over", []keptSpan{{start: 3, end: 9, reason: ReasonDirective, verb: "off", also: AlsoSiblings}}, []Region{{Line: 2, Col: 1, Reason: ReasonDirective, Verb: "off", Also: AlsoSiblings}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := placeRegions(src, tt.spans); !slices.Equal(got, tt.want) {
				t.Errorf("placeRegions(%+v) = %v, want %v", tt.spans, got, tt.want)
			}
		})
	}
}
