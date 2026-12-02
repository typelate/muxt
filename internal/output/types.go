package output

import (
	"go/types"
	"strconv"
	"strings"

	"github.com/typelate/muxt/command/schema0"
	"github.com/typelate/muxt/internal/source"
)

// NewType is t as text, with each mention of a named type in it and where that
// type is declared.
//
// The text is what types.TypeString(t, q) writes. NewType writes it itself,
// because TypeString cannot say where in the text a name stands; it calls q in
// the order TypeString does, so a qualifier that gives each package a name as
// it first sees it, such as an astgen.TypeFormatter, gives the names it would
// have. A mention covers the qualifier and the name, as in "time.Duration".
//
// A struct and an interface are the one place NewType hands the writing to
// TypeString: go/types spells them with rules of their own (the
// "interface{comparable}" special case, the package comment on an unexported
// field when q is nil), and their members are not names of the type, so they
// add no mention. Every other type is written here, so the text is never
// TypeString's by a fallback; the guard test in types_test.go states that the
// two agree for each kind.
//
// pkg is the package the output describes; a mention's position is read as
// Identifier reads it.
func NewType(pkg source.Package, t types.Type, q types.Qualifier) schema0.Type {
	if t == nil {
		// What TypeString writes for a nil type.
		return schema0.Type{Text: "<nil>"}
	}
	w := &typeWriter{pkg: pkg, qualifier: q}
	w.typ(t)
	return schema0.Type{Text: w.text.String(), Names: w.names}
}

// typeWriter writes a type as go/types does, and records the named types it
// writes.
type typeWriter struct {
	pkg       source.Package
	qualifier types.Qualifier
	text      strings.Builder
	names     []schema0.TypeName
}

func (w *typeWriter) typ(t types.Type) {
	switch t := t.(type) {
	case *types.Basic:
		if t.Kind() == types.UnsafePointer {
			// go/types writes it as a named type of package unsafe.
			w.typeName(types.Unsafe.Scope().Lookup(t.Name()).(*types.TypeName))
			return
		}
		w.text.WriteString(t.Name())
	case *types.Named:
		w.typeName(t.Obj())
		w.instanceOrParameters(t.TypeArgs(), t.TypeParams())
	case *types.Alias:
		w.typeName(t.Obj())
		w.instanceOrParameters(t.TypeArgs(), t.TypeParams())
	case *types.TypeParam:
		w.text.WriteString(t.Obj().Name())
		if types.Universe.Lookup(t.Obj().Name()) != nil {
			// go/types marks a type parameter named like a predeclared type.
			w.text.WriteString("/* type parameter */")
		}
	case *types.Union:
		for i := range t.Len() {
			if i > 0 {
				w.text.WriteString(" | ")
			}
			term := t.Term(i)
			if term.Tilde() {
				w.text.WriteByte('~')
			}
			w.typ(term.Type())
		}
	case *types.Tuple:
		w.tuple(t, false)
	case *types.Pointer:
		w.text.WriteByte('*')
		w.typ(t.Elem())
	case *types.Slice:
		w.text.WriteString("[]")
		w.typ(t.Elem())
	case *types.Array:
		w.text.WriteByte('[')
		w.text.WriteString(strconv.FormatInt(t.Len(), 10))
		w.text.WriteByte(']')
		w.typ(t.Elem())
	case *types.Map:
		w.text.WriteString("map[")
		w.typ(t.Key())
		w.text.WriteByte(']')
		w.typ(t.Elem())
	case *types.Chan:
		w.channel(t)
	case *types.Signature:
		w.text.WriteString("func")
		w.signature(t)
	case *types.Struct, *types.Interface:
		w.text.WriteString(types.TypeString(t, w.qualifier))
	default:
		// A type implemented outside go/types, which TypeString writes with String.
		w.text.WriteString(t.String())
	}
}

// instanceOrParameters writes what follows the name of a generic type: the
// type arguments of an instance, or the type parameters of one not
// instantiated.
func (w *typeWriter) instanceOrParameters(args *types.TypeList, params *types.TypeParamList) {
	switch {
	case args.Len() > 0:
		w.typeArguments(args)
	case params.Len() > 0:
		w.typeParameters(params)
	}
}

// typeParameters writes "[K comparable, V any]": consecutive parameters of one
// constraint share it, as go/types writes them.
func (w *typeWriter) typeParameters(params *types.TypeParamList) {
	w.text.WriteByte('[')
	var prev types.Type
	for i := range params.Len() {
		p := params.At(i)
		if i > 0 {
			if p.Constraint() != prev {
				w.text.WriteByte(' ')
				w.typ(prev)
			}
			w.text.WriteString(", ")
		}
		prev = p.Constraint()
		w.typ(p)
	}
	if prev != nil {
		w.text.WriteByte(' ')
		w.typ(prev)
	}
	w.text.WriteByte(']')
}

// typeName writes the qualifier and name of obj and records the mention.
func (w *typeWriter) typeName(obj *types.TypeName) {
	start := w.text.Len()
	if pkg := obj.Pkg(); pkg != nil {
		qualifier := pkg.Path()
		if w.qualifier != nil {
			qualifier = w.qualifier(pkg)
		}
		if qualifier != "" {
			w.text.WriteString(qualifier)
			w.text.WriteByte('.')
		}
	}
	w.text.WriteString(obj.Name())
	w.names = append(w.names, schema0.TypeName{Identifier: Identifier(w.pkg, obj), Start: start, End: w.text.Len()})
}

func (w *typeWriter) typeArguments(args *types.TypeList) {
	w.text.WriteByte('[')
	for i := range args.Len() {
		if i > 0 {
			w.text.WriteString(", ")
		}
		w.typ(args.At(i))
	}
	w.text.WriteByte(']')
}

func (w *typeWriter) channel(c *types.Chan) {
	var parens bool
	switch c.Dir() {
	case types.SendOnly:
		w.text.WriteString("chan<- ")
	case types.RecvOnly:
		w.text.WriteString("<-chan ")
	default:
		w.text.WriteString("chan ")
		// chan (<-chan T) requires parentheses.
		if inner, ok := c.Elem().(*types.Chan); ok && inner.Dir() == types.RecvOnly {
			parens = true
		}
	}
	if parens {
		w.text.WriteByte('(')
	}
	w.typ(c.Elem())
	if parens {
		w.text.WriteByte(')')
	}
}

// signature writes the parameters and results of sig, which follow "func".
func (w *typeWriter) signature(sig *types.Signature) {
	if sig.TypeParams().Len() > 0 {
		w.typeParameters(sig.TypeParams())
	}
	w.tuple(sig.Params(), sig.Variadic())
	switch results := sig.Results(); {
	case results.Len() == 0:
	case results.Len() == 1 && results.At(0).Name() == "":
		w.text.WriteByte(' ')
		w.typ(results.At(0).Type())
	default:
		w.text.WriteByte(' ')
		w.tuple(results, false)
	}
}

func (w *typeWriter) tuple(tuple *types.Tuple, variadic bool) {
	w.text.WriteByte('(')
	for i := range tuple.Len() {
		v := tuple.At(i)
		if i > 0 {
			w.text.WriteString(", ")
		}
		if v.Name() != "" {
			w.text.WriteString(v.Name())
			w.text.WriteByte(' ')
		}
		if slice, ok := v.Type().(*types.Slice); ok && variadic && i == tuple.Len()-1 {
			w.text.WriteString("...")
			w.typ(slice.Elem())
			continue
		}
		w.typ(v.Type())
		if variadic && i == tuple.Len()-1 {
			// append(slice, str...) is written with the dots after the type.
			w.text.WriteString("...")
		}
	}
	w.text.WriteByte(')')
}
