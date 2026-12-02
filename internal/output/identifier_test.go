package output_test

import (
	"go/token"
	"go/types"
	"testing"

	"github.com/typelate/muxt/command/schema0"
	"github.com/typelate/muxt/internal/output"
	"github.com/typelate/muxt/internal/source"
)

// TestIdentifierPosition states which declarations have a position: one in
// a package muxt type checked from source, the described one or another loaded
// beside it, and none in a package go/types read from export data and whose
// files are unknown, whose importer makes positions up (a $GOROOT-relative
// file, column 1, an offset that counts lines). TestIdentifierDeclarationInGoFiles
// states the packages whose files are known.
func TestIdentifierPosition(t *testing.T) {
	fset := token.NewFileSet()
	parsed := fset.AddFile("/src/m/m.go", -1, 100)
	parsed.SetLines([]int{0, 20})
	other := fset.AddFile("/src/domain/domain.go", -1, 100)
	other.SetLines([]int{0, 20})
	imported := fset.AddFile("$GOROOT/src/context/context.go", -1, 100)

	described := types.NewPackage("example.com/m", "m")
	context := types.NewPackage("context", "context")
	domain := types.NewPackage("example.com/domain", "domain")
	pkg := source.Package{Fset: fset, Types: described, FromSource: []*types.Package{domain}}

	for _, tt := range []struct {
		name string
		obj  types.Object
		want schema0.Identifier
	}{
		{
			name: "a type of the described package",
			obj:  types.NewTypeName(parsed.Pos(25), described, "Server", nil),
			want: schema0.Identifier{Name: "Server", Package: "example.com/m", Position: &schema0.Position{File: "/src/m/m.go", Line: 2, Column: 6, Offset: 25}},
		},
		{
			name: "a type of another package type checked from source",
			obj:  types.NewTypeName(other.Pos(25), domain, "Page", nil),
			want: schema0.Identifier{Name: "Page", Package: "example.com/domain", Position: &schema0.Position{File: "/src/domain/domain.go", Line: 2, Column: 6, Offset: 25}},
		},
		{
			name: "a type read from export data",
			obj:  types.NewTypeName(imported.Pos(71), context, "Context", nil),
			want: schema0.Identifier{Name: "Context", Package: "context"},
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
