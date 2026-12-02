package cli

import (
	stdjson "encoding/json"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/typelate/muxt/command/schema0"
	"github.com/typelate/muxt/internal/composite"
	"github.com/typelate/muxt/internal/output"
)

// jsonContract states what every command's --format json output promises its
// reader: it decodes into the public type of its command with unknown members
// rejected, by encoding/json/v2 and by encoding/json, and encodes back to the
// same bytes. The commands build and encode schema0's types, so the two cannot
// disagree; this is the test that says so when one does.
//
// It returns the decoded value for a test to read. Every key named "file" or
// "dir" must hold an absolute path.
func jsonContract[T any](t *testing.T, stdout string) T {
	t.Helper()
	var v2 T
	require.NoError(t, json.Unmarshal([]byte(stdout), &v2, json.RejectUnknownMembers(true)), "decoding with encoding/json/v2, unknown members rejected:\n%s", stdout)

	var v1 T
	dec := stdjson.NewDecoder(strings.NewReader(stdout))
	dec.DisallowUnknownFields()
	require.NoError(t, dec.Decode(&v1), "decoding with encoding/json, unknown members refused")

	got, err := output.Encode(&v2)
	require.NoError(t, err, "encoding the decoded value")
	assert.Equal(t, stdout, string(got), "the decoded output encodes back to the same bytes")

	var tree any
	require.NoError(t, stdjson.Unmarshal([]byte(stdout), &tree), "decoding into a tree")
	requireAbsolutePaths(t, "$", tree)
	return v2
}

// requireAbsolutePaths fails for each "file" or "dir" member below node that is
// not an absolute path.
func requireAbsolutePaths(t *testing.T, where string, node any) {
	t.Helper()
	switch node := node.(type) {
	case map[string]any:
		for key, value := range node {
			if path, ok := value.(string); ok && (key == "file" || key == "dir") {
				assert.True(t, filepath.IsAbs(path), "%s.%s = %q, want an absolute path", where, key, path)
			}
			requireAbsolutePaths(t, where+"."+key, value)
		}
	case []any:
		for i, value := range node {
			requireAbsolutePaths(t, where+"["+strconv.Itoa(i)+"]", value)
		}
	}
}

// requireSameFile fails unless got names the file want does: a path through a
// symlink, such as /var on macOS, and its target are one file.
func requireSameFile(t *testing.T, want, got string, msg ...any) {
	t.Helper()
	assert.Equal(t, resolvedDir(t, filepath.Dir(want)), resolvedDir(t, filepath.Dir(got)), msg...)
	assert.Equal(t, filepath.Base(want), filepath.Base(got), msg...)
}

// withoutPosition is id with its position left out, for a test that states the
// name and package apart from the place.
func withoutPosition(id schema0.Identifier) schema0.Identifier {
	id.Position = nil
	return id
}

// requireNamedAt fails unless id has the position of a declaration whose name
// is id's: the file exists, is a Go file, and the bytes at the offset are the
// name, on the line and column the position states. It is how a test states a
// declaration in the Go installation or the module cache, whose path and
// offsets no test can pin.
func requireNamedAt(t *testing.T, id schema0.Identifier, msg string) {
	t.Helper()
	require.NotNil(t, id.Position, "%s: position of %s.%s", msg, id.Package, id.Name)
	pos := id.Position
	require.True(t, filepath.IsAbs(pos.File), "%s: file %q is not absolute", msg, pos.File)
	assert.Equal(t, ".go", filepath.Ext(pos.File), "%s: file", msg)
	data, err := os.ReadFile(pos.File)
	require.NoError(t, err, "%s: reading the declaring file", msg)
	require.LessOrEqual(t, pos.Offset+len(id.Name), len(data), "%s: offset %d is past the end of %s", msg, pos.Offset, pos.File)
	assert.Equal(t, id.Name, string(data[pos.Offset:pos.Offset+len(id.Name)]), "%s: the bytes at offset %d of %s", msg, pos.Offset, pos.File)
	before := string(data[:pos.Offset])
	assert.Equal(t, [2]int{1 + strings.Count(before, "\n"), pos.Offset - strings.LastIndex(before, "\n")}, [2]int{pos.Line, pos.Column}, "%s: line and column", msg)
}

// requireDeclaredAt fails unless pos is the place of the first marker in the
// file: its offset, its line and its column in bytes.
func requireDeclaredAt(t *testing.T, file, marker string, pos *schema0.Position, msg string) {
	t.Helper()
	require.NotNil(t, pos, msg)
	data, err := os.ReadFile(file)
	require.NoError(t, err, "%s: reading %s", msg, file)
	source := string(data)
	offset := strings.Index(source, marker)
	require.GreaterOrEqual(t, offset, 0, "%s: %q is not in the file", msg, marker)
	line := 1 + strings.Count(source[:offset], "\n")
	column := offset - strings.LastIndex(source[:offset], "\n")
	requireSameFile(t, file, pos.File, msg)
	assert.Equal(t, [3]int{line, column, offset}, [3]int{pos.Line, pos.Column, pos.Offset}, "%s: line, column and offset of %q", msg, marker)
}

// goldenJSON compares stdout with the golden at testdata/json/name.json after
// the directory of the fixture became $DIR, so a golden holds no machine path.
func goldenJSON(t *testing.T, name, dir, stdout string) {
	t.Helper()
	// The resolved directory first: on macOS it is /private plus the other.
	for _, d := range []string{resolvedDir(t, dir), dir} {
		stdout = strings.ReplaceAll(stdout, d, "$DIR")
	}
	checkGolden(t, filepath.Join("testdata", "json", name+".json"), stdout)
}

func contractModuleWithAsset(t *testing.T) string {
	t.Helper()
	wd := newTwoPackageModule(t)
	writeTestFile(t, filepath.Join(wd, "a"), "assets.gohtml", `{{define "assets"}}
<script src="https://cdn.example.com/x.js"></script>
{{end}}
`)
	_, _, err := execute(t, wd, "-C", "a", "generate", "--output-routes-func-with-logger-param")
	require.NoError(t, err, "generate")
	return wd
}

// listingContract is jsonContract for the output of command, list-template-calls
// or list-template-callers, which have one shape under two types.
func listingContract(t *testing.T, command, stdout string) schema0.TemplateCalls {
	t.Helper()
	if command == "list-template-callers" {
		return schema0.TemplateCalls(jsonContract[schema0.TemplateCallers](t, stdout))
	}
	return jsonContract[schema0.TemplateCalls](t, stdout)
}

// twoVariableModule is a package with two templates variables, each with a
// layout of its own and a template of the same name.
func twoVariableModule(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeTestFile(t, dir, "go.mod", "module example.com/server\n\ngo 1.24\n")
	writeTestFile(t, dir, "template.go", `package server

import (
	"embed"
	"html/template"
	"io"
)

//go:embed admin/*.gohtml
var adminFS embed.FS

//go:embed public/*.gohtml
var publicFS embed.FS

var adminTemplates = template.Must(template.ParseFS(adminFS, "admin/*.gohtml"))
var publicTemplates = template.Must(template.ParseFS(publicFS, "public/*.gohtml"))

type T struct{}

func init() {
	_ = adminTemplates.ExecuteTemplate(io.Discard, "admin-layout", T{})
	_ = publicTemplates.ExecuteTemplate(io.Discard, "public-layout", T{})
}
`)
	for _, name := range []string{"admin", "public"} {
		require.NoError(t, os.Mkdir(filepath.Join(dir, name), 0o755))
		writeTestFile(t, filepath.Join(dir, name), "layout.gohtml", `{{define "`+name+`-layout"}}{{template "header" .}}{{end}}
{{define "header"}}<header>`+name+`</header>{{end}}
`)
	}
	return dir
}

// TestJSONContractTemplateData states that a reference whose data is the
// set's template data type names each type in it with its declaration, and
// gives the receiver and the result as types of their own.
func TestJSONContractTemplateData(t *testing.T) {
	if testing.Short() {
		t.Skip("generates with the go command")
	}
	dir := generatedEntryModule(t, map[string]string{".": "Root"}, nil)

	stdout, _, err := execute(t, dir, "list-template-callers", "--format", "json")
	require.NoError(t, err, "list-template-callers --format json")

	got := listingContract(t, "list-template-callers", stdout)
	require.Len(t, got.Sets, 1, "sets")
	require.Len(t, got.Sets[0].Templates, 1, "templates")
	require.Len(t, got.Sets[0].Templates[0].References, 1, "references")
	ref := got.Sets[0].Templates[0].References[0]

	require.NotNil(t, ref.Data, "data")
	assert.Equal(t, "*TemplateData[RoutesReceiver, any]", ref.Data.Text, "data text")
	require.Len(t, ref.Data.Names, 3, "data names: TemplateData, RoutesReceiver and any")
	assert.Equal(t, "TemplateData", ref.Data.Names[0].Name, "first mention")
	require.NotNil(t, ref.Data.Names[0].Position, "TemplateData is declared in the generated file")
	requireSameFile(t, filepath.Join(dir, "template_routes.go"), ref.Data.Names[0].Position.File, "TemplateData declaration file")

	require.NotNil(t, ref.Receiver, "receiver")
	assert.Equal(t, "RoutesReceiver", ref.Receiver.Text, "receiver text")
	require.Len(t, ref.Receiver.Names, 1, "receiver names")
	assert.Equal(t, ref.Data.Names[1].Identifier, ref.Receiver.Names[0].Identifier, "the receiver mention is the data's second mention")

	require.NotNil(t, ref.Result, "result")
	assert.Equal(t, "any", ref.Result.Text, "result text")
	goldenJSON(t, "list-template-callers-template-data", dir, stdout)
}

// TestJSONContractRenamedTemplateData states that the template data type a
// reference's receiver and result are read from is the one the muxt.json entry
// names.
func TestJSONContractRenamedTemplateData(t *testing.T) {
	if testing.Short() {
		t.Skip("generates with the go command")
	}
	dir := entryModule(t, map[string]string{".": "Root"}, nil)
	writeTestFile(t, dir, composite.FileName, `{"packages": {"example.com/m": [{"use_receiver_type": "Root", "output_template_data_type": "PageData"}]}}`)
	_, _, err := generateWithLoader(t, dir)
	require.NoError(t, err, "muxt generate")

	stdout, _, err := execute(t, dir, "list-template-callers", "--format", "json")
	require.NoError(t, err, "list-template-callers --format json")

	got := listingContract(t, "list-template-callers", stdout)
	require.Len(t, got.Sets, 1, "sets")
	ref := got.Sets[0].Templates[0].References[0]
	require.NotNil(t, ref.Data, "data")
	assert.Equal(t, "*PageData[RoutesReceiver, any]", ref.Data.Text, "data text")
	require.NotNil(t, ref.Receiver, "receiver")
	assert.Equal(t, "RoutesReceiver", ref.Receiver.Text, "receiver text")
	require.NotNil(t, ref.Result, "result")
	assert.Equal(t, "any", ref.Result.Text, "result text")
}

// TestJSONContractImportedDataType states that a type declared in another
// package is named with its package and the position of its declaration in
// the Go installation, found in the package's files because go/types reads
// that package from export data, whose positions are made up.
func TestJSONContractImportedDataType(t *testing.T) {
	if testing.Short() {
		t.Skip("loads packages with the go command")
	}
	dir := t.TempDir()
	writeTestFile(t, dir, "go.mod", "module example.com/server\n\ngo 1.24\n")
	writeTestFile(t, dir, "template.go", `package server

import (
	"embed"
	"html/template"
	"io"
	"time"
)

//go:embed *.gohtml
var templatesFS embed.FS

var templates = template.Must(template.ParseFS(templatesFS, "*.gohtml"))

func init() {
	_ = templates.ExecuteTemplate(io.Discard, "clock", time.Time{})
}
`)
	writeTestFile(t, dir, "clock.gohtml", `{{define "clock"}}{{.Year}}{{end}}`+"\n")

	stdout, _, err := execute(t, dir, "list-template-callers", "--format", "json")
	require.NoError(t, err, "list-template-callers --format json")

	got := listingContract(t, "list-template-callers", stdout)
	require.Len(t, got.Sets, 1, "sets")
	require.Len(t, got.Sets[0].Templates, 1, "templates")
	require.Len(t, got.Sets[0].Templates[0].References, 1, "references")
	data := got.Sets[0].Templates[0].References[0].Data
	require.NotNil(t, data, "data")
	assert.Equal(t, "time.Time", data.Text, "data text")
	require.Len(t, data.Names, 1, "data names")
	assert.Equal(t, schema0.Identifier{Name: "Time", Package: "time"}, withoutPosition(data.Names[0].Identifier), "time.Time")
	requireNamedAt(t, data.Names[0].Identifier, "time.Time")
}

// TestJSONContractImportedSignatureType states that a receiver method's
// signature names a type of another package with its package and the position
// of its declaration, as the method itself has.
func TestJSONContractImportedSignatureType(t *testing.T) {
	if testing.Short() {
		t.Skip("loads packages with the go command")
	}
	dir := t.TempDir()
	writeTestFile(t, dir, "go.mod", "module example.com\n\ngo 1.24\n")
	writeTestFile(t, dir, "template.go", `package main

import (
	"context"
	"embed"
	"html/template"
)

//go:embed *.gohtml
var source embed.FS

var templates = template.Must(template.ParseFS(source, "*.gohtml"))

type Server struct{}

func (s *Server) Home(ctx context.Context) any { return nil }

func main() {}
`)
	writeTestFile(t, dir, "home.gohtml", `{{define "GET / Home(ctx)"}}<h1>Home</h1>{{end}}`+"\n")

	stdout, _, err := execute(t, dir, "--use-receiver-type=Server", "--format", "json")
	require.NoError(t, err, "muxt --format json")

	got := jsonContract[schema0.Routes](t, stdout)
	require.Len(t, got.Sets, 1, "sets")
	require.Len(t, got.Sets[0].ReceiverMethods, 1, "receiver_methods")
	method := got.Sets[0].ReceiverMethods[0]
	requireDeclaredAt(t, filepath.Join(dir, "template.go"), "Home(ctx", method.Position, "Home position")
	assert.Equal(t, "func(ctx context.Context) any", method.Signature.Text, "signature text")
	require.Len(t, method.Signature.Names, 2, "signature names: context.Context and any")
	assert.Equal(t, schema0.Identifier{Name: "Context", Package: "context"}, withoutPosition(method.Signature.Names[0].Identifier), "context.Context")
	requireNamedAt(t, method.Signature.Names[0].Identifier, "context.Context")
}

// TestJSONContractReceiverInAnotherPackage states that a receiver declared in
// another package of the module has the position of its declaration there, as
// do its methods and a type of that package in a signature: muxt type checks
// that package from source too. A standard library type has the position of
// its declaration in the Go installation.
func TestJSONContractReceiverInAnotherPackage(t *testing.T) {
	if testing.Short() {
		t.Skip("loads packages with the go command")
	}
	dir := t.TempDir()
	writeTestFile(t, dir, "go.mod", "module example.com/rich\n\ngo 1.24\n")
	require.NoError(t, os.Mkdir(filepath.Join(dir, "domain"), 0o755))
	writeTestFile(t, filepath.Join(dir, "domain"), "domain.go", `package domain

import (
	"context"
	"net/http"
)

type Server struct{}

type Page struct{ Title string }

func (s Server) Home(ctx context.Context, r *http.Request) Page { return Page{} }
`)
	writeTestFile(t, dir, "template.go", `package main

import (
	"embed"
	"html/template"
)

//go:embed *.gohtml
var source embed.FS

var templates = template.Must(template.ParseFS(source, "*.gohtml"))

func main() {}
`)
	writeTestFile(t, dir, "home.gohtml", `{{define "GET / Home(ctx, request)"}}<h1>{{.Result.Title}}</h1>{{end}}`+"\n")

	stdout, _, err := execute(t, dir, "--use-receiver-type=Server", "--use-receiver-type-package=example.com/rich/domain", "--format", "json")
	require.NoError(t, err, "muxt --format json")

	got := jsonContract[schema0.Routes](t, stdout)
	require.Len(t, got.Sets, 1, "sets")
	set := got.Sets[0]
	file := filepath.Join(dir, "domain", "domain.go")
	require.NotNil(t, set.Receiver, "receiver")
	assert.Equal(t, schema0.Identifier{Name: "Server", Package: "example.com/rich/domain"}, withoutPosition(*set.Receiver), "receiver")
	requireDeclaredAt(t, file, "Server struct", set.Receiver.Position, "receiver position")
	require.Len(t, set.ReceiverMethods, 1, "receiver_methods")
	method := set.ReceiverMethods[0]
	requireDeclaredAt(t, file, "Home(ctx", method.Position, "Home position")
	assert.Equal(t, "func(ctx context.Context, r *net/http.Request) example.com/rich/domain.Page", method.Signature.Text, "signature text")
	require.Len(t, method.Signature.Names, 3, "signature names: context.Context, http.Request and domain.Page")
	assert.Equal(t, schema0.Identifier{Name: "Context", Package: "context"}, withoutPosition(method.Signature.Names[0].Identifier), "context.Context")
	requireNamedAt(t, method.Signature.Names[0].Identifier, "context.Context")
	assert.Equal(t, schema0.Identifier{Name: "Request", Package: "net/http"}, withoutPosition(method.Signature.Names[1].Identifier), "http.Request")
	requireNamedAt(t, method.Signature.Names[1].Identifier, "http.Request")
	page := method.Signature.Names[2].Identifier
	assert.Equal(t, schema0.Identifier{Name: "Page", Package: "example.com/rich/domain"}, withoutPosition(page), "domain.Page")
	requireDeclaredAt(t, file, "Page struct", page.Position, "domain.Page position")
}

// TestJSONContractTypeOfAnotherPackageOfTheModule states that a named type
// declared in a package of the module that muxt read from export data, because
// the described package only imports it, has the position of its declaration in
// that package's file, as do the standard library types beside it.
func TestJSONContractTypeOfAnotherPackageOfTheModule(t *testing.T) {
	if testing.Short() {
		t.Skip("loads packages with the go command")
	}
	dir := t.TempDir()
	writeTestFile(t, dir, "go.mod", "module example.com/rich\n\ngo 1.24\n")
	require.NoError(t, os.Mkdir(filepath.Join(dir, "store"), 0o755))
	writeTestFile(t, filepath.Join(dir, "store"), "item.go", "package store\n\n// Item is a thing.\ntype Item struct{ Name string }\n")
	writeTestFile(t, filepath.Join(dir, "store"), "list.go", "package store\n\ntype List []Item\n")
	writeTestFile(t, dir, "template.go", `package main

import (
	"context"
	"embed"
	"html/template"
	"net/http"

	"example.com/rich/store"
)

//go:embed *.gohtml
var source embed.FS

var templates = template.Must(template.ParseFS(source, "*.gohtml"))

type Server struct{}

func (Server) Home(ctx context.Context, r *http.Request) (store.List, error) { return nil, nil }

func main() {}
`)
	writeTestFile(t, dir, "home.gohtml", `{{define "GET / Home(ctx, request)"}}{{range .Result}}{{.Name}}{{end}}{{end}}`+"\n")

	stdout, _, err := execute(t, dir, "--use-receiver-type=Server", "--format", "json")
	require.NoError(t, err, "muxt --format json")

	got := jsonContract[schema0.Routes](t, stdout)
	require.Len(t, got.Sets, 1, "sets")
	require.Len(t, got.Sets[0].ReceiverMethods, 1, "receiver_methods")
	signature := got.Sets[0].ReceiverMethods[0].Signature
	byName := make(map[string]schema0.Identifier)
	for _, n := range signature.Names {
		byName[n.Package+"."+n.Name] = n.Identifier
	}
	list := byName["example.com/rich/store.List"]
	assert.Equal(t, schema0.Identifier{Name: "List", Package: "example.com/rich/store"}, withoutPosition(list), "store.List")
	requireDeclaredAt(t, filepath.Join(dir, "store", "list.go"), "List []Item", list.Position, "store.List position")
	requireNamedAt(t, byName["context.Context"], "context.Context")
	requireNamedAt(t, byName["net/http.Request"], "net/http.Request")
	assert.Nil(t, byName["."+"error"].Position, "error is a builtin: no position")
}

// TestJSONContractRoutePositionInEscapedLiteral states that a route's position
// covers its name, and only its name, in a template written as an interpreted
// Go string, where the quotes around the name take two bytes each in the file.
func TestJSONContractRoutePositionInEscapedLiteral(t *testing.T) {
	if testing.Short() {
		t.Skip("loads packages with the go command")
	}
	dir := t.TempDir()
	writeTestFile(t, dir, "go.mod", "module example.com/server\n\ngo 1.24\n")
	source := `package server

import "html/template"

type Server struct{}

func (Server) F() any { return nil }

var templates = template.Must(template.New("").Parse("{{define \"GET / F()\"}}x\n{{end}}"))
`
	writeTestFile(t, dir, "template.go", source)

	stdout, _, err := execute(t, dir, "--use-receiver-type=Server", "--format", "json")
	require.NoError(t, err, "muxt --format json")

	got := jsonContract[schema0.Routes](t, stdout)
	require.Len(t, got.Sets, 1, "sets")
	require.Len(t, got.Sets[0].Routes, 1, "routes")
	route := got.Sets[0].Routes[0]
	require.NotNil(t, route.Position, "position")
	assert.Equal(t, route.Name, source[route.Position.Offset:route.Position.EndOffset], "the bytes the position covers")
}

func TestJSONContract(t *testing.T) {
	for _, command := range []string{"list-template-calls", "list-template-callers"} {
		t.Run(command, func(t *testing.T) {
			if testing.Short() {
				t.Skip("loads packages with the go command")
			}
			wd := newModule(t)

			stdout, _, err := execute(t, wd, command, "--format", "json")
			require.NoError(t, err, "%s --format json", command)

			got := listingContract(t, command, stdout)
			assert.Equal(t, schema0.Version, got.Schema, "schema")
			assert.NotEmpty(t, got.MuxtVersion, "muxt_version")
			require.Len(t, got.Sets, 1, "a run over one package has one set")
			set := got.Sets[0]
			assert.Empty(t, set.Key, "key of a run that read no muxt.json")
			assert.Empty(t, set.Entry, "entry of a run that read no muxt.json")
			assert.Equal(t, schema0.Package{Path: "example.com", Dir: wd}, set.Package, "package")
			assert.Equal(t, schema0.Identifier{Name: "templates", Package: "example.com"}, withoutPosition(set.TemplatesVariable), "templates_variable")
			requireDeclaredAt(t, filepath.Join(wd, "template.go"), "templates = ", set.TemplatesVariable.Position, "templates_variable position")
			require.NotEmpty(t, set.Templates, "templates")
			for _, templates := range set.Templates {
				for _, ref := range templates.References {
					assert.Positive(t, ref.Position.Line, "%s reference %s line", templates.Name, ref.Name)
					assert.Positive(t, ref.Position.Column, "%s reference %s column", templates.Name, ref.Name)
				}
			}
			goldenJSON(t, command, wd, stdout)
		})
		t.Run(command+" over several entries", func(t *testing.T) {
			if testing.Short() {
				t.Skip("loads packages with the go command")
			}
			dir := generatedEntryModule(t, map[string]string{".": "Root", "workspace": "Space"}, map[string][]string{".": {"workspace"}})

			stdout, _, err := execute(t, dir, command, "--format", "json")
			require.NoError(t, err, "%s --format json", command)

			got := listingContract(t, command, stdout)
			require.Len(t, got.Sets, 2, "a set per entry")
			assert.Equal(t, []string{testModule + "/workspace", testModule}, []string{got.Sets[0].Key, got.Sets[1].Key}, "keys")
			assert.Equal(t, []string{`packages["example.com/m/workspace"][0]`, `packages["example.com/m"][0]`}, []string{got.Sets[0].Entry, got.Sets[1].Entry}, "entries")
			goldenJSON(t, command+"-entries", dir, stdout)
		})
		t.Run(command+" over two templates variables", func(t *testing.T) {
			if testing.Short() {
				t.Skip("loads packages with the go command")
			}
			wd := twoVariableModule(t)

			stdout, _, err := execute(t, wd, command, "--use-templates-variable=adminTemplates", "--use-templates-variable=publicTemplates", "--format", "json")
			require.NoError(t, err, "%s --format json", command)

			got := listingContract(t, command, stdout)
			require.Len(t, got.Sets, 2, "a set per templates variable")
			assert.Equal(t, []string{"adminTemplates", "publicTemplates"}, []string{got.Sets[0].TemplatesVariable.Name, got.Sets[1].TemplatesVariable.Name}, "templates variables")
			goldenJSON(t, command+"-two-variables", wd, stdout)
		})
	}

	t.Run("muxt", func(t *testing.T) {
		if testing.Short() {
			t.Skip("loads packages with the go command")
		}
		wd := newModule(t)

		stdout, _, err := execute(t, wd, "--use-receiver-type=Server", "--format", "json")
		require.NoError(t, err, "muxt --format json")

		got := jsonContract[schema0.Routes](t, stdout)
		assert.Equal(t, schema0.Version, got.Schema, "schema")
		assert.NotEmpty(t, got.MuxtVersion, "muxt_version")
		require.Len(t, got.Sets, 1, "a run over one package has one set")
		set := got.Sets[0]
		assert.Empty(t, set.Key, "key of a run that read no muxt.json")
		assert.Equal(t, schema0.Package{Path: "example.com", Dir: wd}, set.Package, "package")
		file := filepath.Join(wd, "template.go")
		assert.Equal(t, schema0.Identifier{Name: "templates", Package: "example.com"}, withoutPosition(set.TemplatesVariable), "templates_variable")
		requireDeclaredAt(t, file, "templates = ", set.TemplatesVariable.Position, "templates_variable position")
		require.NotNil(t, set.Receiver, "receiver")
		assert.Equal(t, schema0.Identifier{Name: "Server", Package: "example.com"}, withoutPosition(*set.Receiver), "receiver")
		requireDeclaredAt(t, file, "Server struct", set.Receiver.Position, "receiver position")
		require.Len(t, set.ReceiverMethods, 1, "receiver_methods")
		assert.Equal(t, schema0.Identifier{Name: "Home", Package: "example.com"}, withoutPosition(set.ReceiverMethods[0].Identifier), "receiver method")
		requireDeclaredAt(t, file, "Home() any", set.ReceiverMethods[0].Position, "receiver method position")
		signature := set.ReceiverMethods[0].Signature
		assert.Equal(t, "func() any", signature.Text, "receiver method signature")
		require.Len(t, signature.Names, 1, "receiver method signature names")
		assert.Equal(t, schema0.Identifier{Name: "any"}, signature.Names[0].Identifier, "any is a builtin: a name alone")
		require.Len(t, set.Routes, 1, "routes")
		assert.Equal(t, "GET / Home()", set.Routes[0].Name, "route name, without a separator or source text")
		requireSameFile(t, filepath.Join(wd, "old.gohtml"), set.Routes[0].Position.File, "route position file")
		assert.NotEmpty(t, set.Configuration, "configuration")
		goldenJSON(t, "muxt", wd, stdout)
	})

	t.Run("muxt over several entries", func(t *testing.T) {
		if testing.Short() {
			t.Skip("loads packages with the go command")
		}
		dir := generatedEntryModule(t, map[string]string{".": "Root", "workspace": "Space"}, map[string][]string{".": {"workspace"}})

		stdout, _, err := execute(t, dir, "--format", "json")
		require.NoError(t, err, "muxt --format json")

		got := jsonContract[schema0.Routes](t, stdout)
		require.Len(t, got.Sets, 2, "a set per entry")
		assert.Equal(t, []string{testModule + "/workspace", testModule}, []string{got.Sets[0].Key, got.Sets[1].Key}, "keys")
		assert.Equal(t, []string{`packages["example.com/m/workspace"][0]`, `packages["example.com/m"][0]`}, []string{got.Sets[0].Entry, got.Sets[1].Entry}, "entries")
		for _, set := range got.Sets {
			require.NotEmpty(t, set.Configuration, "%s configuration", set.Key)
			requireSameFile(t, filepath.Join(dir, "muxt.json"), set.Configuration[0].File, "%s muxt.json", set.Key)
		}
		goldenJSON(t, "muxt-entries", dir, stdout)
	})

	t.Run("muxt over two templates variables", func(t *testing.T) {
		if testing.Short() {
			t.Skip("loads packages with the go command")
		}
		wd := twoVariableModule(t)

		stdout, _, err := execute(t, wd, "--use-templates-variable=adminTemplates", "--use-templates-variable=publicTemplates", "--format", "json")
		require.NoError(t, err, "muxt --format json")

		got := jsonContract[schema0.Routes](t, stdout)
		require.Len(t, got.Sets, 2, "a set per templates variable")
		assert.Equal(t, []string{"adminTemplates", "publicTemplates"}, []string{got.Sets[0].TemplatesVariable.Name, got.Sets[1].TemplatesVariable.Name}, "templates variables")
		var lists int
		for _, group := range got.Sets[0].Configuration {
			for _, setting := range group.Settings {
				if values, ok := setting.Value.([]any); ok {
					lists++
					assert.Equal(t, []any{"adminTemplates", "publicTemplates"}, values, "%s is a list of strings", setting.Key)
				}
			}
		}
		assert.Equal(t, 1, lists, "list settings")
		goldenJSON(t, "muxt-two-variables", wd, stdout)
	})

	t.Run("muxt with an overridden template", func(t *testing.T) {
		if testing.Short() {
			t.Skip("loads packages with the go command")
		}
		dir := overriddenFooter(t, false)

		stdout, _, err := execute(t, filepath.Join(dir, "workspace"), "--format", "json")
		require.NoError(t, err, "muxt --format json")

		got := jsonContract[schema0.Routes](t, stdout)
		require.Len(t, got.Sets, 1, "sets")
		require.Len(t, got.Sets[0].Overrides, 1, "overrides")
		override := got.Sets[0].Overrides[0]
		assert.Equal(t, "footer", override.Name, "name")
		requireSameFile(t, filepath.Join(dir, "fragments", "footer.gohtml"), override.Replaced.File, "replaced file")
		assert.Equal(t, [3]int{1, 1, 0}, [3]int{override.Replaced.Line, override.Replaced.Column, override.Replaced.Offset}, "replaced line, column and offset")
		requireSameFile(t, filepath.Join(dir, "workspace", "page.gohtml"), override.Kept.File, "kept file")
		firstLine := `{{define "GET /{$} Home()"}}{{template "layout" .}}{{template "footer" .}}{{end}}` + "\n"
		assert.Equal(t, [3]int{2, 1, len(firstLine)}, [3]int{override.Kept.Line, override.Kept.Column, override.Kept.Offset}, "kept line, column and offset")
		goldenJSON(t, "muxt-overrides", dir, stdout)
	})

	t.Run("test-template-mutations", func(t *testing.T) {
		if testing.Short() {
			t.Skip("loads packages with the go command")
		}
		wd := t.TempDir()
		writeTestFile(t, wd, "go.mod", "module server\n\ngo 1.24\n")
		writeTestFile(t, wd, "templates.gohtml", `{{define "greeting"}}Hello, {{.Name}}!{{if .Loud}} !!!{{end}}{{end}}`+"\n")
		writeTestFile(t, wd, "template.go", `package server

import (
	"embed"
	"html/template"
	"io"
)

//go:embed *.gohtml
var templateFiles embed.FS

var templates = template.Must(template.ParseFS(templateFiles, "*.gohtml"))

type Greeting struct {
	Name string
	Loud bool
}

func Render(w io.Writer, greeting Greeting) error {
	return templates.ExecuteTemplate(w, "greeting", greeting)
}
`)

		stdout, _, err := execute(t, wd, "test-template-mutations", "--dry-run", "--seed", "1", "--format", "json")
		require.NoError(t, err, "test-template-mutations --dry-run --format json")

		got := jsonContract[schema0.Mutations](t, stdout)
		assert.Equal(t, schema0.Version, got.Schema, "schema")
		assert.NotEmpty(t, got.MuxtVersion, "muxt_version")
		require.Len(t, got.Groups, 1, "groups")
		group := got.Groups[0]
		requireSameFile(t, filepath.Join(wd, "template.go"), group.CallSite.File, "call site file")
		assert.Equal(t, [2]int{20, 9}, [2]int{group.CallSite.Line, group.CallSite.Column}, "call site line and column")
		assert.Equal(t, "server.Greeting", group.DataType.Text, "data_type")
		require.Len(t, group.Templates, 1, "templates")
		results := group.Templates[0].Results
		require.Len(t, results, 3, "results")
		requireSameFile(t, filepath.Join(wd, "templates.gohtml"), results[1].Position.File, "result file")
		text := `{{define "greeting"}}Hello, {{.Name}}!{{if .Loud}} !!!{{end}}{{end}}`
		assert.Equal(t, [3]int{1, 39, strings.Index(text, "{{if")}, [3]int{results[1].Position.Line, results[1].Position.Column, results[1].Position.Offset}, "if-false position")
		goldenJSON(t, "test-template-mutations", wd, stdout)
	})

	t.Run("explore-module", func(t *testing.T) {
		wd := contractModuleWithAsset(t)

		stdout, _, err := execute(t, wd, "explore-module", "--format", "json")
		require.NoError(t, err, "explore-module --format json")

		got := jsonContract[schema0.Module](t, stdout)
		assert.Equal(t, schema0.Version, got.Schema, "schema")
		require.Len(t, got.Packages, 1, "packages")
		assets := got.Packages[0].ExternalAssets
		require.Len(t, assets, 1, "external assets")
		want := "https://cdn.example.com/x.js"
		assert.Equal(t, want, assets[0].URL, "asset url")
		pos := assets[0].Position
		assert.Equal(t, len(want), pos.EndOffset-pos.Offset, "the asset's position covers its URL")
		assert.Equal(t, pos.Line, pos.EndLine, "the asset ends on its line")
		assert.Equal(t, pos.Column+len(want), pos.EndColumn, "the asset's end column is the byte after it")

		config := got.Packages[0].Config
		for _, tt := range []struct {
			name, text string
			id         schema0.Identifier
		}{
			{"routes_function", "func TemplateRoutes(", config.RoutesFunction},
			{"receiver_interface", "type RoutesReceiver ", config.ReceiverInterface},
			{"template_route_paths_type", "type TemplateRoutePaths ", config.TemplateRoutePathsType},
		} {
			require.NotNil(t, tt.id.Position, "%s position", tt.name)
			assert.Equal(t, "example.com/a", tt.id.Package, "%s package", tt.name)
			src, err := os.ReadFile(tt.id.Position.File)
			require.NoError(t, err, "%s file", tt.name)
			declaration := strings.Index(string(src), tt.text)
			require.GreaterOrEqual(t, declaration, 0, "%s declaration %q in %s", tt.name, tt.text, tt.id.Position.File)
			offset := declaration + strings.Index(tt.text, tt.id.Name)
			assert.Equal(t, offset, tt.id.Position.Offset, "%s offset", tt.name)
			assert.Equal(t, strings.Count(string(src[:offset]), "\n")+1, tt.id.Position.Line, "%s line", tt.name)
			assert.Equal(t, offset-strings.LastIndex(string(src[:offset]), "\n"), tt.id.Position.Column, "%s column in bytes", tt.name)
			assert.Zero(t, tt.id.Position.EndOffset, "%s is a place, not a stretch", tt.name)
		}
		goldenJSON(t, "explore-module", wd, stdout)
	})

	t.Run("explore-module over several entries", func(t *testing.T) {
		if testing.Short() {
			t.Skip("generates with the go command")
		}
		dir := generatedEntryModule(t, map[string]string{".": "Root", "workspace": "Space"}, nil)

		stdout, _, err := execute(t, dir, "explore-module", "--format", "json")
		require.NoError(t, err, "explore-module --format json")

		got := jsonContract[schema0.Module](t, stdout)
		require.Len(t, got.Packages, 2, "packages")
		for _, p := range got.Packages {
			require.NotNil(t, p.Config.Receiver, "%s receiver", p.Path)
			assert.NotEmpty(t, p.Config.Receiver.Name, "%s receiver name", p.Path)
		}
		goldenJSON(t, "explore-module-entries", dir, stdout)
	})
}
