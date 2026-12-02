package mutation

import (
	"go/token"
	"go/types"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/typelate/muxt/internal/asteval"
)

// TestComplexity states how a template's cyclomatic complexity is counted:
// one, plus one per branch point, where each and or or in a branch's
// pipeline is a branch point of its own.
func TestComplexity(t *testing.T) {
	for _, tt := range []struct {
		text string
		want int
	}{
		{text: `static`, want: 1},
		{text: `{{.A}}{{template "x" .}}`, want: 1},
		{text: `{{if .A}}{{end}}`, want: 2},
		{text: `{{if and .A .B}}{{end}}`, want: 3},
		{text: `{{with or .A .B}}{{end}}`, want: 3},
		{text: `{{range .A}}{{if .B}}{{end}}{{else}}{{end}}`, want: 3},
		{text: `{{if .A}}{{else if .B}}{{end}}`, want: 3},
		{text: `{{if .A}}{{else}}{{with .B}}{{end}}{{end}}`, want: 3},
		{text: `<ul class="{{if .A}}a{{end}}">{{range .B}}<li>{{if .C}}c{{end}}</li>{{end}}</ul>`, want: 4},
		{text: `<div>{{if .A}}a{{end}}`, want: 2},
		{text: `<!-- {{if .A}}a{{end}} -->`, want: 2},
	} {
		t.Run(tt.text, func(t *testing.T) {
			trees, err := asteval.ParseTrees("t", tt.text, "", "", nil, true)
			require.NoError(t, err)
			assert.Equal(t, tt.want, complexity(trees["t"].Root), "complexity(%s)", tt.text)
		})
	}
}

// TestTypeKeyUnaliases states that two spellings of one type share a key,
// so an alias hides neither a change to what it stands for nor sameness.
func TestTypeKeyUnaliases(t *testing.T) {
	pkg := types.NewPackage("example.com/data", "data")
	data := types.NewNamed(types.NewTypeName(0, pkg, "Data", nil), types.NewStruct(nil, nil), nil)
	alias := types.NewAlias(types.NewTypeName(0, pkg, "Page", nil), data)
	for _, tt := range []struct {
		name         string
		alias, plain types.Type
	}{
		{name: "alias", alias: alias, plain: data},
		{name: "pointer to alias", alias: types.NewPointer(alias), plain: types.NewPointer(data)},
		{name: "map of slices of alias", alias: types.NewMap(types.Typ[types.String], types.NewSlice(alias)), plain: types.NewMap(types.Typ[types.String], types.NewSlice(data))},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, typeKey(tt.plain), typeKey(tt.alias), "typeKey(%v)", tt.alias)
		})
	}
}

// TestTypeKeyUnaliasesInsideGenerics states that an alias is removed
// wherever it sits: as the type argument of a generic type, which is how a
// route's dot carries its data, and in struct fields and signatures. A
// type holding no alias keeps its key.
func TestTypeKeyUnaliasesInsideGenerics(t *testing.T) {
	const src = `
type Data struct{ Name string }
type Page = Data
type Box[R, T any] struct{ Receiver R; Data T }
type Cases struct {
	ViaAlias Box[int, Page]
	Rows Box[int, []Page]
	Field struct{ P Page }
	PlainField struct{ P Data }
	Func func(Page) (Page, error)
	PlainFunc func(Data) (Data, error)
	Untouched Box[int, string]
}
`
	cases := dataType(t, src, "Cases").Underlying().(*types.Struct)
	field := func(name string) types.Type {
		for f := range cases.Fields() {
			if f.Name() == name {
				return f.Type()
			}
		}
		t.Fatalf("no field %s", name)
		return nil
	}
	data := dataType(t, src, "Data")
	box := cases.Field(0).Type().(*types.Named).Origin()
	want := func(arg types.Type) string {
		instance, err := types.Instantiate(nil, box, []types.Type{types.Typ[types.Int], arg}, false)
		require.NoError(t, err)
		return typeKey(instance)
	}
	assert.NotEqual(t, field("ViaAlias").String(), want(data), "the alias is visible to String, so the test means something")
	assert.Equal(t, want(data), typeKey(field("ViaAlias")), "Box[int, Page]")
	assert.Equal(t, want(types.NewSlice(data)), typeKey(field("Rows")), "Box[int, []Page]")
	assert.Equal(t, typeKey(field("PlainField")), typeKey(field("Field")), "struct{ P Page }")
	assert.Equal(t, typeKey(field("PlainFunc")), typeKey(field("Func")), "func(Page) (Page, error)")
	assert.Equal(t, field("Untouched").String(), typeKey(field("Untouched")), "a type with no alias keeps its key")
}

// TestTypeNames states the two ways a type is written: exactly, with its
// full package path, to decide whether a template was already mutated with
// it, and by package name for a reader.
func TestTypeNames(t *testing.T) {
	page := dataType(t, pageSource, "Page")
	for _, tt := range []struct {
		typ          types.Type
		key, display string
	}{
		{typ: nil, key: "<nil>", display: "<nil>"},
		{typ: types.Typ[types.Int], key: "int", display: "int"},
		{typ: page, key: "example.com/data.Page", display: "data.Page"},
		{typ: types.NewPointer(page), key: "*example.com/data.Page", display: "*data.Page"},
	} {
		t.Run(tt.key, func(t *testing.T) {
			assert.Equal(t, tt.key, typeKey(tt.typ), "typeKey(%v)", tt.typ)
			assert.Equal(t, tt.display, typeDisplay(tt.typ), "typeDisplay(%v)", tt.typ)
		})
	}
}

// trimGoFile renders "page" from two calls, both with a Page, so the
// second call is a genuine repeat of the first.
const trimGoFile = `package server

import (
	"embed"
	"html/template"
	"io"
)

//go:embed *.gohtml
var templateFiles embed.FS

var templates = template.Must(template.ParseFS(templateFiles, "*.gohtml"))

type Page struct{ Title string }

func RenderHome(w io.Writer, page Page) error {
	return templates.ExecuteTemplate(w, "page", page)
}

func RenderArchive(w io.Writer, page Page) error {
	return templates.ExecuteTemplate(w, "page", page)
}
`

// TestNewPlanTrimsOnlyRepeats states that a trim is a template reached a
// second time with the same dot, never a template reached once through
// a chain of {{template}} invocations.
func TestNewPlanTrimsOnlyRepeats(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name      string
		templates string
		mutated   []string
		trimmed   []TrimmedTemplate
	}{
		{
			name: "a partial reached once through another",
			templates: `{{define "leaf"}}<p>{{.Title}}</p>{{end}}
{{define "middle"}}{{template "leaf" .}}{{end}}
{{define "page"}}{{template "middle" .}}{{end}}
`,
			mutated: []string{"page server.Page", "middle server.Page", "leaf server.Page"},
			trimmed: []TrimmedTemplate{
				{CallSite: "template.go:21:9", Template: "page", DataType: "server.Page", FirstSeenAt: "template.go:17:9"},
			},
		},
		{
			name: "a partial invoked twice by one template",
			templates: `{{define "leaf"}}<p>{{.Title}}</p>{{end}}
{{define "page"}}{{template "leaf" .}}{{template "leaf" .}}{{end}}
`,
			mutated: []string{"page server.Page", "leaf server.Page"},
			trimmed: []TrimmedTemplate{
				{CallSite: "template.go:17:9", Template: "leaf", DataType: "server.Page", FirstSeenAt: "template.go:17:9"},
				{CallSite: "template.go:21:9", Template: "page", DataType: "server.Page", FirstSeenAt: "template.go:17:9"},
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := module(t, map[string]string{"go.mod": goMod, "template.go": trimGoFile, "templates.gohtml": tt.templates})
			p, err := newPlan(t.Context(), greetingConfig(), dir)
			require.NoError(t, err)
			assert.Equal(t, tt.mutated, mutatedTemplates(p), "mutated")
			// CallSite and FirstSeenAt say where each is relative to the module,
			// which is what is compared; the positions behind them hold the
			// temporary directory's name.
			trimmed := slices.Clone(p.trimmed)
			for i := range trimmed {
				assert.True(t, trimmed[i].CallPosition.IsValid() && trimmed[i].FirstSeen.IsValid(), "positions of %s", trimmed[i].Template)
				assert.NotNil(t, trimmed[i].Dot, "the type of dot of %s", trimmed[i].Template)
				trimmed[i].CallPosition, trimmed[i].FirstSeen, trimmed[i].Dot = token.Position{}, token.Position{}, nil
			}
			assert.Equal(t, tt.trimmed, trimmed, "trimmed")
		})
	}
}
