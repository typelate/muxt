package analysis

import (
	"testing"

	"github.com/typelate/htt"
)

func TestWhitespaceCauses(t *testing.T) {
	for _, test := range []struct {
		name     string
		source   string
		sheet    string // a stylesheet file, when not empty
		known    bool   // AuthorCSSKnown
		missing  bool   // MissingSheets
		selector string // picks the element to check
		want     UnknownCause
	}{
		{name: "known white-space has no cause", source: `<div></div>`, selector: `div`, want: CauseNone},
		{name: "preserved by CSS has no cause", source: `<pre></pre>`, selector: `pre`, want: CauseNone},
		{name: "raw text is preserved whatever its attributes", source: `<script style="{{.S}}"></script>`, selector: `script`, want: CauseNone},
		{name: "class with no package", source: `<div class="c"></div>`, selector: `div`, want: CauseNoPackage},
		{name: "id with no package", source: `<div id="main"></div>`, selector: `div`, want: CauseNoPackage},
		{name: "action in the style attribute", source: `<p style="{{.S}}"></p>`, selector: `p`, want: CauseStyleMayChange},
		{name: "action in attribute position", source: `<p {{.A}}></p>`, selector: `p`, want: CauseStyleMayChange},
		{name: "style attribute in a branch", source: `<div {{if .X}}style="white-space:pre"{{end}}></div>`, known: true, selector: `div`, want: CauseStyleMayChange},
		{name: "id in a branch with no package", source: `<span {{if .X}}id="a"{{end}}></span>`, selector: `span`, want: CauseNoPackage},
		{name: "unread sheet", source: `<div></div>`, missing: true, selector: `div`, want: CauseSheetsUnread},
		{name: "rule in @media", source: `<div class="c"></div>`, known: true, sheet: `@media print{.c{white-space:pre}}`, selector: `div`, want: CauseRuleMayMatch},
		{name: "class that is an action", source: `<div class="{{.C}}"></div>`, known: true, sheet: `.c{white-space:pre}`, selector: `div`, want: CauseRuleMayMatch},
		{name: "inherited from an unknown parent", source: `<div style="{{.S}}"><p>x</p></div>`, selector: `p`, want: CauseStyleMayChange},
		{name: "inherited from an element of an unread sheet", source: `<div><p>x</p></div>`, missing: true, selector: `p`, want: CauseSheetsUnread},
		{name: "parent before attribute", source: `<div class="c"><p style="{{.S}}">x</p></div>`, selector: `p`, want: CauseNoPackage},
		{name: "attribute before unread sheet", source: `<p style="{{.S}}"></p>`, missing: true, selector: `p`, want: CauseStyleMayChange},
		{name: "unread sheet before a rule that may match", source: `<div class="c"></div>`, known: true, missing: true, sheet: `@media print{.c{white-space:pre}}`, selector: `div`, want: CauseSheetsUnread},
	} {
		t.Run(test.name, func(t *testing.T) {
			trees := []*htt.Tree{parseWhitespaceTree(t, "t.gohtml", test.source)}
			var sheets []Stylesheet
			if test.sheet != "" {
				sheets = append(sheets, Stylesheet{Filename: "static/sheet.css", Text: test.sheet})
			}
			options := WhitespaceOptions{Sheets: sheets, AuthorCSSKnown: test.known, MissingSheets: test.missing}
			el := queryElement(t, trees, test.selector)
			styles, causes := ComputeWhitespaceCauses(trees, options)
			if got := causes[el]; got != test.want {
				t.Errorf("ComputeWhitespaceCauses(%q)[%s] cause = %d, want %d", test.source, test.selector, got, test.want)
			}
			if _, unknown := causes[el]; unknown != (styles[el].WhiteSpace == WhiteSpaceUnknown) {
				t.Errorf("ComputeWhitespaceCauses(%q)[%s] has a cause = %t, but white-space is %v", test.source, test.selector, unknown, styles[el].WhiteSpace)
			}
			if want := ComputeWhitespace(trees, options); len(styles) != len(want) || styles[el] != want[el] {
				t.Errorf("ComputeWhitespaceCauses(%q) styles differ from ComputeWhitespace", test.source)
			}
		})
	}
}
