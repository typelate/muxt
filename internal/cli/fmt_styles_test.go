package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/typelate/htt"
	"github.com/typelate/htt/lex"

	htmlanalysis "github.com/typelate/muxt/internal/analysis/html"
	"github.com/typelate/muxt/internal/diagnostic"
	"github.com/typelate/muxt/internal/header"
)

func TestFormatStyles(t *testing.T) {
	wd := t.TempDir()
	writeTestFile(t, wd, "go.mod", "module example.com\n\ngo 1.25\n")
	writeTestFile(t, wd, "templates.go", "package main\n\nimport (\n\t\"embed\"\n\t\"html/template\"\n)\n\n//go:embed *.gohtml\nvar templateSource embed.FS\n\nvar templates = template.Must(template.ParseFS(templateSource, \"*\"))\n")
	require.NoError(t, os.Mkdir(filepath.Join(wd, "assets"), 0o755))
	writeTestFile(t, wd, filepath.Join("assets", "app.css"), ".code{white-space:pre}")
	writeTestFile(t, wd, "template_routes.go", header.Format([]string{"--input-static-assets-directory=assets", "--output-static-assets-path=/static"}, "v1")+"package main\n")

	parse := func(source string) []*htt.Tree {
		t.Helper()
		tree, err := htt.ParseTree("t.gohtml", "t.gohtml", source, nil, lex.NewOptions())
		require.NoError(t, err, "ParseTree(%q)", source)
		return []*htt.Tree{tree}
	}
	const linked = `<link rel="stylesheet" href="/static/app.css"><div class="code"></div>`
	appCSS := []htmlanalysis.Stylesheet{{Filename: "/static/app.css", Text: ".code{white-space:pre}"}}

	t.Run("a linked sheet", func(t *testing.T) {
		files := parse(linked)
		got, unread, err := formatStyles(wd, true, files, nil)
		require.NoError(t, err, "formatStyles()")
		assert.Equal(t, htmlanalysis.WhitespaceOptions{Sheets: appCSS, AuthorCSSKnown: true}, got, "formatStyles(%q)", linked)
		assert.Empty(t, unread, "formatStyles(%q) unread", linked)
	})
	t.Run("a missing sheet", func(t *testing.T) {
		const source = `<link rel="stylesheet" href="/static/gone.css">`
		got, unread, err := formatStyles(wd, true, parse(source), nil)
		require.NoError(t, err, "formatStyles()")
		assert.Equal(t, htmlanalysis.WhitespaceOptions{AuthorCSSKnown: true, MissingSheets: true}, got, "formatStyles(%q)", source)
		assert.Equal(t, []htmlanalysis.UnreadSheet{{Reference: "/static/gone.css", Place: diagnostic.Place{File: "t.gohtml", Line: 1, Column: 1}, Served: true, File: filepath.Join(wd, "assets", "gone.css")}}, unread, "formatStyles(%q) unread", source)
	})
	t.Run("a missing import is placed in its sheet's file", func(t *testing.T) {
		writeTestFile(t, wd, filepath.Join("assets", "main.css"), "a{}\n@import \"gone.css\";\n")
		const source = `<link rel="stylesheet" href="/static/main.css">`
		_, unread, err := formatStyles(wd, true, parse(source), nil)
		require.NoError(t, err, "formatStyles()")
		want := []htmlanalysis.UnreadSheet{{Reference: "/static/gone.css", Place: diagnostic.Place{File: filepath.Join(wd, "assets", "main.css"), Line: 2, Column: 1}, Served: true, File: filepath.Join(wd, "assets", "gone.css")}}
		assert.Equal(t, want, unread, "formatStyles(%q) unread", source)
	})
	t.Run("no package", func(t *testing.T) {
		got, unread, err := formatStyles(wd, false, parse(linked), nil)
		require.NoError(t, err, "formatStyles()")
		assert.Equal(t, htmlanalysis.WhitespaceOptions{MissingSheets: true}, got, "formatStyles(%q) without a package", linked)
		assert.Equal(t, []htmlanalysis.UnreadSheet{{Reference: "/static/app.css", Place: diagnostic.Place{File: "t.gohtml", Line: 1, Column: 1}}}, unread, "formatStyles(%q) without a package unread", linked)
	})
	t.Run("a link in a context tree", func(t *testing.T) {
		files, context := parse(`<div class="code"></div>`), parse(linked)
		got, _, err := formatStyles(wd, true, files, context)
		require.NoError(t, err, "formatStyles()")
		assert.Equal(t, htmlanalysis.WhitespaceOptions{Context: context, Sheets: appCSS, AuthorCSSKnown: true}, got, "formatStyles(%q) with context %q", `<div class="code"></div>`, linked)
	})
}
