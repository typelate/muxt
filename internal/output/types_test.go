package output_test

import (
	"go/token"
	"go/types"
	"testing"

	"github.com/typelate/muxt/command/schema0"
	"github.com/typelate/muxt/internal/astgen"
	"github.com/typelate/muxt/internal/fake"
	"github.com/typelate/muxt/internal/output"
	"github.com/typelate/muxt/internal/source"
)

const typesSource = `package m

type Server struct{}
type Row struct{}
type TemplateData[R, T any] struct{}
type Pair[K comparable, V any] struct{}
type ID = int
type List[T any] = []T
type Option func(*Server)

var (
	Data     *TemplateData[*Server, []Row]
	Rows     map[string][]*Server
	Four     [4]Row
	Both     chan Row
	Receive  <-chan Row
	Send     chan<- Row
	Nested   chan (<-chan Row)
	Handler  func(s Server, ids ...int) (Row, error)
	Plain    func(Row, ...Row) Row
	Named    func() (n int, err error)
	Anon     struct{ A Row; B *Server }
	Iface    interface{ Serve() }
	Two      Pair[string, ID]
	Aliased  List[Row]
	Anything any
	Failure  error
	Failures []error
	Opt      Option
	NoArgs   func()
	Partial  TemplateData[Server, int64]
	Plains   []string
)

type Number interface{ ~int | ~float64 }

func Sum[N Number](ns ...N) N { var n N; return n }
func Shadow[int any](x int)   {}
`

func TestNewType(t *testing.T) {
	pkg := fake.Check(t, "example.com/m", map[string]string{"a.go": typesSource})
	declared := func(name string) types.Type { return pkg.Scope().Lookup(name).Type() }

	other := types.NewPackage("example.com/other", "other")
	duration := types.NewNamed(types.NewTypeName(token.NoPos, other, "Duration", nil), types.Typ[types.Int64], nil)
	elsewhere := types.NewPackage("example.com/x/other", "other")
	elsewhereDuration := types.NewNamed(types.NewTypeName(token.NoPos, elsewhere, "Duration", nil), types.Typ[types.Int64], nil)

	for _, tt := range []struct {
		name  string
		typ   types.Type
		names []string
	}{
		{name: "a basic type", typ: declared("Plains"), names: nil},
		{name: "an instantiated generic", typ: declared("Data"), names: []string{"TemplateData", "Server", "Row"}},
		{name: "an instantiated generic of values", typ: declared("Partial"), names: []string{"TemplateData", "Server"}},
		{name: "a map of slices of pointers", typ: declared("Rows"), names: []string{"Server"}},
		{name: "an array", typ: declared("Four"), names: []string{"Row"}},
		{name: "a bidirectional channel", typ: declared("Both"), names: []string{"Row"}},
		{name: "a receive channel", typ: declared("Receive"), names: []string{"Row"}},
		{name: "a send channel", typ: declared("Send"), names: []string{"Row"}},
		{name: "a channel of receive channels", typ: declared("Nested"), names: []string{"Row"}},
		{name: "a function with names and a variadic parameter", typ: declared("Handler"), names: []string{"Server", "Row", "error"}},
		{name: "a function with unnamed parameters", typ: declared("Plain"), names: []string{"Row", "Row", "Row"}},
		{name: "a function with named results", typ: declared("Named"), names: []string{"error"}},
		{name: "a function with nothing", typ: declared("NoArgs"), names: nil},
		{name: "a struct, whose members are not mentions", typ: declared("Anon"), names: nil},
		{name: "an interface", typ: declared("Iface"), names: nil},
		{name: "a generic with an alias argument", typ: declared("Two"), names: []string{"Pair", "ID"}},
		{name: "a generic alias", typ: declared("Aliased"), names: []string{"List", "Row"}},
		{name: "any", typ: declared("Anything"), names: []string{"any"}},
		{name: "error", typ: declared("Failure"), names: []string{"error"}},
		{name: "a slice of error", typ: declared("Failures"), names: []string{"error"}},
		{name: "a named function type", typ: declared("Opt"), names: []string{"Option"}},
		{name: "a type of another package", typ: types.NewSlice(types.NewPointer(duration)), names: []string{"Duration"}},
		{name: "two packages of one name", typ: types.NewMap(duration, elsewhereDuration), names: []string{"Duration", "Duration"}},
		{name: "unsafe.Pointer, a named type of package unsafe", typ: types.Typ[types.UnsafePointer], names: []string{"Pointer"}},
		{name: "an uninstantiated generic with parameters of one constraint", typ: declared("TemplateData"), names: []string{"TemplateData", "any"}},
		{name: "an uninstantiated generic with parameters of two constraints", typ: declared("Pair"), names: []string{"Pair", "comparable", "any"}},
		{name: "an uninstantiated generic alias", typ: declared("List"), names: []string{"List", "any"}},
		{name: "a generic function", typ: declared("Sum"), names: []string{"Number"}},
		{name: "a type parameter that shadows a predeclared name", typ: declared("Shadow"), names: []string{"any"}},
		{name: "a parameter list", typ: declared("Handler").(*types.Signature).Params(), names: []string{"Server"}},
		{name: "a union", typ: types.NewUnion([]*types.Term{types.NewTerm(true, types.Typ[types.Int]), types.NewTerm(false, declared("Server"))}), names: []string{"Server"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// The qualifier remembers the names it gave, so each side has its own.
			got := output.NewType(source.Package{Fset: fake.FileSet, Types: pkg}, tt.typ, astgen.NewTypeFormatter("example.com/m").Qualifier)
			want := types.TypeString(tt.typ, astgen.NewTypeFormatter("example.com/m").Qualifier)
			if got.Text != want {
				t.Fatalf("NewType(%s).Text = %q, want %q", tt.name, got.Text, want)
			}
			var names []string
			end := 0
			for _, n := range got.Names {
				names = append(names, n.Name)
				if n.Start < end || n.End > len(got.Text) || n.Start >= n.End {
					t.Errorf("NewType(%s) mention %s spans [%d, %d) after %d in %q", tt.name, n.Name, n.Start, n.End, end, got.Text)
					continue
				}
				end = n.End
				if mention := got.Text[n.Start:n.End]; len(mention) < len(n.Name) || mention[len(mention)-len(n.Name):] != n.Name {
					t.Errorf("NewType(%s) mention %s is %q in %q, want it to end with the name", tt.name, n.Name, mention, got.Text)
				}
			}
			if !equalStrings(names, tt.names) {
				t.Errorf("NewType(%s) names = %v, want %v", tt.name, names, tt.names)
			}
		})
	}
}

// TestNewTypeQualifiers states that the text and the mentions follow the
// qualifier: a package of the output's own is unqualified, two packages of one
// name are written as the formatter names them, and with no qualifier the
// import path is the qualifier.
func TestNewTypeQualifiers(t *testing.T) {
	other := types.NewPackage("example.com/other", "other")
	duration := types.NewNamed(types.NewTypeName(token.NoPos, other, "Duration", nil), types.Typ[types.Int64], nil)
	elsewhere := types.NewPackage("example.com/x/other", "other")
	elsewhereDuration := types.NewNamed(types.NewTypeName(token.NoPos, elsewhere, "Duration", nil), types.Typ[types.Int64], nil)
	pair := types.NewMap(duration, elsewhereDuration)

	tf := astgen.NewTypeFormatter("example.com/m")
	got := output.NewType(source.Package{Fset: token.NewFileSet()}, pair, tf.Qualifier)
	if want := "map[other.Duration]other.Duration"; got.Text != want {
		t.Fatalf("NewType(map of two Durations).Text = %q, want %q", got.Text, want)
	}
	spans := [][2]int{{4, 18}, {19, 33}}
	if len(got.Names) != len(spans) {
		t.Fatalf("NewType(map of two Durations).Names = %+v, want %d mentions", got.Names, len(spans))
	}
	for i, n := range got.Names {
		if [2]int{n.Start, n.End} != spans[i] {
			t.Errorf("mention %d spans %v, want %v", i, [2]int{n.Start, n.End}, spans[i])
		}
		if n.Package != []string{"example.com/other", "example.com/x/other"}[i] {
			t.Errorf("mention %d is of package %q", i, n.Package)
		}
	}

	got = output.NewType(source.Package{Fset: token.NewFileSet()}, duration, nil)
	if want := "example.com/other.Duration"; got.Text != want {
		t.Errorf("NewType(Duration, nil).Text = %q, want %q", got.Text, want)
	}
	if len(got.Names) != 1 || got.Names[0].Start != 0 || got.Names[0].End != len(got.Text) {
		t.Errorf("NewType(Duration, nil).Names = %+v, want one mention of all of it", got.Names)
	}
}

// TestNewTypeMentionPosition states where a mention says its type is
// declared.
func TestNewTypeMentionPosition(t *testing.T) {
	pkg := fake.Check(t, "example.com/m", map[string]string{"a.go": typesSource})
	described := source.Package{Fset: fake.FileSet, Types: pkg}
	got := output.NewType(described, pkg.Scope().Lookup("Data").Type(), nil)

	if len(got.Names) != 3 {
		t.Fatalf("NewType(Data).Names = %+v, want three mentions", got.Names)
	}
	server := got.Names[1]
	if server.Name != "Server" || server.Package != "example.com/m" {
		t.Fatalf("second mention = %+v, want Server of example.com/m", server.Identifier)
	}
	if server.Position == nil {
		t.Fatalf("Server has no position")
	}
	want := schema0.Position{File: "a.go", Line: 3, Column: 6, Offset: 16}
	if *server.Position != want {
		t.Errorf("Server position = %+v, want %+v", *server.Position, want)
	}
	if builtin := output.NewType(described, pkg.Scope().Lookup("Failure").Type(), nil).Names[0]; builtin.Package != "" || builtin.Position != nil {
		t.Errorf("error = %+v, want a name alone", builtin.Identifier)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
