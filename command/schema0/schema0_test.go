package schema0_test

import (
	"bytes"
	stdjson "encoding/json"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/typelate/muxt/command/schema0"
)

func parseSource(t *testing.T) *ast.File {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), "schema0.go", nil, parser.ParseComments)
	if err != nil {
		t.Fatalf("parsing schema0.go: %v", err)
	}
	return f
}

func TestImportsOnlyTheStandardLibrary(t *testing.T) {
	for _, spec := range parseSource(t).Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatalf("unquoting import %s: %v", spec.Path.Value, err)
		}
		if first, _, _ := strings.Cut(path, "/"); strings.Contains(first, ".") {
			t.Errorf("schema0 imports %q, want the standard library only", path)
		}
	}
}

func TestEveryExportedTypeHasADocComment(t *testing.T) {
	for _, decl := range parseSource(t).Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gen.Specs {
			switch spec := spec.(type) {
			case *ast.TypeSpec:
				if spec.Doc == nil && gen.Doc == nil {
					t.Errorf("type %s has no doc comment", spec.Name.Name)
				}
			case *ast.ValueSpec:
				if spec.Doc == nil && gen.Doc == nil {
					t.Errorf("%s has no doc comment", spec.Names[0].Name)
				}
			}
		}
	}
}

// TestEveryExportedFieldHasADocComment keeps the generated reference page
// from printing a member with no description.
func TestEveryExportedFieldHasADocComment(t *testing.T) {
	for _, decl := range parseSource(t).Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gen.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			st, ok := ts.Type.(*ast.StructType)
			if !ok {
				continue
			}
			for _, field := range st.Fields.List {
				if len(field.Names) == 0 {
					continue // embedded: documented where its type is declared
				}
				if field.Doc == nil {
					t.Errorf("%s.%s has no doc comment", ts.Name.Name, field.Names[0].Name)
				}
			}
		}
	}
}

func TestEveryKeyIsSnakeCase(t *testing.T) {
	snakeCase := regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)
	jsonTag := regexp.MustCompile(`json:"([^",]*)`)
	for _, decl := range parseSource(t).Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gen.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			st, ok := ts.Type.(*ast.StructType)
			if !ok {
				continue
			}
			for _, field := range st.Fields.List {
				if len(field.Names) == 0 {
					continue // embedded: its members' keys are linted where it is declared
				}
				if field.Tag == nil {
					t.Errorf("%s.%s has no json tag", ts.Name.Name, field.Names[0].Name)
					continue
				}
				tag, err := strconv.Unquote(field.Tag.Value)
				if err != nil {
					t.Fatalf("unquoting tag of %s.%s: %v", ts.Name.Name, field.Names[0].Name, err)
				}
				match := jsonTag.FindStringSubmatch(tag)
				if match == nil {
					t.Errorf("%s.%s has tag %s, want a json key", ts.Name.Name, field.Names[0].Name, tag)
					continue
				}
				if key := match[1]; !snakeCase.MatchString(key) {
					t.Errorf("%s.%s has key %q, want snake_case", ts.Name.Name, field.Names[0].Name, key)
				}
			}
		}
	}
}

// encode is how the commands write: indented with tabs, members of a map
// sorted, and the characters encoding/json escapes escaped.
func encode(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v,
		jsontext.WithIndent("\t"),
		json.Deterministic(true),
		jsontext.EscapeForHTML(true),
		jsontext.EscapeForJS(true),
	)
	if err != nil {
		t.Fatalf("encoding %T: %v", v, err)
	}
	return b
}

func position(file string, line int) schema0.Position {
	return schema0.Position{File: file, Line: line, Column: 3, Offset: 40 + line, EndLine: line, EndColumn: 9, EndOffset: 46 + line}
}

func identifier(name string) schema0.Identifier {
	pos := position("/m/a.go", 4)
	return schema0.Identifier{Name: name, Package: "example.com/m", Position: &pos}
}

func typeOf(text string) schema0.Type {
	return schema0.Type{Text: text, Names: []schema0.TypeName{{Identifier: identifier("Server"), Start: 1, End: 7}}}
}

type outputs struct {
	routes    *schema0.Routes
	calls     *schema0.TemplateCalls
	module    *schema0.Module
	mutations *schema0.Mutations
}

// full is a value of each output type with every member set, so a member
// that does not survive the round trip, or a tag that v1 and v2 read
// differently, shows.
func full() outputs {
	pkg := schema0.Package{Path: "example.com/m", Dir: "/m"}
	receiver := identifier("Server")
	data := typeOf("*TemplateData[*Server, int]")
	return outputs{
		routes: &schema0.Routes{Schema: schema0.Version, MuxtVersion: "(devel)", Sets: []schema0.RouteSet{{
			Key: "example.com/m", Entry: `packages["example.com/m"][0]`, Package: pkg,
			TemplatesVariable: identifier("templates"), Receiver: &receiver,
			ReceiverMethods: []schema0.Function{{Identifier: identifier("Home"), Signature: typeOf("func() int")}},
			Functions:       []schema0.Function{},
			Routes:          []schema0.Route{{Name: "GET /{$} Home()", Position: position("/m/a.gohtml", 1), Template: position("/m/a.gohtml", 1)}},
			Overrides:       []schema0.Override{{Name: "GET /", Replaced: position("/m/a.gohtml", 1), Kept: position("/m/b.gohtml", 2)}},
			Configuration: []schema0.SettingGroup{{Source: "flags", File: "/m/muxt.json", Settings: []schema0.Setting{
				{Key: "output_file", Value: "a_gen.go"}, {Key: "logger", Value: true}, {Key: "templates_variables", Value: []any{"a", "b"}},
			}}},
		}}},
		calls: &schema0.TemplateCalls{Schema: schema0.Version, MuxtVersion: "(devel)", Sets: []schema0.TemplateSet{{
			Key: "example.com/m", Entry: `packages["example.com/m"][0]`, Package: pkg, TemplatesVariable: identifier("templates"),
			Templates: []schema0.TemplateReferences{{Name: "GET /", References: []schema0.TemplateReference{
				{Name: "row", Kind: "template", Position: position("/m/a.gohtml", 3), Data: &data},
			}}},
		}}},
		module: &schema0.Module{Schema: schema0.Version, MuxtVersion: "(devel)", Path: "example.com/m", Dir: "/m", Packages: []schema0.ModulePackage{{
			Package: pkg, GeneratedBy: "v0.1.0",
			Config: schema0.PackageConfig{
				RoutesFunction: identifier("TemplateRoutes"), ReceiverInterface: identifier("RoutesReceiver"), Receiver: &receiver,
				TemplateRoutePathsType: identifier("TemplateRoutePaths"),
				OutputHTMX:             true, OutputDatastar: true, Logger: true, PathPrefix: true, Middleware: true,
			},
			Commands:       schema0.PackageCommands{ListRoutes: "muxt -C /m", Calls: "c", Callers: "d", Check: "e", Generate: "f"},
			ExternalAssets: []schema0.ExternalAsset{{URL: "https://example.com/a.js", Position: position("/m/a.gohtml", 2)}},
		}}},
		mutations: &schema0.Mutations{
			Schema: schema0.Version, MuxtVersion: "(devel)", Baseline: schema0.Baseline{Passed: true, Seconds: 1.5},
			DryRun: true, Seed: 1, Templates: 1, Complexity: 2, Total: 2, Killed: 1, Flaky: 1, Missed: 1, Skipped: 1,
			Groups: []schema0.Group{{CallSite: position("/m/a.go", 9), Entry: "GET /", DataType: data, Templates: []schema0.TemplateReport{{
				Template: "GET /", File: "/m/a.gohtml", DataType: data, ViaTemplateCall: true, Complexity: 2,
				Results: []schema0.Result{{Status: "KILL", Operator: "execute_template", Position: position("/m/a.gohtml", 1), Original: "a", Mutated: "b", Reason: "r", Seconds: 0.5}},
			}}}},
			Trimmed: []schema0.Trimmed{{CallSite: position("/m/a.go", 9), Template: "row", DataType: data, FirstSeenAt: position("/m/a.go", 5)}},
			Diff:    "HEAD", DiffError: "e", Unchanged: []schema0.Unchanged{{Template: "x", File: "/m/a.gohtml", DataType: data}},
			CoverageKnown: true, Unreached: []schema0.Unreached{{Template: "x", File: "/m/a.gohtml", Position: position("/m/a.gohtml", 1), Operator: "o", Mutated: "m"}},
			IncludeUncoveredNodes: true, Note: "<n> & m",
		},
	}
}

func decodeV1(t *testing.T, b []byte, into any) {
	t.Helper()
	dec := stdjson.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		t.Fatalf("decoding with encoding/json, unknown members refused: %v\n%s", err, b)
	}
}

// TestRoundTrip states that a command's output decodes strictly with both
// encoding/json and encoding/json/v2 and encodes back to the same bytes.
func TestRoundTrip(t *testing.T) {
	all := full()
	t.Run("routes", func(t *testing.T) { roundTrip(t, all.routes) })
	t.Run("calls", func(t *testing.T) { roundTrip(t, all.calls) })
	t.Run("callers", func(t *testing.T) {
		callers := schema0.TemplateCallers(*all.calls)
		roundTrip(t, &callers)
	})
	t.Run("module", func(t *testing.T) { roundTrip(t, all.module) })
	t.Run("mutations", func(t *testing.T) { roundTrip(t, all.mutations) })
}

func roundTrip[T any](t *testing.T, value *T) {
	t.Helper()
	want := encode(t, value)

	var v2 T
	if err := json.Unmarshal(want, &v2, json.RejectUnknownMembers(true)); err != nil {
		t.Fatalf("decoding with encoding/json/v2, unknown members rejected: %v", err)
	}
	if got := encode(t, &v2); !bytes.Equal(got, want) {
		t.Errorf("v2 decode then encode differs:\n got %s\nwant %s", got, want)
	}

	var v1 T
	decodeV1(t, want, &v1)
	if got := encode(t, &v1); !bytes.Equal(got, want) {
		t.Errorf("v1 decode then encode differs:\n got %s\nwant %s", got, want)
	}
}

func TestAbsentMembersAreOmitted(t *testing.T) {
	got := string(encode(t, &schema0.Identifier{Name: "string"}))
	for _, key := range []string{"package", "position"} {
		if strings.Contains(got, `"`+key+`"`) {
			t.Errorf("builtin identifier %s has %q, want it absent", got, key)
		}
	}
	got = string(encode(t, &schema0.Position{File: "/a", Line: 1, Column: 1}))
	for _, key := range []string{"end_line", "end_column", "end_offset"} {
		if strings.Contains(got, `"`+key+`"`) {
			t.Errorf("position %s has %q, want it absent", got, key)
		}
	}
	if !strings.Contains(got, `"offset": 0`) {
		t.Errorf("position %s lacks offset 0, want it present", got)
	}
}
