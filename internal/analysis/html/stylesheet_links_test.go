package analysis

import (
	"errors"
	"io/fs"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/typelate/htt"

	"github.com/typelate/muxt/internal/diagnostic"
)

func TestResolveStylesheets(t *testing.T) {
	file := func(text string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(text)} }
	assets := []StaticAssets{
		{Prefix: "/static/", PathMethod: "ReadStatic", Files: fstest.MapFS{
			"app.css":     file(`@import "parts/b.css";p{color:red}`),
			"parts/b.css": file(`@import "../app.css";`),
			"x.css":       file(`div{}`),
			"_draft.css":  file(`p{}`),
		}},
		{Prefix: "/static/x/", Files: fstest.MapFS{"y.css": file(``)}},
	}
	for _, test := range []struct {
		source  string
		want    []string
		missing bool
	}{
		{source: `<p>x</p>`},
		{source: `<link rel="stylesheet" href="/static/x.css">`, want: []string{"/static/x.css"}},
		{source: `<link rel="Stylesheet preload" href="static/x.css">`, want: []string{"/static/x.css"}},
		{source: `<link rel="stylesheet" href="/static/app.css">`, want: []string{"/static/app.css", "/static/parts/b.css"}},
		{source: `<link rel="stylesheet" href="{{.Path.ReadStatic}}x.css">`, want: []string{"/static/x.css"}},
		{source: `<link rel="stylesheet" href="{{$.Path.ReadStatic}}x.css">`, want: []string{"/static/x.css"}},
		// A parenthesized whole pipeline evaluates as its inlined form,
		// which is what muxt fmt writes.
		{source: `<link rel="stylesheet" href="{{(.Path.ReadStatic)}}x.css">`, want: []string{"/static/x.css"}},
		{source: `<link rel="stylesheet" href="{{(($.Path.ReadStatic))}}x.css">`, want: []string{"/static/x.css"}},
		{source: `<link rel="stylesheet" href="{{(.Path.ReadStatic | printf "%s")}}x.css">`, missing: true},
		{source: `<link rel="stylesheet" href="/static/x/y.css">`, want: []string{"/static/x/y.css"}},
		{source: `<link rel="icon" href="https://cdn.example/a.css">`},
		{source: `<link rel="stylesheet" href="https://cdn.example/a.css">`, missing: true},
		{source: `<link rel="stylesheet" href="//cdn.example/a.css">`, missing: true},
		{source: `<link rel="stylesheet" href="/other/a.css">`, missing: true},
		{source: `<link rel="stylesheet" href="/static/nope.css">`, missing: true},
		{source: `<link rel="stylesheet" href="/static/parts/">`, missing: true},
		{source: `<link rel="stylesheet" href="/static/_draft.css">`, missing: true},
		{source: `<link rel="stylesheet" href="{{.CSS}}">`, missing: true},
		{source: `<link rel="stylesheet" href="{{.Path.ReadStatic | printf "%s"}}x.css">`, missing: true},
		{source: `<link rel="{{.Rel}}" href="/static/x.css">`, missing: true},
		{source: `<style>@import "/static/x.css";</style>`, want: []string{"/static/x.css"}},
		{source: `<style>@import "/elsewhere.css";</style>`, missing: true},
		{source: `{{if .X}}<link rel="stylesheet" href="/static/x.css">{{end}}`, want: []string{"/static/x.css"}},
		{source: `{{define "head"}}<link rel="stylesheet" href="/static/x.css">{{end}}`, want: []string{"/static/x.css"}},
		{source: `<link {{if .X}}rel="stylesheet"{{end}} href="/static/x.css">`, missing: true},
		{source: `<link rel="stylesheet" href="/static/x.css?v=2#top">`, want: []string{"/static/x.css"}},
		{source: `<link rel=stylesheet href=/static/x.css>`, want: []string{"/static/x.css"}},
	} {
		t.Run(test.source, func(t *testing.T) {
			trees := []*htt.Tree{parseWhitespaceTree(t, "t.gohtml", test.source)}
			sheets, unread, err := ResolveStylesheets(trees, assets)
			if err != nil {
				t.Fatalf("ResolveStylesheets(%q) error: %v", test.source, err)
			}
			missing := len(unread) > 0
			var got []string
			for _, sheet := range sheets {
				got = append(got, sheet.Filename)
			}
			if !slices.Equal(got, test.want) || missing != test.missing {
				t.Errorf("ResolveStylesheets(%q) = %v, %v; want %v, %v", test.source, got, missing, test.want, test.missing)
			}
		})
	}
}

// permissionFS fails every Open with fs.ErrPermission.
type permissionFS struct{}

func (permissionFS) Open(name string) (fs.File, error) {
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
}

func TestResolveStylesheetsReadError(t *testing.T) {
	const source = `<link rel="stylesheet" href="/static/x.css">`
	trees := []*htt.Tree{parseWhitespaceTree(t, "t.gohtml", source)}
	_, _, err := ResolveStylesheets(trees, []StaticAssets{{Prefix: "/static/", Files: permissionFS{}}})
	if !errors.Is(err, fs.ErrPermission) {
		t.Errorf("ResolveStylesheets(%q) error = %v, want fs.ErrPermission", source, err)
	}
}

// TestResolvedStylesheetsWhitespace classifies a span with class x, which
// blk.css makes block and pre.css preserves white-space in, when the sheet
// may not apply.
func TestResolvedStylesheetsWhitespace(t *testing.T) {
	file := func(text string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(text)} }
	assets := []StaticAssets{{Prefix: "/static/", PathMethod: "ReadStatic", Files: fstest.MapFS{
		"blk.css":      file(`.x{display:block}`),
		"pre.css":      file(`.x{white-space:pre}`),
		"imp.css":      file(`@import "blk.css";`),
		"print.css":    file(`@import "blk.css" print;`),
		"supports.css": file(`@import "blk.css" supports(display:grid);`),
		"all.css":      file(`@import "blk.css" all;`),
	}}}
	const (
		blk = `<link rel="stylesheet" href="/static/blk.css">`
		pre = `<link rel="stylesheet" href="/static/pre.css">`
		imp = `<link rel="stylesheet" href="/static/imp.css">`
	)
	block := Whitespace{DisplayBlock, WhiteSpaceCollapse}
	for _, test := range []struct {
		source string
		want   Whitespace
	}{
		{source: blk + `<span class="x"></span>`, want: block},
		{source: pre + `<span class="x"></span>`, want: Whitespace{DisplayInline, WhiteSpacePreserve}},
		{source: imp + `<span class="x"></span>`, want: block},
		{source: `{{if .X}}` + blk + `{{end}}<span class="x"></span>`, want: Whitespace{DisplayUnknown, WhiteSpaceCollapse}},
		{source: `{{if .X}}` + pre + `{{end}}<span class="x"></span>`, want: Whitespace{DisplayInline, WhiteSpaceUnknown}},
		{source: `{{range .}}` + blk + `{{end}}<span class="x"></span>`, want: Whitespace{DisplayUnknown, WhiteSpaceCollapse}},
		{source: `{{with .X}}` + blk + `{{end}}<span class="x"></span>`, want: Whitespace{DisplayUnknown, WhiteSpaceCollapse}},
		{source: `{{if .X}}` + imp + `{{end}}<span class="x"></span>`, want: Whitespace{DisplayUnknown, WhiteSpaceCollapse}},
		{source: `{{if .X}}` + blk + `{{end}}` + blk + `<span class="x"></span>`, want: block},
		{source: blk + `{{if .X}}` + blk + `{{end}}<span class="x"></span>`, want: block},
		{source: `{{if .X}}` + imp + `{{end}}` + blk + `<span class="x"></span>`, want: block},
		{source: `{{if .X}}` + blk + `{{end}}` + imp + `<span class="x"></span>`, want: block},
		{source: `{{if .X}}` + imp + `{{end}}` + imp + `<span class="x"></span>`, want: block},
		{source: `<link rel="stylesheet" media="print" href="/static/blk.css"><span class="x"></span>`, want: Whitespace{DisplayUnknown, WhiteSpaceCollapse}},
		{source: `<link rel="stylesheet" media="{{.M}}" href="/static/blk.css"><span class="x"></span>`, want: Whitespace{DisplayUnknown, WhiteSpaceCollapse}},
		{source: `<link rel="stylesheet" media="all" href="/static/blk.css"><span class="x"></span>`, want: block},
		{source: `<link rel="stylesheet" media="" href="/static/blk.css"><span class="x"></span>`, want: block},
		{source: `<link rel="alternate stylesheet" href="/static/blk.css"><span class="x"></span>`, want: Whitespace{DisplayUnknown, WhiteSpaceCollapse}},
		{source: `<link rel="stylesheet" disabled href="/static/blk.css"><span class="x"></span>`, want: Whitespace{DisplayUnknown, WhiteSpaceCollapse}},
		{source: `<template>` + blk + `</template><span class="x"></span>`, want: Whitespace{DisplayUnknown, WhiteSpaceCollapse}},
		{source: `<noscript>` + blk + `</noscript><span class="x"></span>`, want: Whitespace{DisplayUnknown, WhiteSpaceCollapse}},
		{source: `<link rel="stylesheet" href="/static/print.css"><span class="x"></span>`, want: Whitespace{DisplayUnknown, WhiteSpaceCollapse}},
		{source: `<link rel="stylesheet" href="/static/supports.css"><span class="x"></span>`, want: Whitespace{DisplayUnknown, WhiteSpaceCollapse}},
		{source: `<link rel="stylesheet" href="/static/all.css"><span class="x"></span>`, want: block},
		{source: `<style>@import "/static/blk.css" print;</style><span class="x"></span>`, want: Whitespace{DisplayUnknown, WhiteSpaceCollapse}},
		{source: `{{if .X}}<style>@import "/static/blk.css";</style>{{end}}<span class="x"></span>`, want: Whitespace{DisplayUnknown, WhiteSpaceCollapse}},
	} {
		t.Run(test.source, func(t *testing.T) {
			trees := []*htt.Tree{parseWhitespaceTree(t, "t.gohtml", test.source)}
			sheets, unread, err := ResolveStylesheets(trees, assets)
			if err != nil || len(unread) > 0 {
				t.Fatalf("ResolveStylesheets(%q) = _, %+v, %v; want no unread sheet and no error", test.source, unread, err)
			}
			el := queryElement(t, trees, `span`)
			got := ComputeWhitespace(trees, WhitespaceOptions{Sheets: sheets, AuthorCSSKnown: true})[el]
			if got != test.want {
				t.Errorf("ComputeWhitespace(%q) with its resolved sheets [span] = %+v, want %+v", test.source, got, test.want)
			}
		})
	}
}

// TestResolveStylesheetsAllRead names nothing when every sheet was read.
func TestResolveStylesheetsAllRead(t *testing.T) {
	file := func(text string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(text)} }
	assets := []StaticAssets{{Prefix: "/static/", PathMethod: "ReadStatic", Files: fstest.MapFS{
		"app.css":     file(`@import "parts/b.css";p{color:red}`),
		"parts/b.css": file(`@import "../x.css";`),
		"x.css":       file(`div{}`),
	}}}
	for _, source := range []string{
		`<p>no sheets</p>`,
		`<link rel="icon" href="https://cdn.example/a.css">`,
		`<link rel="stylesheet" href="/static/x.css">`,
		`<link rel="stylesheet" href="/static/app.css">`,
		`<link rel="stylesheet" href="{{.Path.ReadStatic}}x.css"><link rel="stylesheet" href="/static/x.css">`,
		`<style>@import "/static/app.css";</style>`,
		`{{define "head"}}<link rel="stylesheet" href="/static/x.css">{{end}}`,
	} {
		t.Run(source, func(t *testing.T) {
			trees := []*htt.Tree{parseWhitespaceTree(t, "t.gohtml", source)}
			_, unread, err := ResolveStylesheets(trees, assets)
			if err != nil || len(unread) != 0 {
				t.Errorf("ResolveStylesheets(%q) = _, %+v, %v; want nothing unread and no error", source, unread, err)
			}
		})
	}
}

// TestResolveStylesheetsUnread names each sheet that could not be read, once,
// at the first link or import that names it.
func TestResolveStylesheetsUnread(t *testing.T) {
	file := func(text string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(text)} }
	assets := []StaticAssets{{Prefix: "/static/", PathMethod: "ReadStatic", Directory: "web/static", Files: fstest.MapFS{
		"parts/b.css": file(`p{}`),
		"app.css":     file("p{}\n@import \"gone.css\";"),
		"again.css":   file("@import \"gone.css\";"),
		"cdn.css":     file(`@import url(https://cdn.example/a.css);`),
	}}}
	at := func(line, column int) diagnostic.Place {
		return diagnostic.Place{File: "t.gohtml", Line: line, Column: column}
	}
	for _, test := range []struct {
		name   string
		source string
		want   []UnreadSheet
	}{
		{
			name:   "a missing import in a style element",
			source: "<style>\n  @import \"/static/nope.css\";</style>",
			want:   []UnreadSheet{{Reference: "/static/nope.css", Place: at(2, 3), Served: true, File: "web/static/nope.css"}},
		},
		{
			name:   "an import of another site in a style element",
			source: "<style>@import url(https://cdn.example/a.css);</style>",
			want:   []UnreadSheet{{Reference: "https://cdn.example/a.css", Place: at(1, 8)}},
		},
		{
			name:   "a dynamic import in a style element",
			source: `<style>@import "{{.CSS}}";</style>`,
			want:   []UnreadSheet{{Reference: `{{.CSS}}`, Place: at(1, 8)}},
		},
		{
			name:   "two dynamic imports",
			source: "<style>@import \"{{.A}}\";</style>\n<style>@import \"{{.B}}\";</style>",
			want: []UnreadSheet{
				{Reference: `{{.A}}`, Place: at(1, 8)},
				{Reference: `{{.B}}`, Place: at(2, 8)},
			},
		},
		{
			name:   "a dynamic import with a static part",
			source: `<style>@import url("/static/{{printf "%s" .Name}}.css") print;</style>`,
			want:   []UnreadSheet{{Reference: `/static/{{printf "%s" .Name}}.css`, Place: at(1, 8)}},
		},
		{
			name:   "a dynamic import in a define",
			source: "<p></p>\n{{define \"head\"}}<style>@import \"{{.A}}\";</style>{{end}}",
			want:   []UnreadSheet{{Reference: `{{.A}}`, Place: at(2, 25)}},
		},
		{
			name:   "an import that names no sheet",
			source: `<style>@import "";</style>`,
			want:   []UnreadSheet{{Reference: `@import "";`, Place: at(1, 8)}},
		},
		{
			name:   "an unquoted dynamic import",
			source: `<style>@import {{.CSS}};</style>`,
			want:   []UnreadSheet{{Reference: `{{.CSS}}`, Place: at(1, 8)}},
		},
		{
			name:   "an import whose media query is dynamic",
			source: `<style>@import "/static/x.css" {{.Media}};</style>`,
			want:   []UnreadSheet{{Reference: `/static/x.css`, Place: at(1, 8)}},
		},
		{
			name:   "a missing import in a sheet is placed in the sheet",
			source: `<link rel="stylesheet" href="/static/app.css">`,
			want:   []UnreadSheet{{Reference: "/static/gone.css", Place: diagnostic.Place{File: "web/static/app.css", Line: 2, Column: 1}, Served: true, File: "web/static/gone.css"}},
		},
		{
			name:   "an import of another site in a sheet is placed in the sheet",
			source: `<link rel="stylesheet" href="/static/cdn.css">`,
			want:   []UnreadSheet{{Reference: "https://cdn.example/a.css", Place: diagnostic.Place{File: "web/static/cdn.css", Line: 1, Column: 1}}},
		},
		{
			name:   "a missing import named by two sheets is placed in the first",
			source: `<link rel="stylesheet" href="/static/app.css"><link rel="stylesheet" href="/static/again.css">`,
			want:   []UnreadSheet{{Reference: "/static/gone.css", Place: diagnostic.Place{File: "web/static/app.css", Line: 2, Column: 1}, Served: true, File: "web/static/gone.css"}},
		},
		{
			name:   "another site",
			source: "<p>\n  <link rel=\"stylesheet\" href=\"https://cdn.example/a.css\">",
			want:   []UnreadSheet{{Reference: "https://cdn.example/a.css", Place: at(2, 3)}},
		},
		{
			name:   "protocol-relative URL",
			source: `<link rel="stylesheet" href="//cdn.example/a.css">`,
			want:   []UnreadSheet{{Reference: "//cdn.example/a.css", Place: at(1, 1)}},
		},
		{
			name:   "twice",
			source: "<link rel=\"stylesheet\" href=\"https://cdn.example/a.css\">\n<link rel=\"stylesheet\" href=\"https://cdn.example/a.css\">",
			want:   []UnreadSheet{{Reference: "https://cdn.example/a.css", Place: at(1, 1)}},
		},
		{
			name:   "served and absent",
			source: "<p>\n<link rel=\"stylesheet\" href=\"/static/nope.css\">",
			want:   []UnreadSheet{{Reference: "/static/nope.css", Place: at(2, 1), Served: true, File: "web/static/nope.css"}},
		},
		{
			name:   "served through the path method and absent",
			source: `<link rel="stylesheet" href="{{.Path.ReadStatic}}nope.css">`,
			want:   []UnreadSheet{{Reference: "/static/nope.css", Place: at(1, 1), Served: true, File: "web/static/nope.css"}},
		},
		{
			name:   "served and absent, linked twice",
			source: "<link rel=\"stylesheet\" href=\"/static/nope.css\">\n<link rel=\"stylesheet\" href=\"{{.Path.ReadStatic}}nope.css\">",
			want:   []UnreadSheet{{Reference: "/static/nope.css", Place: at(1, 1), Served: true, File: "web/static/nope.css"}},
		},
		{
			name:   "served and absent after a link with a rel that is an action",
			source: "<link rel=\"{{.Rel}}\" href=\"/static/nope.css\">\n<link rel=\"stylesheet\" href=\"/static/nope.css\">",
			want:   []UnreadSheet{{Reference: "/static/nope.css", Place: at(1, 1), Served: true, File: "web/static/nope.css"}},
		},
		{
			name:   "no route serves the path",
			source: `<link rel="stylesheet" href="/other/a.css">`,
			want:   []UnreadSheet{{Reference: "/other/a.css", Place: at(1, 1)}},
		},
		{
			name:   "a directory",
			source: `<link rel="stylesheet" href="/static/parts">`,
			want:   []UnreadSheet{{Reference: "/static/parts", Place: at(1, 1)}},
		},
		{
			name:   "a name go:embed leaves out",
			source: `<link rel="stylesheet" href="/static/_draft.css">`,
			want:   []UnreadSheet{{Reference: "/static/_draft.css", Place: at(1, 1)}},
		},
		{
			name:   "the assets path alone",
			source: `<link rel="stylesheet" href="/static/">`,
			want:   []UnreadSheet{{Reference: "/static/", Place: at(1, 1)}},
		},
		{
			name:   "an href that is an action",
			source: `<link rel="stylesheet" href="{{.CSS}}">`,
			want:   []UnreadSheet{{Reference: "{{.CSS}}", Place: at(1, 1)}},
		},
		{
			name:   "an action other than the assets path call",
			source: `<link rel="stylesheet" href="{{.Path.ReadStatic | printf "%s"}}x.css">`,
			want:   []UnreadSheet{{Reference: `{{.Path.ReadStatic | printf "%s"}}x.css`, Place: at(1, 1)}},
		},
		{
			name:   "a rel that is an action",
			source: `<link rel="{{.Rel}}" href="/static/x.css">`,
			want:   []UnreadSheet{{Reference: "/static/x.css", Place: at(1, 1)}},
		},
		{
			name:   "a rel that is an action and no href",
			source: `<link rel="{{.Rel}}">`,
			want:   []UnreadSheet{{Reference: "{{.Rel}}", Place: at(1, 1)}},
		},
		{
			name:   "an action among the attributes",
			source: `<link {{if .X}}rel="stylesheet"{{end}} href="/static/x.css">`,
			want:   []UnreadSheet{{Reference: "/static/x.css", Place: at(1, 1)}},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			trees := []*htt.Tree{parseWhitespaceTree(t, "t.gohtml", test.source)}
			_, unread, err := ResolveStylesheets(trees, assets)
			if err != nil {
				t.Fatalf("ResolveStylesheets(%q) error: %v", test.source, err)
			}
			if !slices.Equal(unread, test.want) {
				t.Errorf("ResolveStylesheets(%q) unread = %+v, want %+v", test.source, unread, test.want)
			}
		})
	}
}
