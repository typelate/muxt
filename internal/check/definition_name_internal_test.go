package check

import (
	"testing"

	"github.com/typelate/htt/lex"
)

// TestDefinitionNameSpan states that NameSpan covers the bytes of the
// template's name in the file, however the name's quotes are written there.
func TestDefinitionNameSpan(t *testing.T) {
	const name = "GET / F()"
	for _, tt := range []struct {
		name string
		// file is the bytes of the file the definitions are read from.
		file string
		// literal reports whether the template text is a Go string literal.
		literal bool
	}{
		{
			name: "template file",
			file: `{{define "GET / F()"}}x` + "\n" + `{{end}}`,
		},
		{
			name:    "raw string literal",
			file:    "package p\n\nvar t = x.Parse(`{{define \"GET / F()\"}}x\n{{end}}`)\n",
			literal: true,
		},
		{
			name:    "interpreted string literal with escaped quotes",
			file:    `package p` + "\n\n" + `var t = x.Parse("{{define \"GET / F()\"}}x\n{{end}}")` + "\n",
			literal: true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var defs []Definition
			if tt.literal {
				fset, lit := findLiteral(t, tt.file)
				defs = definitionsInLiteral(fset, lit, "app", lex.NewOptions())
			} else {
				defs = definitionsIn("a.gohtml", "a.gohtml", tt.file, lex.NewOptions())
			}
			var got Definition
			for _, def := range defs {
				if def.Name == name {
					got = def
				}
			}
			if !got.NameSpan.IsValid() {
				t.Fatalf("no definition for %q", name)
			}
			span := got.NameSpan
			if covers := tt.file[span.Offset : span.Offset+span.Length]; covers != name {
				t.Errorf("NameSpan covers %q, want %q", covers, name)
			}
			if end := span.End.Offset; end != span.Offset+span.Length {
				t.Errorf("NameSpan.End.Offset = %d, want %d", end, span.Offset+span.Length)
			}
		})
	}
}
