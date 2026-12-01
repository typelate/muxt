package format_test

import (
	"testing"

	"github.com/typelate/muxt/internal/template/format"
)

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
