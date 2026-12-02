package output_test

import (
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/typelate/muxt/command/schema0"
	"github.com/typelate/muxt/internal/output"
	"github.com/typelate/muxt/internal/source"
)

// TestIdentifierDeclarationInGoFiles states that a declaration in a package
// muxt did not type check from source is found in the package's Go files: the
// position is the first byte of the declared name, and a name the files do not
// declare, or a package whose files are unknown, has none.
func TestIdentifierDeclarationInGoFiles(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "a.go")
	second := filepath.Join(dir, "b.go")
	broken := filepath.Join(dir, "broken.go")
	writeFile(t, first, "package dep\n\ntype Server struct{}\n\nfunc New() *Server { return nil }\n\nvar Default = 1\n")
	writeFile(t, second, "package dep\n\nconst Limit = 2\n\nfunc (s *Server) Home() {}\n\nfunc (Server) Value() {}\n\ntype Set[T any] struct{}\n\nfunc (s *Set[T]) Add() {}\n\ntype Doer interface{ Do() }\n")
	writeFile(t, broken, "package dep\n\nfunc (\n")

	dep := types.NewPackage("example.com/dep", "dep")
	unknown := types.NewPackage("example.com/unknown", "unknown")
	pkg := source.Package{
		Fset:  token.NewFileSet(),
		Types: types.NewPackage("example.com/m", "m"),
		GoFiles: map[string][]string{
			"example.com/dep": {broken, first, second},
		},
	}
	named := func(name string) *types.Named {
		return types.NewNamed(types.NewTypeName(token.NoPos, dep, name, nil), types.NewStruct(nil, nil), nil)
	}
	method := func(recv types.Type, name string) *types.Func {
		sig := types.NewSignatureType(types.NewVar(token.NoPos, dep, "s", recv), nil, nil, nil, nil, false)
		return types.NewFunc(token.NoPos, dep, name, sig)
	}
	server := named("Server")

	for _, tt := range []struct {
		name string
		obj  types.Object
		file string
		want string // the text the position starts at
	}{
		{"a type", server.Obj(), first, "Server struct"},
		{"a func", types.NewFunc(token.NoPos, dep, "New", types.NewSignatureType(nil, nil, nil, nil, nil, false)), first, "New()"},
		{"a var", types.NewVar(token.NoPos, dep, "Default", types.Typ[types.Int]), first, "Default ="},
		{"a const", types.NewConst(token.NoPos, dep, "Limit", types.Typ[types.Int], nil), second, "Limit ="},
		{"a method on a pointer receiver", method(types.NewPointer(server), "Home"), second, "Home()"},
		{"a method on a value receiver", method(server, "Value"), second, "Value()"},
		{"a method of a generic type", method(types.NewPointer(named("Set")), "Add"), second, "Add()"},
		{"a method of an interface", method(named("Doer"), "Do"), second, "Do()"},
		{"a name no file declares", types.NewTypeName(token.NoPos, dep, "Missing", nil), "", ""},
		{"a method no file declares", method(server, "Missing"), "", ""},
		{"a package with unknown files", types.NewTypeName(token.NoPos, unknown, "Server", nil), "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := output.Identifier(pkg, tt.obj)
			if tt.file == "" {
				if got.Position != nil {
					t.Fatalf("Identifier(%s).Position = %+v, want none", tt.name, *got.Position)
				}
				return
			}
			if got.Position == nil {
				t.Fatalf("Identifier(%s).Position = nil, want %s", tt.name, tt.file)
			}
			assertStartsAt(t, tt.name, *got.Position, tt.file, tt.want)
		})
	}
}

func assertStartsAt(t *testing.T, name string, pos schema0.Position, file, want string) {
	t.Helper()
	if pos.File != file {
		t.Fatalf("%s: file = %q, want %q", name, pos.File, file)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data[pos.Offset:]), want) {
		t.Errorf("%s: the bytes at offset %d are %q, want them to start with %q", name, pos.Offset, data[pos.Offset:min(len(data), pos.Offset+len(want))], want)
	}
	lines := strings.Split(string(data[:pos.Offset]), "\n")
	if line, column := len(lines), len(lines[len(lines)-1])+1; pos.Line != line || pos.Column != column {
		t.Errorf("%s: line:column = %d:%d, want %d:%d", name, pos.Line, pos.Column, line, column)
	}
}

func writeFile(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
