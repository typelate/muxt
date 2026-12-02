package output_test

import (
	"go/token"
	"go/types"
	"testing"

	"github.com/typelate/muxt/internal/output"
	"github.com/typelate/muxt/internal/source"
	"github.com/typelate/muxt/output/schema1"
)

// TestIdentifierPosition states which declarations have a position: one in
// the package the output describes, which muxt parsed, and none in a package
// go/types read from export data, whose importer makes positions up (a
// $GOROOT-relative file, column 1, an offset that counts lines).
func TestIdentifierPosition(t *testing.T) {
	fset := token.NewFileSet()
	parsed := fset.AddFile("/src/m/m.go", -1, 100)
	parsed.SetLines([]int{0, 20})
	imported := fset.AddFile("$GOROOT/src/context/context.go", -1, 100)

	described := types.NewPackage("example.com/m", "m")
	context := types.NewPackage("context", "context")
	pkg := source.Package{Fset: fset, Types: described}

	for _, tt := range []struct {
		name string
		obj  types.Object
		want schema1.Identifier
	}{
		{
			name: "a type of the described package",
			obj:  types.NewTypeName(parsed.Pos(25), described, "Server", nil),
			want: schema1.Identifier{Name: "Server", Package: "example.com/m", Position: &schema1.Position{File: "/src/m/m.go", Line: 2, Column: 6, Offset: 25}},
		},
		{
			name: "a type read from export data",
			obj:  types.NewTypeName(imported.Pos(71), context, "Context", nil),
			want: schema1.Identifier{Name: "Context", Package: "context"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := output.Identifier(pkg, tt.obj)
			if got.Name != tt.want.Name || got.Package != tt.want.Package {
				t.Fatalf("Identifier(%s) = %+v, want %+v", tt.name, got, tt.want)
			}
			switch {
			case tt.want.Position == nil && got.Position != nil:
				t.Errorf("Identifier(%s).Position = %+v, want none", tt.name, *got.Position)
			case tt.want.Position != nil && (got.Position == nil || *got.Position != *tt.want.Position):
				t.Errorf("Identifier(%s).Position = %+v, want %+v", tt.name, got.Position, *tt.want.Position)
			}
		})
	}
}
