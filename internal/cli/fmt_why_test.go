package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/typelate/muxt/internal/header"
)

// staticAssetsModule writes a module whose package embeds *.gohtml and
// serves assets/ at /static/, with assets/app.css in it, and returns its
// directory.
func staticAssetsModule(t *testing.T) string {
	t.Helper()
	wd := t.TempDir()
	writeStaticAssetsModule(t, wd)
	return wd
}

// writeStaticAssetsModule writes the module staticAssetsModule describes
// in dir, which exists.
func writeStaticAssetsModule(t *testing.T, dir string) {
	t.Helper()
	writeTestFile(t, dir, "go.mod", "module example.com/m\n\ngo 1.22\n")
	writeTestFile(t, dir, "t.go", "package m\n\nimport \"embed\"\n\n//go:embed *.gohtml\nvar f embed.FS\n")
	require.NoError(t, os.Mkdir(filepath.Join(dir, "assets"), 0o755))
	writeTestFile(t, dir, filepath.Join("assets", "app.css"), ".code{white-space:pre}\n")
	writeTestFile(t, dir, "template_routes.go", header.Format([]string{"--input-static-assets-directory=assets", "--output-static-assets-path=/static"}, "v1")+"package m\n")
}

// unembeddedModule writes a module whose package embeds layout.gohtml
// alone, so no file written beside it is embedded, and returns its
// directory.
func unembeddedModule(t *testing.T) string {
	t.Helper()
	wd := t.TempDir()
	writeTestFile(t, wd, "go.mod", "module example.com/m\n\ngo 1.22\n")
	writeTestFile(t, wd, "t.go", "package m\n\nimport \"embed\"\n\n//go:embed layout.gohtml\nvar f embed.FS\n")
	writeTestFile(t, wd, "layout.gohtml", "<p>{{.X}}</p>\n")
	return wd
}

// TestFormatNotesUnembeddedFile states the note for a file no Go package
// embeds: its class and id are matched against no stylesheet muxt knows of.
func TestFormatNotesUnembeddedFile(t *testing.T) {
	const note = "warning: %s: no Go package embeds this file; elements with a class or id are left as written\n"

	t.Run("a file with a class", func(t *testing.T) {
		wd := unembeddedModule(t)
		writeTestFile(t, wd, "page.gohtml", "<div class=\"code\">{{.X}}</div>\n")
		_, stderr, err := runFormat(t, wd, "", "-l", "page.gohtml")
		require.NoError(t, err, "muxt fmt -l page.gohtml")
		assert.Equal(t, fmt.Sprintf(note, "page.gohtml"), stderr, "muxt fmt -l page.gohtml")
	})

	// The note is true: the package in the directory embeds another file,
	// so its stylesheets are not known to be this file's.
	t.Run("a file with a class is left as written", func(t *testing.T) {
		wd := unembeddedModule(t)
		const page = "<div class=\"code\">\n      <p>a</p>\n</div>\n<div>\n      <p>b</p>\n</div>\n"
		writeTestFile(t, wd, "page.gohtml", page)
		stdout, _, err := runFormat(t, wd, "", "page.gohtml")
		require.NoError(t, err, "muxt fmt page.gohtml")
		assert.Equal(t, page, stdout, "muxt fmt page.gohtml")
	})

	t.Run("a file outside any module", func(t *testing.T) {
		wd := t.TempDir()
		writeTestFile(t, wd, "page.gohtml", "<div class=\"code\">{{.X}}</div>\n")
		_, stderr, err := runFormat(t, wd, "", "-l", "page.gohtml")
		require.NoError(t, err, "muxt fmt -l page.gohtml")
		assert.Equal(t, fmt.Sprintf(note, "page.gohtml"), stderr, "muxt fmt -l page.gohtml")
	})

	t.Run("an embedded file says nothing", func(t *testing.T) {
		wd := unembeddedModule(t)
		writeTestFile(t, wd, "layout.gohtml", "<div class=\"code\">{{.X}}</div>\n")
		_, stderr, err := runFormat(t, wd, "", "-l", "layout.gohtml")
		require.NoError(t, err, "muxt fmt -l layout.gohtml")
		assert.Empty(t, stderr, "muxt fmt -l layout.gohtml")
	})

	t.Run("two files say it once", func(t *testing.T) {
		wd := unembeddedModule(t)
		writeTestFile(t, wd, "a.gohtml", "<div class=\"code\">{{.X}}</div>\n")
		writeTestFile(t, wd, "b.gohtml", "<div id=\"code\">{{.X}}</div>\n")
		_, stderr, err := runFormat(t, wd, "", "-l", "a.gohtml", "b.gohtml")
		require.NoError(t, err, "muxt fmt -l a.gohtml b.gohtml")
		assert.Equal(t, fmt.Sprintf(note, "a.gohtml"), stderr, "muxt fmt -l a.gohtml b.gohtml")
	})

	t.Run("a file with no class or id says nothing", func(t *testing.T) {
		wd := unembeddedModule(t)
		writeTestFile(t, wd, "page.gohtml", "<div>{{.X}}</div>\n")
		_, stderr, err := runFormat(t, wd, "", "-l", "page.gohtml")
		require.NoError(t, err, "muxt fmt -l page.gohtml")
		assert.Empty(t, stderr, "muxt fmt -l page.gohtml")
	})
}

// TestFormatSaysWhy states what muxt fmt prints when it cannot read the
// CSS of a page, so a file left as written is not mistaken for one that is
// formatted.
func TestFormatSaysWhy(t *testing.T) {
	t.Run("a served sheet whose file is not there is an error", func(t *testing.T) {
		wd := staticAssetsModule(t)
		writeTestFile(t, wd, "page.gohtml", "<link rel=\"stylesheet\" href=\"/static/gone.css\">\n<div class=\"code\">\n<p>a</p>\n</div>\n")
		_, stderr, _ := runFormat(t, wd, "", "-l", "page.gohtml")
		assert.Equal(t, "page.gohtml:1:1: stylesheet \"/static/gone.css\" could not be read; elements are left as written\n", stderr, "muxt fmt -l page.gohtml")
	})

	// A sheet nobody read may style any element, so the line does not
	// name the ones with a class or id.
	t.Run("a sheet that could not be read leaves an element with no class as written", func(t *testing.T) {
		wd := staticAssetsModule(t)
		const element = "<div>\n      <p>a</p>\n</div>\n"
		for _, tt := range []struct{ href, want string }{
			{href: "/static/app.css", want: "<div>\n\t<p>a</p>\n</div>\n"},
			{href: "/static/gone.css", want: element},
		} {
			link := "<link rel=\"stylesheet\" href=\"" + tt.href + "\">\n"
			writeTestFile(t, wd, "page.gohtml", link+element)
			stdout, _, _ := runFormat(t, wd, "", "page.gohtml")
			assert.Equal(t, link+tt.want, stdout, "muxt fmt page.gohtml, linking %s", tt.href)
		}
	})

	t.Run("an import that is not there is placed in its sheet", func(t *testing.T) {
		wd := staticAssetsModule(t)
		writeTestFile(t, wd, filepath.Join("assets", "main.css"), ".a{color:red}\n@import \"gone.css\";\n")
		writeTestFile(t, wd, "page.gohtml", "<link rel=\"stylesheet\" href=\"/static/main.css\">\n{{.X}}\n")
		_, stderr, err := runFormat(t, wd, "", "-l", "page.gohtml")
		require.Error(t, err, "muxt fmt -l page.gohtml")
		assert.Equal(t, "assets/main.css:2:1: stylesheet \"/static/gone.css\" could not be read; elements are left as written\n", stderr, "muxt fmt -l page.gohtml")
	})

	t.Run("a sheet on another site is a warning", func(t *testing.T) {
		wd := staticAssetsModule(t)
		writeTestFile(t, wd, "page.gohtml", "<link rel=\"stylesheet\" href=\"https://cdn.example.com/x.css\">\n<div class=\"code\">\n<p>a</p>\n</div>\n")
		_, stderr, _ := runFormat(t, wd, "", "-l", "page.gohtml")
		assert.Equal(t, "warning: page.gohtml:1:1: stylesheet \"https://cdn.example.com/x.css\" could not be read; elements are left as written\n", stderr, "muxt fmt -l page.gohtml")
	})

	t.Run("a sheet no static assets route serves is a warning", func(t *testing.T) {
		wd := staticAssetsModule(t)
		writeTestFile(t, wd, "page.gohtml", "<link rel=\"stylesheet\" href=\"/styles.css\">\n{{.X}}\n")
		_, stderr, err := runFormat(t, wd, "", "-l", "page.gohtml")
		require.NoError(t, err, "muxt fmt -l page.gohtml")
		assert.Equal(t, "warning: page.gohtml:1:1: stylesheet \"/styles.css\" could not be read; elements are left as written\n", stderr, "muxt fmt -l page.gohtml")
	})

	t.Run("a sheet is named once per run", func(t *testing.T) {
		wd := staticAssetsModule(t)
		writeTestFile(t, wd, "layout.gohtml", "<link rel=\"stylesheet\" href=\"/static/gone.css\">\n")
		names := []string{"layout.gohtml"}
		for _, name := range []string{"a", "b", "c", "d", "e"} {
			writeTestFile(t, wd, name+".gohtml", "<p>{{.X}}</p>\n")
			names = append(names, name+".gohtml")
		}
		_, stderr, _ := runFormat(t, wd, "", append([]string{"-l"}, names...)...)
		assert.Equal(t, "layout.gohtml:1:1: stylesheet \"/static/gone.css\" could not be read; elements are left as written\n", stderr, "muxt fmt -l %s", strings.Join(names, " "))
	})

	t.Run("a warning for the same reference does not stand in for the error", func(t *testing.T) {
		root := t.TempDir()
		const link = "<link rel=\"stylesheet\" href=\"/static/gone.css\">\n"
		for _, dir := range []string{"outside", "m"} {
			require.NoError(t, os.Mkdir(filepath.Join(root, dir), 0o755))
		}
		writeTestFile(t, root, filepath.Join("outside", "x.gohtml"), link)
		writeStaticAssetsModule(t, filepath.Join(root, "m"))
		writeTestFile(t, root, filepath.Join("m", "layout.gohtml"), link)
		_, stderr, err := runFormat(t, root, "", "-l", filepath.Join("outside", "x.gohtml"), filepath.Join("m", "layout.gohtml"))
		require.Error(t, err, "muxt fmt -l outside/x.gohtml m/layout.gohtml")
		want := "warning: outside/x.gohtml:1:1: stylesheet \"/static/gone.css\" could not be read; elements are left as written\n" +
			"m/layout.gohtml:1:1: stylesheet \"/static/gone.css\" could not be read; elements are left as written\n"
		assert.Equal(t, want, stderr, "muxt fmt -l outside/x.gohtml m/layout.gohtml")
	})

	t.Run("two packages' missing files are two sheets", func(t *testing.T) {
		root := t.TempDir()
		const link = "<link rel=\"stylesheet\" href=\"/static/gone.css\">\n"
		for _, dir := range []string{"a", "b"} {
			require.NoError(t, os.Mkdir(filepath.Join(root, dir), 0o755))
			writeStaticAssetsModule(t, filepath.Join(root, dir))
			writeTestFile(t, root, filepath.Join(dir, "layout.gohtml"), link)
		}
		_, stderr, err := runFormat(t, root, "", "-l", filepath.Join("a", "layout.gohtml"), filepath.Join("b", "layout.gohtml"))
		require.Error(t, err, "muxt fmt -l a/layout.gohtml b/layout.gohtml")
		want := "a/layout.gohtml:1:1: stylesheet \"/static/gone.css\" could not be read; elements are left as written\n" +
			"b/layout.gohtml:1:1: stylesheet \"/static/gone.css\" could not be read; elements are left as written\n"
		assert.Equal(t, want, stderr, "muxt fmt -l a/layout.gohtml b/layout.gohtml")
	})

	t.Run("standard input says nothing", func(t *testing.T) {
		wd := staticAssetsModule(t)
		for _, href := range []string{"/static/gone.css", "https://cdn.example.com/x.css"} {
			input := "<link rel=\"stylesheet\" href=\"" + href + "\">\n<div class=\"code\">\n<p>a</p>\n</div>\n"
			_, stderr, err := runFormat(t, wd, input)
			require.NoError(t, err, "muxt fmt < %q", input)
			assert.Empty(t, stderr, "muxt fmt < %q", input)
		}
	})

	t.Run("a package that fails to load adds nothing", func(t *testing.T) {
		wd := staticAssetsModule(t)
		writeTestFile(t, wd, "t.go", "package m\n\nimport \"embed\"\n\n//go:embed *.gohtml *.txt\nvar f embed.FS\n")
		writeTestFile(t, wd, "page.gohtml", "<link rel=\"stylesheet\" href=\"/static/gone.css\">\n<link rel=\"stylesheet\" href=\"/styles.css\">\n{{.X}}\n")
		_, stderr, err := runFormat(t, wd, "", "-l", "page.gohtml")
		require.Error(t, err, "muxt fmt -l page.gohtml")
		assert.Equal(t, "t.go:5:21: pattern *.txt: no matching files found\n", stderr, "muxt fmt -l page.gohtml")
	})

	t.Run("a warning leaves the exit status of -l", func(t *testing.T) {
		wd := staticAssetsModule(t)
		const link = "<link rel=\"stylesheet\" href=\"https://cdn.example.com/x.css\">\n"
		writeTestFile(t, wd, "same.gohtml", link+"{{.X}}\n")
		writeTestFile(t, wd, "differs.gohtml", link+"{{ .X }}\n")
		stdout, _, err := runFormat(t, wd, "", "-l", "same.gohtml")
		require.NoError(t, err, "muxt fmt -l same.gohtml")
		assert.Empty(t, stdout, "muxt fmt -l same.gohtml")
		stdout, _, err = runFormat(t, wd, "", "-l", "differs.gohtml")
		require.Error(t, err, "muxt fmt -l differs.gohtml")
		assert.Equal(t, "differs.gohtml\n", stdout, "muxt fmt -l differs.gohtml")
	})

	t.Run("a served sheet whose file is not there does not stop -w", func(t *testing.T) {
		wd := staticAssetsModule(t)
		const link = "<link rel=\"stylesheet\" href=\"/static/gone.css\">\n"
		// An action's spacing is formatted whatever the CSS is.
		writeTestFile(t, wd, "page.gohtml", link+"{{ .X }}\n")
		_, _, err := runFormat(t, wd, "", "-w", "page.gohtml")
		require.Error(t, err, "muxt fmt -w page.gohtml")
		got, err := os.ReadFile(filepath.Join(wd, "page.gohtml"))
		require.NoError(t, err, "reading page.gohtml")
		assert.Equal(t, link+"{{.X}}\n", string(got), "page.gohtml after muxt fmt -w")
	})

	// The page is left as written, so no mode finds a difference: the
	// exit status is the line's alone.
	for _, args := range [][]string{{}, {"-l"}, {"-d"}, {"-w"}} {
		t.Run("a served sheet whose file is not there exits 1 with "+strings.Join(args, " "), func(t *testing.T) {
			wd := staticAssetsModule(t)
			writeTestFile(t, wd, "page.gohtml", "<link rel=\"stylesheet\" href=\"/static/gone.css\">\n<div class=\"code\">\n<p>a</p>\n</div>\n")
			_, _, err := runFormat(t, wd, "", append(args, "page.gohtml")...)
			require.Error(t, err, "muxt fmt %s page.gohtml", strings.Join(args, " "))
		})
	}
}
