package format_test

import (
	"slices"
	"testing"

	"github.com/typelate/muxt/internal/template/format"
)

// TestSourceRegions: each row is one behavior. Regions are compared as
// values, so rewording a phrase never fails a row.
func TestSourceRegions(t *testing.T) {
	for _, tt := range []struct {
		name, src string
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
			want: []format.Region{{Line: 2, Col: 1, Reason: format.ReasonShadowHost}},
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
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, got, err := format.SourceRegions("a.gohtml", tt.src)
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
