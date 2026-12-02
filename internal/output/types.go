package output

import (
	"go/token"
	"go/types"
	"strconv"
	"strings"

	"github.com/typelate/muxt/output/schema1"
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
// A type that is not a named type, a pointer, a slice, an array, a map, a
// channel, a function or a basic type -- a struct, an interface -- is written by
// TypeString and adds no mention: its members are not names of the type.
// Should NewType's text ever differ from TypeString's, as it does for a generic
// type that has not been instantiated, the result is TypeString's text without
// mentions, since an offset into the wrong text is worse than no offset.
func NewType(fset *token.FileSet, t types.Type, q types.Qualifier) schema1.Type {
	if t == nil {
		return schema1.Type{Text: "<nil>"}
	}
	w := &typeWriter{fset: fset, qualifier: q}
	w.typ(t)
	if want := types.TypeString(t, q); w.text.String() != want {
		return schema1.Type{Text: want}
	}
	return schema1.Type{Text: w.text.String(), Names: w.names}
}

// typeWriter writes a type as go/types does, and records the named types it
// writes.
type typeWriter struct {
	fset      *token.FileSet
	qualifier types.Qualifier
	text      strings.Builder
	names     []schema1.TypeName
}

func (w *typeWriter) typ(t types.Type) {
	switch t := t.(type) {
	case *types.Basic:
		if t.Kind() == types.UnsafePointer {
			// go/types writes it as a name of package unsafe.
			w.verbatim(t)
			return
		}
		w.text.WriteString(t.Name())
	case *types.Named:
		w.typeName(t.Obj())
		if args := t.TypeArgs(); args.Len() > 0 {
			w.typeArguments(args)
		}
	case *types.Alias:
		w.typeName(t.Obj())
		if args := t.TypeArgs(); args.Len() > 0 {
			w.typeArguments(args)
		}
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
		if t.TypeParams().Len() > 0 {
			w.verbatim(t)
			return
		}
		w.text.WriteString("func")
		w.signature(t)
	default:
		// A struct, an interface, a type parameter or anything go/types adds.
		w.verbatim(t)
	}
}

// verbatim writes t as TypeString does and records no mention.
func (w *typeWriter) verbatim(t types.Type) {
	w.text.WriteString(types.TypeString(t, w.qualifier))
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
	w.names = append(w.names, schema1.TypeName{Identifier: Identifier(w.fset, obj), Start: start, End: w.text.Len()})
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
