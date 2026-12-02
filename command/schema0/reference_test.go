package schema0_test

import (
	"flag"
	"fmt"
	"go/ast"
	"go/token"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the generated part of docs/reference/json-output.md")

const (
	referencePath = "../../docs/reference/json-output.md"
	beginMarker   = "<!-- schema0:begin -->"
	endMarker     = "<!-- schema0:end -->"
)

// TestReferencePage states that the part of the reference page between the
// markers is what the structs and their doc comments say. Run it with -update
// to write the page, then read the diff.
func TestReferencePage(t *testing.T) {
	generated := referenceBlock(t)

	page, err := os.ReadFile(referencePath)
	if err != nil {
		t.Fatalf("reading %s: %v", referencePath, err)
	}
	text := string(page)
	before, rest, ok := strings.Cut(text, beginMarker)
	if !ok {
		t.Fatalf("%s has no %s line", referencePath, beginMarker)
	}
	_, after, ok := strings.Cut(rest, endMarker)
	if !ok {
		t.Fatalf("%s has no %s line", referencePath, endMarker)
	}
	want := before + beginMarker + "\n\n" + generated + "\n" + endMarker + after

	if *update {
		if err := os.WriteFile(referencePath, []byte(want), 0o644); err != nil {
			t.Fatalf("writing %s: %v", referencePath, err)
		}
		return
	}
	if text != want {
		t.Errorf("%s does not match command/schema0/schema0.go; rewrite it with: go test ./command/schema0 -run TestReferencePage -update", referencePath)
	}
}

// typeDecl is a type declared in schema0.go.
type typeDecl struct {
	name string
	doc  string
	// fields is nil for a type that is not a struct.
	fields *ast.StructType
	// of is the type a defined non-struct type is defined as.
	of string
}

// declaredTypes are the types of schema0.go in the order of the file.
func declaredTypes(t *testing.T) []typeDecl {
	t.Helper()
	var decls []typeDecl
	for _, decl := range parseSource(t).Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			ts := spec.(*ast.TypeSpec)
			doc := ts.Doc
			if doc == nil {
				doc = gen.Doc
			}
			d := typeDecl{name: ts.Name.Name, doc: paragraphs(doc)}
			switch typ := ts.Type.(type) {
			case *ast.StructType:
				d.fields = typ
			case *ast.Ident:
				d.of = typ.Name
			}
			decls = append(decls, d)
		}
	}
	return decls
}

// paragraphs is the text of a comment with each paragraph on one line.
func paragraphs(group *ast.CommentGroup) string {
	if group == nil {
		return ""
	}
	var out []string
	for _, p := range strings.Split(strings.TrimSpace(group.Text()), "\n\n") {
		out = append(out, strings.Join(strings.Fields(p), " "))
	}
	return strings.Join(out, "\n\n")
}

// referenceBlock is the generated part of the page: the shapes every output
// shares, then a section for each output type, with a table for each struct
// reachable from it.
func referenceBlock(t *testing.T) string {
	t.Helper()
	decls := declaredTypes(t)
	byName := make(map[string]typeDecl, len(decls))
	for _, d := range decls {
		byName[d.name] = d
	}

	var b strings.Builder
	emitted := make(map[string]bool)
	var emit func(level int, d typeDecl)
	emit = func(level int, d typeDecl) {
		if emitted[d.name] {
			return
		}
		emitted[d.name] = true
		heading := strings.Repeat("#", level) + " " + d.name + "\n\n"
		b.WriteString(heading)
		if d.doc != "" {
			b.WriteString(d.doc + "\n\n")
		}
		if d.fields == nil {
			fmt.Fprintf(&b, "Its members are those of [%s](#%s).\n\n", d.of, anchor(d.of))
			return
		}
		writeTable(t, &b, d, byName)
		for _, name := range referencedStructs(d, byName) {
			emit(level+1, byName[name])
		}
	}

	first := len(decls)
	for i, d := range decls {
		if d.fields != nil && hasField(d, "Schema") {
			first = i
			break
		}
	}
	b.WriteString("## Shapes\n\nThe shapes every output uses.\n\n")
	for _, d := range decls[:first] {
		emit(3, d)
	}
	for _, d := range decls[first:] {
		if d.fields != nil && !hasField(d, "Schema") {
			continue // printed under the output type that holds it
		}
		if d.fields == nil && d.of != "" && !hasField(byName[d.of], "Schema") {
			continue
		}
		emit(2, d)
	}
	return strings.TrimRight(b.String(), "\n") + "\n"
}

func hasField(d typeDecl, name string) bool {
	if d.fields == nil {
		return false
	}
	for _, f := range d.fields.Fields.List {
		for _, n := range f.Names {
			if n.Name == name {
				return true
			}
		}
	}
	return false
}

// referencedStructs are the structs d's members hold, in the order they are
// written, each once.
func referencedStructs(d typeDecl, byName map[string]typeDecl) []string {
	var names []string
	seen := make(map[string]bool)
	for _, f := range d.fields.Fields.List {
		name := baseName(f.Type)
		if ref, ok := byName[name]; ok && ref.fields != nil && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	return names
}

// baseName is the name of the type behind pointers, slices and arrays.
func baseName(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.StarExpr:
		return baseName(e.X)
	case *ast.ArrayType:
		return baseName(e.Elt)
	}
	return ""
}

func anchor(name string) string { return strings.ToLower(name) }

// writeTable writes one row for each JSON member of d. The members of an
// embedded struct are members of d, as encoding/json has it.
func writeTable(t *testing.T, b *strings.Builder, d typeDecl, byName map[string]typeDecl) {
	t.Helper()
	b.WriteString("| Key | JSON type | Description |\n|---|---|---|\n")
	var rows func(d typeDecl)
	rows = func(d typeDecl) {
		for _, f := range d.fields.Fields.List {
			if len(f.Names) == 0 {
				rows(byName[baseName(f.Type)])
				continue
			}
			tag, err := strconv.Unquote(f.Tag.Value)
			if err != nil {
				t.Fatalf("unquoting the tag of %s.%s: %v", d.name, f.Names[0].Name, err)
			}
			key, options, _ := strings.Cut(reflect.StructTag(tag).Get("json"), ",")
			typ := jsonType(f.Type, byName)
			if strings.Contains(options, "omitzero") || strings.Contains(options, "omitempty") {
				typ += ", optional"
			}
			fmt.Fprintf(b, "| `%s` | %s | %s |\n", key, typ, strings.ReplaceAll(strings.Join(strings.Fields(f.Doc.Text()), " "), "|", `\|`))
		}
	}
	rows(d)
	b.WriteString("\n")
}

// jsonType is how a member of Go type expr reads in JSON.
func jsonType(expr ast.Expr, byName map[string]typeDecl) string {
	switch e := expr.(type) {
	case *ast.StarExpr:
		return jsonType(e.X, byName)
	case *ast.ArrayType:
		return "array of " + jsonType(e.Elt, byName)
	case *ast.InterfaceType:
		return "any"
	case *ast.Ident:
		switch e.Name {
		case "string":
			return "string"
		case "bool":
			return "boolean"
		case "int", "uint64", "float64":
			return "number"
		case "any":
			return "any"
		}
		if _, ok := byName[e.Name]; ok {
			return fmt.Sprintf("[%s](#%s)", e.Name, anchor(e.Name))
		}
	}
	return fmt.Sprintf("%T", expr)
}
