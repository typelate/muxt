package output_test

import (
	"go/types"
	"testing"

	"github.com/typelate/muxt/internal/fake"
	"github.com/typelate/muxt/internal/output"
	"github.com/typelate/muxt/internal/source"
)

const templateDataSource = `package m

type Server struct{}
type Row struct{}
type TemplateData[R, T any] struct{}
type Page[R, T any] struct{}
type Box[T any] struct{}

var (
	Pointer *TemplateData[*Server, []Row]
	Value   TemplateData[*Server, int]
	Renamed *Page[*Server, int]
	Single  *Box[Server]
	Plain   []Row
	Ptrs    **TemplateData[*Server, int]
)
`

func TestTemplateData(t *testing.T) {
	pkg := fake.Check(t, "example.com/m", map[string]string{"a.go": templateDataSource})
	declared := func(name string) types.Type { return pkg.Scope().Lookup(name).Type() }

	for _, tt := range []struct {
		name     string
		typ      types.Type
		dataType string
		receiver string
		result   string
	}{
		{name: "a pointer to the template data type", typ: declared("Pointer"), dataType: "TemplateData", receiver: "*Server", result: "[]Row"},
		{name: "the template data type itself", typ: declared("Value"), dataType: "TemplateData", receiver: "*Server", result: "int"},
		{name: "a renamed template data type", typ: declared("Renamed"), dataType: "Page", receiver: "*Server", result: "int"},
		{name: "a type named otherwise", typ: declared("Renamed"), dataType: "TemplateData"},
		{name: "a generic of one argument", typ: declared("Single"), dataType: "Box"},
		{name: "a slice", typ: declared("Plain"), dataType: "TemplateData"},
		{name: "a pointer to a pointer", typ: declared("Ptrs"), dataType: "TemplateData"},
		{name: "no type", typ: nil, dataType: "TemplateData"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			receiver, result := output.TemplateData(source.Package{Fset: fake.FileSet, Types: pkg}, tt.typ, tt.dataType, func(*types.Package) string { return "" })
			if (receiver != nil) != (tt.receiver != "") || (result != nil) != (tt.result != "") {
				t.Fatalf("TemplateData(%s, %q) = %v, %v, want receiver %q and result %q", tt.name, tt.dataType, receiver, result, tt.receiver, tt.result)
			}
			if receiver != nil && receiver.Text != tt.receiver {
				t.Errorf("TemplateData(%s, %q) receiver = %q, want %q", tt.name, tt.dataType, receiver.Text, tt.receiver)
			}
			if result != nil && result.Text != tt.result {
				t.Errorf("TemplateData(%s, %q) result = %q, want %q", tt.name, tt.dataType, result.Text, tt.result)
			}
		})
	}
}
