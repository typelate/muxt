package format_test

import (
	"slices"
	"testing"

	analysis "github.com/typelate/muxt/internal/analysis/html"
	"github.com/typelate/muxt/internal/template/format"
)

// withCSS is the options of a package whose one stylesheet is text and
// whose author CSS is all known.
func withCSS(text string) []format.Option {
	return []format.Option{format.Styles(analysis.WhitespaceOptions{
		AuthorCSSKnown: true,
		Sheets:         []analysis.Stylesheet{{Filename: "a.css", Text: text}},
	})}
}

// TestSourceRegions: each row is one behavior. Regions are compared as
// values, so rewording a phrase never fails a row.
func TestSourceRegions(t *testing.T) {
	// The package is known, so only the action in style makes an element's
	// white-space unknown.
	unknownStyle := []format.Option{format.Styles(analysis.WhitespaceOptions{AuthorCSSKnown: true})}
	for _, tt := range []struct {
		name, src string
		opts      []format.Option
		want      []format.Region
	}{
		{
			name: "raw text element with content on several lines",
			src:  "<div>\n    <script>\n  x\n    </script>\n</div>\n",
			want: []format.Region{{Line: 2, Col: 5, Reason: format.ReasonRawText}},
		},
		{
			name: "raw text element with content on one line",
			src:  "<div>\n<script>x</script>\n</div>\n",
		},
		{
			name: "raw text element whose start tag wraps and content is on one line",
			src:  "<div>\n<script\n src=x>x</script>\n</div>\n",
		},
		{
			name: "raw text element inside another raw text element is one region",
			src:  "<pre>\n<script>\nx\n</script>\n</pre>\n",
			want: []format.Region{{Line: 1, Col: 1, Reason: format.ReasonRawText}},
		},
		{
			name: "custom element with content on several lines",
			src:  "<div>\n<my-el>\nx\n</my-el>\n</div>\n",
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonCustomElement}},
		},
		{
			name: "raw text element inside a custom element is one region",
			src:  "<my-el>\n<script>\nx\n</script>\n</my-el>\n",
			want: []format.Region{{Line: 1, Col: 1, Reason: format.ReasonCustomElement}},
		},
		{
			name: "customized built-in element",
			src:  "<div>\n<p is=\"fancy-p\">\nx\n</p>\n</div>\n",
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonCustomElement}},
		},
		{
			name: "host of a declarative shadow root",
			src:  "<div>\n<div>\n<template shadowrootmode=\"open\">\nx\n</template>\n</div>\n</div>\n",
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonShadowHost}},
		},
		{
			name: "SVG text content element",
			src:  "<svg>\n<text>\nx\n</text>\n</svg>\n",
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonSVGText}},
		},
		{
			name: "SVG element with text of its own",
			src:  "<svg>\n<g>\nx\n</g>\n</svg>\n",
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonSVGText}},
		},
		{
			name: "MathML token element",
			src:  "<math>\n<mi>\nx\n</mi>\n</math>\n",
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonMathMLToken}},
		},
		{
			name: "white-space preserved by the style attribute",
			src:  "<div>\n<p style=\"white-space: pre\">\nx\n</p>\n</div>\n",
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonPreservedByCSS}},
		},
		{
			name: "stylesheet that could not be read",
			src:  "<p>\nx\n</p>\n",
			opts: []format.Option{format.Styles(analysis.WhitespaceOptions{MissingSheets: true})},
			want: []format.Region{{Line: 1, Col: 1, Reason: format.ReasonSheetsUnread}},
		},
		{
			name: "unread stylesheet and two elements make one region",
			src:  "<p>\na\n</p>\n<p>\nb\n</p>\n",
			opts: []format.Option{format.Styles(analysis.WhitespaceOptions{MissingSheets: true})},
			want: []format.Region{{Line: 1, Col: 1, Reason: format.ReasonSheetsUnread}},
		},
		{
			name: "unread stylesheet and an element further down make one region at the start",
			src:  "<h1>x</h1>\n<p>\na\n</p>\n",
			opts: []format.Option{format.Styles(analysis.WhitespaceOptions{MissingSheets: true})},
			want: []format.Region{{Line: 1, Col: 1, Reason: format.ReasonSheetsUnread}},
		},
		{
			name: "unread stylesheet leaves out the regions of other reasons",
			src:  "{{if .A}}\n<pre>\nx\n</pre>\n{{end}}\n<p>\na\n</p>\n",
			opts: []format.Option{format.Styles(analysis.WhitespaceOptions{MissingSheets: true})},
			want: []format.Region{{Line: 1, Col: 1, Reason: format.ReasonSheetsUnread}},
		},
		{
			name: "unread stylesheet and a pre alone keeps the raw text element",
			src:  "<pre>\nx\n</pre>\n",
			opts: []format.Option{format.Styles(analysis.WhitespaceOptions{MissingSheets: true})},
			want: []format.Region{{Line: 1, Col: 1, Reason: format.ReasonRawText}},
		},
		{
			name: "rule that may match sets white-space",
			src:  "<style>.a{white-space:pre}</style>\n<p class=\"{{.C}}\">\nx\n</p>\n",
			opts: []format.Option{format.Styles(analysis.WhitespaceOptions{AuthorCSSKnown: true})},
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonRuleMayMatch, Also: format.AlsoSiblings}},
		},
		{
			name: "class and no package embedding the file",
			src:  "<p class=\"a\">\nx\n</p>\n",
			want: []format.Region{{Line: 1, Col: 1, Reason: format.ReasonNoPackage}},
		},
		{
			name: "two causes keep the first the analysis finds",
			src:  "<p class=\"{{.C}}\" style=\"{{.S}}\">\nx\n</p>\n",
			want: []format.Region{{Line: 1, Col: 1, Reason: format.ReasonStyleMayChange}},
		},
		{
			name: "unsure element alone keeps no siblings",
			src:  "<p style=\"{{.S}}\">\nx\n</p>\n",
			opts: unknownStyle,
			want: []format.Region{{Line: 1, Col: 1, Reason: format.ReasonStyleMayChange}},
		},
		{
			name: "unsure element with an element sibling on another line keeps its siblings",
			src:  "<div>\n<p>\na\n</p>\n<p style=\"{{.S}}\">\nx\n</p>\n</div>\n",
			opts: unknownStyle,
			want: []format.Region{{Line: 5, Col: 1, Reason: format.ReasonStyleMayChange, Also: format.AlsoSiblings}},
		},
		{
			name: "unsure element with text on another line keeps its siblings",
			src:  "<div>\nhello\n<p style=\"{{.S}}\">\nx\n</p>\n</div>\n",
			opts: unknownStyle,
			want: []format.Region{{Line: 3, Col: 1, Reason: format.ReasonStyleMayChange, Also: format.AlsoSiblings}},
		},
		{
			name: "unsure element with a sibling on its last line keeps no siblings",
			src:  "<div>\n<p style=\"{{.S}}\">\nx\n</p><b>y</b>\n</div>\n",
			opts: unknownStyle,
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonStyleMayChange}},
		},
		{
			name: "unsure element with a sibling on its first line keeps no siblings",
			src:  "<div>\n<b>y</b><p style=\"{{.S}}\">\nx\n</p>\n</div>\n",
			opts: unknownStyle,
			want: []format.Region{{Line: 2, Col: 9, Reason: format.ReasonStyleMayChange}},
		},
		{
			name: "unsure element in a branch with lines of its own keeps the branch",
			src:  "{{if .A}}\n<p style=\"{{.S}}\">\nx\n</p>\n{{end}}\n",
			opts: unknownStyle,
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonStyleMayChange, Also: format.AlsoBranch}},
		},
		{
			name: "unsure element filling its branch's lines keeps no branch",
			src:  "{{if .A}}<p style=\"{{.S}}\">\nx\n</p>{{end}}\n",
			opts: unknownStyle,
			want: []format.Region{{Line: 1, Col: 10, Reason: format.ReasonStyleMayChange}},
		},
		{
			name: "raw string in the else of a branch an unsure element keeps is the element's",
			src:  "{{if .A}}\n<p style=\"{{.S}}\">\nx\n</p>\n{{else}}\n<p>{{printf `x\ny`}}</p>\n{{end}}\n",
			opts: unknownStyle,
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonStyleMayChange, Also: format.AlsoBranch}},
		},
		{
			name: "muxt:fmt region in a later sibling an unsure element keeps is the element's",
			src:  "<div>\n<p style=\"{{.S}}\">\nx\n</p>\n<ul>\n{{/* muxt:fmt off */}}\n<li>a</li>\n{{/* muxt:fmt on */}}\n</ul>\n</div>\n",
			opts: unknownStyle,
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonStyleMayChange, Also: format.AlsoSiblings}},
		},
		{
			name: "raw string in an earlier sibling an unsure element keeps is the element's",
			src:  "<div>\n<p>{{printf `x\ny`}}</p>\n<p style=\"{{.S}}\">\nx\n</p>\n</div>\n",
			opts: unknownStyle,
			want: []format.Region{{Line: 4, Col: 1, Reason: format.ReasonStyleMayChange, Also: format.AlsoSiblings}},
		},
		{
			name: "start tag that closes a paragraph where a rule may match differently",
			src:  "<section>\n<p>\n<div>\n  a\n</div>\n</p>\n</section>\n",
			opts: withCSS("section > div{white-space:pre}"),
			want: []format.Region{{Line: 1, Col: 1, Reason: format.ReasonMisnested, Cause: format.Position{Line: 3, Col: 1}}},
		},
		{
			name: "element after a reopened formatting element whose white-space differs",
			src:  "<div>\n<p>\n<b>x\n</p>\n<p class=\"k\">\n  y\n</p>\n</div>\n",
			opts: withCSS(".k{white-space:pre-line}"),
			want: []format.Region{{Line: 5, Col: 1, Reason: format.ReasonMisnested, Also: format.AlsoSiblings, Cause: format.Position{Line: 3, Col: 1}}},
		},
		{
			name: "region whose cause is the first byte of the file",
			src:  "<b>x\n<div>\n<p class=\"k\">\n  z\n</p>\n</div>\n",
			opts: withCSS(".k{white-space:pre-line}"),
			want: []format.Region{{Line: 3, Col: 1, Reason: format.ReasonMisnested, Cause: format.Position{Line: 1, Col: 1}}},
		},
		{
			name: "end tag the parser could not read",
			src:  "<section>\n<p>\n<span>\n</i>\nx\n</span>\n</p>\n</section>\n",
			opts: withCSS("p{white-space:pre-line}"),
			want: []format.Region{{Line: 1, Col: 1, Reason: format.ReasonMisnested, Cause: format.Position{Line: 4, Col: 1}}},
		},
		{
			name: "start tag the parser could not read, in an ancestor the browser may move",
			src:  "<section>\n<p>\n<span>\n<i/x>\nx\n</span>\n</p>\n</section>\n",
			opts: withCSS("p{white-space:pre-line}"),
			want: []format.Region{{Line: 1, Col: 1, Reason: format.ReasonUnreadTag, Cause: format.Position{Line: 4, Col: 1}}},
		},
		{
			name: "foster-parented table content",
			src:  "<div>\n<table>\n<p>\n  a\n</p>\n</table>\n</div>\n",
			opts: withCSS("div > p{white-space:pre}"),
			want: []format.Region{{Line: 1, Col: 1, Reason: format.ReasonMisnested, Cause: format.Position{Line: 3, Col: 1}}},
		},
		{
			name: "text foster-parented out of a table",
			src:  "<div>\n<table>\nx\n</table>\n</div>\n",
			opts: withCSS("table{white-space:pre-line}"),
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonMisnested, Cause: format.Position{Line: 3, Col: 1}}},
		},
		{
			name: "reopened formatting element",
			src:  "<div>\n<p>\n<b>x\n</p>\n<p>\n  y\n</p>\n</div>\n",
			opts: withCSS("div > b{white-space:pre}"),
			want: []format.Region{{Line: 1, Col: 1, Reason: format.ReasonMisnested, Cause: format.Position{Line: 3, Col: 1}}},
		},
		{
			name: "unread start tag keeps its parent",
			src:  "<div>\n<ul>\n<li/x>\nx\n</ul>\n</div>\n",
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonUnreadTag, Cause: format.Position{Line: 3, Col: 1}}},
		},
		{
			name: "unread start tag keeps its parent, below formatting elements",
			src:  "<main>\n<div>\n<b>\n<span{{.A}}>\ny\n</span>\n</b>\n</div>\n</main>\n",
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonUnreadTag, Cause: format.Position{Line: 4, Col: 1}}},
		},
		{
			name: "file whose paragraph a pre start tag closes",
			src:  "<p>\n<pre>\n</p>\na\n",
			want: []format.Region{{Line: 1, Col: 1, Reason: format.ReasonMisnested, Cause: format.Position{Line: 2, Col: 1}}},
		},
		{
			name: "paragraph in an element that a pre start tag closes",
			src:  "<div>\n<p>\n<pre>\n</p>\na\n</div>\n",
			want: []format.Region{{Line: 1, Col: 1, Reason: format.ReasonMisnested, Cause: format.Position{Line: 3, Col: 1}}},
		},
		{
			name: "file with a pre start tag the parser could not read",
			src:  "<pre/x>\n  0\n</pre>\n<p>\ny\n</p>\n",
			want: []format.Region{{Line: 1, Col: 1, Reason: format.ReasonUnreadTag}},
		},
		{
			name: "define body holding an ignored self-closing tag",
			src:  "<p>\nhi\n</p>\n{{define \"a\"}}\n<div/>\n<p>\nx\n</p>\n{{end}}\n",
			want: []format.Region{{Line: 4, Col: 1, Reason: format.ReasonSelfClose}},
		},
		{
			name: "define body on one line holding an ignored self-closing tag",
			src:  "{{define \"a\"}}<div/>{{end}}\n",
		},
		{
			name: "define called from raw text",
			src:  "<script>{{template \"a\"}}</script>\n{{define \"a\"}}\n<p>\nx\n</p>\n{{end}}\n",
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonCalledFromRawText}},
		},
		{
			name: "define called from an attribute",
			src:  "<a href=\"{{template \"a\"}}\">x</a>\n{{define \"a\"}}\n<p>\nx\n</p>\n{{end}}\n",
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonCalledFromRawText}},
		},
		{
			name: "element of a define called inside pre",
			src:  "<pre>{{template \"a\"}}</pre>\n{{define \"a\"}}\n<p>\nx\n</p>\n{{end}}\n",
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonCalledWhereKept}},
		},
		{
			name: "element of a define called inside pre, with a sibling on another line",
			src:  "<pre>{{template \"a\"}}</pre>\n{{define \"a\"}}\n<p>\nx\n</p>\n<b>\ny\n</b>\n{{end}}\n",
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonCalledWhereKept}},
		},
		{
			name: "element in a branch of a define called inside pre",
			src:  "<pre>{{template \"a\"}}</pre>\n{{define \"a\"}}\n{{if .}}\n<p>\nx\n</p>\n{{end}}\n{{end}}\n",
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonCalledWhereKept}},
		},
		{
			name: "define holding a branch called inside pre",
			src:  "<pre>{{template \"b\"}}</pre>\n{{define \"b\"}}{{if .}}\n  y\n{{end}}{{end}}\n",
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonCalledWhereKept}},
		},
		{
			name: "define holding a branch called where CSS preserves white-space",
			src:  "<div style=\"white-space: pre\">{{template \"b\"}}</div>\n{{define \"b\"}}{{if .}}\n  y\n{{end}}{{end}}\n",
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonCalledWhereKept}},
		},
		{
			name: "element of a define called inside a custom element",
			src:  "<my-el>{{template \"a\"}}</my-el>\n{{define \"a\"}}\n<p>\nx\n</p>\n{{end}}\n",
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonCalledWhereKept}},
		},
		{
			name: "define holding an element called where CSS preserves white-space",
			src:  "<div style=\"white-space: pre\">{{template \"a\"}}</div>\n{{define \"a\"}}\n<p>\nx\n</p>\n{{end}}\n",
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonCalledWhereKept}},
		},
		{
			name: "define called where CSS preserves white-space",
			src:  "<div style=\"white-space: pre-wrap\">{{template \"a\"}}</div>\n{{define \"a\"}}\na\n  b\n{{end}}\n",
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonCalledWhereKept}},
		},
		{
			name: "define called where CSS keeps line breaks",
			src:  "<div style=\"white-space: pre-line\">{{template \"a\"}}</div>\n{{define \"a\"}}\na\n  b\n{{end}}\n",
		},
		{
			name: "element at the top of a define called inside pre",
			src:  "<pre>{{template \"a\"}}</pre>\n{{define \"a\"}}<div>\n<p>\nx\n</p>\n</div>{{end}}\n",
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonCalledWhereKept}},
		},
		{
			name: "element of unknown CSS in a define called inside pre",
			src:  "<pre>{{template \"a\"}}</pre>\n{{define \"a\"}}\n<p class=\"{{.C}}\">\ny\n</p>\n<b>\nz\n</b>\n{{end}}\n",
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonCalledWhereKept}},
		},
		{
			name: "element whose style an action may set in a define called inside pre",
			src:  "<pre>{{template \"a\"}}</pre>\n{{define \"a\"}}\n<p style=\"{{.S}}\">\ny\n</p>\n<b>\nz\n</b>\n{{end}}\n",
			opts: unknownStyle,
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonCalledWhereKept}},
		},
		{
			name: "define called where an action may set the style",
			src:  "<div style=\"{{.S}}\">{{template \"a\"}}</div>\n{{define \"a\"}}\na\n  b\n{{end}}\n",
			opts: unknownStyle,
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonCalledWhereKept}},
		},
		{
			name: "file that starts with a muxt:fmt off nothing ends",
			src:  "{{/* muxt:fmt off */}}\n<div>\n<p>\nx\n</p>\n</div>\n",
			want: []format.Region{{Line: 1, Col: 1, Reason: format.ReasonDirective, Verb: "off"}},
		},
		{
			name: "file that starts with a muxt:fmt off after a blank line",
			src:  "\n  {{/* muxt:fmt off */}}\n<p>\nx\n</p>\n",
			want: []format.Region{{Line: 2, Col: 3, Reason: format.ReasonDirective, Verb: "off"}},
		},
		{
			name: "file that starts with a muxt:fmt off and has one line",
			src:  "{{/* muxt:fmt off */}}<p>x</p>\n",
		},
		{
			name: "muxt:fmt off region over several lines",
			src:  "<div>\n{{/* muxt:fmt off */}}\n<p>  a  </p>\n   <p>b</p>\n{{/* muxt:fmt on */}}\n<p>c</p>\n</div>\n",
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonDirective, Verb: "off"}},
		},
		{
			name: "muxt:fmt preserve region over several lines",
			src:  "<div>\n{{/* muxt:fmt preserve */}}\n<p>  a  </p>\n   <p>b</p>\n</div>\n<p>c</p>\n",
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonDirective, Verb: "preserve"}},
		},
		{
			name: "muxt:fmt off region on one line",
			src:  "<div>\n<p>a</p>{{/* muxt:fmt off */}}<p>  b  </p>{{/* muxt:fmt on */}}\n</div>\n",
		},
		{
			name: "raw string that spans lines",
			src:  "<div>\n<p>{{printf `x\ny`}}</p>\n</div>\n",
			want: []format.Region{{Line: 2, Col: 4, Reason: format.ReasonRawString}},
		},
		{
			name: "raw string on one line",
			src:  "<div>\n<p>{{printf `xy`}}</p>\n</div>\n",
		},
		{
			name: "raw string inside a muxt:fmt region is the region's",
			src:  "<div>\n{{/* muxt:fmt off */}}\n<p>{{printf `x\ny`}}</p>\n{{/* muxt:fmt on */}}\n</div>\n",
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonDirective, Verb: "off"}},
		},
		{
			name: "unread stylesheet and an element inside a muxt:fmt region make one region",
			src:  "{{/* muxt:fmt off */}}\n<p>\nx\n</p>\n{{/* muxt:fmt on */}}\n<p>y</p>\n",
			opts: []format.Option{format.Styles(analysis.WhitespaceOptions{MissingSheets: true})},
			want: []format.Region{{Line: 1, Col: 1, Reason: format.ReasonSheetsUnread}},
		},
		{
			name: "file with no HTML element",
			src:  "Hello,\n  {{.Name}}\nbye\n",
			want: []format.Region{{Line: 1, Col: 1, Reason: format.ReasonNoElement}},
		},
		{
			name: "file with no HTML element on one line",
			src:  "Hello, {{.Name}}\n",
		},
		{
			name: "file with an ignored self-closing tag outside any define",
			src:  "<div/>\n<p>\nx\n</p>\n",
			want: []format.Region{{Line: 1, Col: 1, Reason: format.ReasonSelfClose}},
		},
		{
			name: "file with an ignored self-closing tag in a block",
			src:  "{{block \"a\" .}}<div/>{{end}}\n<p>\nx\n</p>\n",
			want: []format.Region{{Line: 1, Col: 1, Reason: format.ReasonSelfClose}},
		},
		{
			name: "file with a processing instruction the parser reads as text",
			src:  "<div>\n<?x>\n</div>\n",
			want: []format.Region{{Line: 1, Col: 1, Reason: format.ReasonUnparsedMarkup}},
		},
		{
			name: "file with a raw text start tag the parser reads as text",
			src:  "<div>\n<textarea </textarea>\n</div>\n",
			want: []format.Region{{Line: 1, Col: 1, Reason: format.ReasonUnparsedMarkup}},
		},
		{
			name: "text in the head of a file whose body preserves white-space",
			src:  "<html><head><style>body{white-space:pre-wrap}</style>x</head>\n<body>\n<p>a</p>\n</body></html>\n",
			opts: []format.Option{format.Styles(analysis.WhitespaceOptions{AuthorCSSKnown: true})},
			want: []format.Region{{Line: 1, Col: 1, Reason: format.ReasonHeadText}},
		},
		{
			name: "define called where white-space is collapsed",
			src:  "<div>{{template \"a\"}}</div>\n{{define \"a\"}}\n<p>\nx\n</p>\n{{end}}\n",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, got, err := format.SourceRegions("a.gohtml", tt.src, tt.opts...)
			if err != nil {
				t.Fatalf("SourceRegions(%q) error: %v", tt.src, err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("SourceRegions(%q) regions = %v, want %v", tt.src, got, tt.want)
			}
		})
	}
}

// TestSourceRegionsNone: where every element is reindented, nothing is
// left as written, so there is no region, and the text is Source's.
func TestSourceRegionsNone(t *testing.T) {
	for _, tt := range []struct{ name, src string }{
		{"empty", ""},
		{"one line", "<p>hi</p>\n"},
		{"reindented", "<div>\n<p>\nhi\n</p>\n</div>\n"},
		{"actions only", "{{if .A}}\n<p>\n{{.B}}\n</p>\n{{end}}\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			want, err := format.Source("a.gohtml", tt.src)
			if err != nil {
				t.Fatalf("Source(%q) error: %v", tt.src, err)
			}
			got, regions, err := format.SourceRegions("a.gohtml", tt.src)
			if err != nil {
				t.Fatalf("SourceRegions(%q) error: %v", tt.src, err)
			}
			if got != want {
				t.Errorf("SourceRegions(%q) = %q, want Source's %q", tt.src, got, want)
			}
			if len(regions) != 0 {
				t.Errorf("SourceRegions(%q) regions = %v, want none", tt.src, regions)
			}
		})
	}
}
