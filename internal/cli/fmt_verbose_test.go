package cli

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFormatVerbose states what muxt fmt -v prints on standard error: a line
// for each region left as written, and nothing that changes the result.
func TestFormatVerbose(t *testing.T) {
	// The script spans lines, so its lines could have been moved; fmt leaves
	// them. The div around it is reindented.
	const (
		withRegion = "<div>\n<script>\n  x\n</script>\n</div>\n"
		allMoved   = "<div>\n<p>a</p>\n</div>\n"
	)

	t.Run("no -v says nothing of the region", func(t *testing.T) {
		wd := t.TempDir()
		writeTestFile(t, wd, "page.gohtml", withRegion)
		_, stderr, err := runFormat(t, wd, "", "page.gohtml")
		require.NoError(t, err, "muxt fmt page.gohtml")
		assert.Empty(t, stderr, "muxt fmt page.gohtml")
	})

	t.Run("nothing left as written says nothing", func(t *testing.T) {
		wd := t.TempDir()
		writeTestFile(t, wd, "page.gohtml", allMoved)
		_, stderr, err := runFormat(t, wd, "", "-v", "page.gohtml")
		require.NoError(t, err, "muxt fmt -v page.gohtml")
		assert.Empty(t, stderr, "muxt fmt -v page.gohtml")
	})

	t.Run("a file that does not parse prints its error only", func(t *testing.T) {
		wd := t.TempDir()
		writeTestFile(t, wd, "page.gohtml", "<div>\n<script>\n  x\n</script>\n{{if}}\n</div>\n")
		_, stderr, err := runFormat(t, wd, "", "-v", "page.gohtml")
		require.Error(t, err, "muxt fmt -v page.gohtml")
		assert.NotContains(t, stderr, "left as written", "muxt fmt -v page.gohtml")
		assert.Contains(t, stderr, "page.gohtml:", "muxt fmt -v page.gohtml")
	})
}
