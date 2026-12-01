package format

import (
	"testing"

	"github.com/typelate/htt"
	"github.com/typelate/htt/lex"

	analysis "github.com/typelate/muxt/internal/analysis/html"
)

// TestOpaqueReasonOfUnknownCSS: an element whose white-space is unknown
// is written as it is for the reason the analysis found, and the first
// reason of an element stays.
func TestOpaqueReasonOfUnknownCSS(t *testing.T) {
	for _, tt := range []struct {
		name string
		src  string
		opts analysis.WhitespaceOptions
		want Reason
	}{
		{
			name: "stylesheet that could not be read",
			src:  "<p>\nx\n</p>\n",
			opts: analysis.WhitespaceOptions{MissingSheets: true},
			want: ReasonSheetsUnread,
		},
		{
			name: "rule that may match sets white-space",
			src:  "<style>.a{white-space:pre}</style>\n<p class=\"{{.C}}\">\nx\n</p>\n",
			opts: analysis.WhitespaceOptions{AuthorCSSKnown: true},
			want: ReasonRuleMayMatch,
		},
		{
			name: "action in the style attribute",
			src:  "<p style=\"{{.S}}\">\nx\n</p>\n",
			opts: analysis.WhitespaceOptions{AuthorCSSKnown: true},
			want: ReasonStyleMayChange,
		},
		{
			name: "class and no package embedding the file",
			src:  "<p class=\"a\">\nx\n</p>\n",
			want: ReasonNoPackage,
		},
		{
			name: "two causes keep the first the analysis finds",
			src:  "<p class=\"{{.C}}\" style=\"{{.S}}\">\nx\n</p>\n",
			want: ReasonStyleMayChange,
		},
		{
			name: "known preserve with no cause",
			src:  "<p style=\"white-space: pre\">\nx\n</p>\n",
			want: ReasonPreservedByCSS,
		},
		{
			name: "raw text element keeps its nature over a cause",
			src:  "<script class=\"a\">\nx\n</script>\n",
			want: ReasonRawText,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tree, err := htt.ParseTree("a.gohtml", "a.gohtml", tt.src, nil, lex.Options{
				EmitComment: true,
				ParseHTML:   true,
				BreakOK:     true,
				ContinueOK:  true,
			})
			if err != nil {
				t.Fatalf("parsing %q: %v", tt.src, err)
			}
			styles, unknown := analysis.ComputeWhitespaceCauses([]*htt.Tree{tree}, tt.opts)
			why := make(causes, len(unknown))
			for el, cause := range unknown {
				why[el] = blame{reason: reasonOf(cause), at: noPlace}
			}
			cls := classifyModes(tree.Root, styles, nil, why)
			var got Reason
			for _, n := range cls.opaque {
				if el, ok := n.(*htt.HTMLElementNode); ok && el.TagName != "style" {
					got = cls.why[el].reason
					break
				}
			}
			if got != tt.want {
				t.Errorf("classifyModes(%q) reason = %v, want %v", tt.src, got, tt.want)
			}
		})
	}
}
