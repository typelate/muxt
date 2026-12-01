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

	t.Run("a region is named with its place and reason", func(t *testing.T) {
		wd := t.TempDir()
		writeTestFile(t, wd, "page.gohtml", withRegion)
		stdout, stderr, err := runFormat(t, wd, "", "-v", "page.gohtml")
		require.NoError(t, err, "muxt fmt -v page.gohtml")
		assert.Equal(t, "page.gohtml:2:1: left as written: raw text element\n", stderr, "muxt fmt -v page.gohtml")
		assert.Equal(t, "<div>\n<script>\n  x\n</script>\n</div>\n", stdout, "muxt fmt -v page.gohtml")
	})

	t.Run("the line leaves the output and the exit status of -l", func(t *testing.T) {
		wd := t.TempDir()
		writeTestFile(t, wd, "page.gohtml", "<div>\n<p>a</p>\n<script>\n  x\n</script>\n</div>\n")
		stdout, stderr, err := runFormat(t, wd, "", "-v", "-l", "page.gohtml")
		require.ErrorIs(t, err, errFormatFailed, "muxt fmt -v -l page.gohtml")
		assert.Equal(t, "page.gohtml\n", stdout, "muxt fmt -v -l page.gohtml")
		assert.Equal(t, "page.gohtml:3:1: left as written: raw text element\n", stderr, "muxt fmt -v -l page.gohtml")
	})

	t.Run("the line leaves the exit status alone", func(t *testing.T) {
		wd := t.TempDir()
		writeTestFile(t, wd, "page.gohtml", "<script>\n  x\n</script>\n")
		_, stderr, err := runFormat(t, wd, "", "-v", "-l", "page.gohtml")
		require.NoError(t, err, "muxt fmt -v -l page.gohtml")
		assert.Equal(t, "page.gohtml:1:1: left as written: raw text element\n", stderr, "muxt fmt -v -l page.gohtml")
	})

	t.Run("standard input is named", func(t *testing.T) {
		stdout, stderr, err := runFormat(t, t.TempDir(), withRegion, "-v")
		require.NoError(t, err, "muxt fmt -v < %q", withRegion)
		assert.Equal(t, "<standard input>:2:1: left as written: raw text element\n", stderr, "muxt fmt -v < %q", withRegion)
		assert.Equal(t, withRegion, stdout, "muxt fmt -v < %q", withRegion)
	})

	t.Run("lines come in source order, once per file", func(t *testing.T) {
		wd := t.TempDir()
		const page = "<div>\n<script>\n  x\n</script>\n<style>\n  y\n</style>\n</div>\n"
		writeTestFile(t, wd, "page.gohtml", page)
		writeTestFile(t, wd, "other.gohtml", "<textarea>\n  z\n</textarea>\n")
		_, stderr, err := runFormat(t, wd, "", "-v", "page.gohtml", "other.gohtml")
		require.NoError(t, err, "muxt fmt -v page.gohtml other.gohtml")
		const want = "page.gohtml:2:1: left as written: raw text element\n" +
			"page.gohtml:5:1: left as written: raw text element\n" +
			"other.gohtml:1:1: left as written: raw text element\n"
		assert.Equal(t, want, stderr, "muxt fmt -v page.gohtml other.gohtml")
	})

	t.Run("the stylesheet line comes first", func(t *testing.T) {
		wd := staticAssetsModule(t)
		writeTestFile(t, wd, "page.gohtml", "<link rel=\"stylesheet\" href=\"/static/gone.css\">\n<div>\n<p>a</p>\n</div>\n")
		_, stderr, _ := runFormat(t, wd, "", "-v", "-l", "page.gohtml")
		const want = "page.gohtml:1:1: stylesheet \"/static/gone.css\" could not be read; elements are left as written\n" +
			"page.gohtml:1:1: left as written: CSS is unknown: a stylesheet could not be read or parsed\n"
		assert.Equal(t, want, stderr, "muxt fmt -v -l page.gohtml")
	})

	t.Run("a file formatted twice for its names prints once", func(t *testing.T) {
		const (
			goMod  = "module example.com/m\n\ngo 1.22\n"
			embed  = "package m\n\nimport \"embed\"\n\n//go:embed *.gohtml\nvar f embed.FS\n"
			define = `{{define "GET  /x/{id}  M( ctx , id )"}}<p>{{.}}</p>{{end}}` + "\n" + withRegion
			pinned = "<div>\n\t{{/* muxt:fmt off */}}\n{{template \"GET  /x/{id}  M( ctx , id )\" .}}\n</div>\n"
		)
		wd := t.TempDir()
		writeTestFile(t, wd, "go.mod", goMod)
		writeTestFile(t, wd, "t.go", embed)
		writeTestFile(t, wd, "a.gohtml", define)
		writeTestFile(t, wd, "b.gohtml", pinned)
		_, stderr, err := runFormat(t, wd, "", "-v", ".")
		require.NoError(t, err, "muxt fmt -v .")
		const want = "a.gohtml:3:1: left as written: raw text element\n" +
			"b.gohtml:2:2: left as written: muxt:fmt off\n"
		assert.Equal(t, want, stderr, "muxt fmt -v .")
	})

	t.Run("a file that does not parse prints its error only", func(t *testing.T) {
		wd := t.TempDir()
		writeTestFile(t, wd, "page.gohtml", "<div>\n<script>\n  x\n</script>\n{{if}}\n</div>\n")
		_, stderr, err := runFormat(t, wd, "", "-v", "page.gohtml")
		require.Error(t, err, "muxt fmt -v page.gohtml")
		assert.Equal(t, "page.gohtml:5:5: missing value for if\n", stderr, "muxt fmt -v page.gohtml")
	})
}
