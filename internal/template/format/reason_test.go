package format_test

import (
	"testing"

	"github.com/typelate/muxt/internal/template/format"
)

func TestReasonString(t *testing.T) {
	for _, tt := range []struct {
		reason format.Reason
		want   string
	}{
		{format.ReasonNone, ""},
		{format.ReasonRawText, "raw text element"},
		{format.ReasonPreservedByCSS, "white-space is preserved by CSS"},
		{format.ReasonSheetsUnread, "CSS is unknown: a stylesheet could not be read or parsed"},
		{format.ReasonRuleMayMatch, "CSS is unknown: a rule that may match sets white-space"},
		{format.ReasonStyleMayChange, "CSS is unknown: an action may set the style attribute"},
		{format.ReasonNoPackage, "CSS is unknown: class or id, and no Go package embeds the file"},
		{format.ReasonCustomElement, "custom element"},
		{format.ReasonShadowHost, "shadow host"},
		{format.ReasonSVGText, "SVG text"},
		{format.ReasonMathMLToken, "MathML token element"},
		{format.ReasonMisnested, "misnested markup"},
		{format.ReasonUnreadTag, "tag could not be read"},
		{format.ReasonDirective, "muxt:fmt"},
		{format.ReasonSelfClose, "self-closing tag is ambiguous"},
		{format.ReasonCalledFromRawText, "called from an attribute or raw text"},
		{format.ReasonCalledWhereKept, "called where white-space is kept or unknown"},
		{format.ReasonHeadText, "head text with no body element"},
		{format.ReasonUnparsedMarkup, "markup the parser cannot follow"},
		{format.ReasonNoElement, "no HTML element"},
		{format.ReasonRawString, "raw string spans lines"},
	} {
		if got := tt.reason.String(); got != tt.want {
			t.Errorf("Reason(%d).String() = %q, want %q", tt.reason, got, tt.want)
		}
	}
}

func TestRegionString(t *testing.T) {
	for _, tt := range []struct {
		name   string
		region format.Region
		want   string
	}{
		{"reason only", format.Region{Line: 3, Col: 5, Reason: format.ReasonRawText}, "raw text element"},
		{"directive names its verb", format.Region{Line: 1, Col: 1, Reason: format.ReasonDirective, Verb: "off"}, "muxt:fmt off"},
		{"cause elsewhere", format.Region{Line: 2, Col: 1, Reason: format.ReasonMisnested, Cause: format.Position{Line: 4, Col: 7}}, "misnested markup at 4:7"},
		{"siblings", format.Region{Line: 2, Col: 1, Reason: format.ReasonRuleMayMatch, Also: format.AlsoSiblings}, "CSS is unknown: a rule that may match sets white-space; its siblings are left as written too"},
		{"branch", format.Region{Line: 2, Col: 1, Reason: format.ReasonCustomElement, Also: format.AlsoBranch}, "custom element; the branch around it is left as written too"},
		{"cause and siblings", format.Region{Line: 2, Col: 1, Reason: format.ReasonUnreadTag, Cause: format.Position{Line: 3, Col: 2}, Also: format.AlsoSiblings}, "tag could not be read at 3:2; its siblings are left as written too"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.region.String(); got != tt.want {
				t.Errorf("%+v.String() = %q, want %q", tt.region, got, tt.want)
			}
		})
	}
}
