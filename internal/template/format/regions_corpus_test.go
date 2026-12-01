package format

import (
	"testing"

	analysis "github.com/typelate/muxt/internal/analysis/html"
)

// TestCorpusRegionsHaveReasons formats every fixture the three ways a
// command can know its CSS and fails on a region with no reason: a
// decision site that forgot to record one would otherwise lose its region
// without a word.
func TestCorpusRegionsHaveReasons(t *testing.T) {
	total := 0
	defer func() {
		if total == 0 {
			t.Error("no fixture has a region: the corpus checks nothing")
		}
	}()
	for _, filename := range fixtureFiles(t) {
		fx := readFixture(t, filename)
		for _, tt := range []struct {
			name string
			opts analysis.WhitespaceOptions
		}{
			{"plain", analysis.WhitespaceOptions{}},
			{"author CSS known", analysis.WhitespaceOptions{Sheets: fx.sheets, AuthorCSSKnown: true}},
			{"missing sheets", analysis.WhitespaceOptions{Sheets: fx.sheets, MissingSheets: true}},
		} {
			t.Run(fixtureName(filename)+"/"+tt.name, func(t *testing.T) {
				_, regions, err := SourceRegions("input.gohtml", fx.input, Styles(tt.opts))
				if err != nil {
					t.Fatalf("SourceRegions(input) error: %v", err)
				}
				total += len(regions)
				for _, r := range regions {
					if r.Reason == ReasonNone {
						t.Errorf("SourceRegions(input) has a region at %d:%d with no reason", r.Line, r.Col)
					}
				}
			})
		}
	}
}
