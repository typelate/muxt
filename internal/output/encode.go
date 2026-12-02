// Package output turns what the analysis and mutation commands report into the
// public output/schema1 structures and writes them as --format json.
//
// It is the one place a command's result meets its JSON, so the commands and
// the published structures cannot disagree.
package output

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"go/types"
)

// Meta is what every output states about the run that wrote it.
type Meta struct {
	// MuxtVersion is the version of the muxt binary, "(devel)" when it has none.
	MuxtVersion string
}

// Encode writes v as a --format=json result as encoding/json wrote it before
// muxt moved to encoding/json/v2, so a script reading it sees no change: map
// members sorted by key, a nil list or map as null, <, >, &, U+2028 and U+2029
// escaped, and a go/types named type -- which has no exported fields -- as an
// empty object, or null when there is none. encoding/json/v2 refuses to write
// such a type at all. The result ends with a newline.
func Encode(v any) ([]byte, error) {
	buf, err := json.Marshal(v, encoding())
	if err != nil {
		return nil, fmt.Errorf("encoding json: %w", err)
	}
	return append(buf, '\n'), nil
}

// encoding is a function, not a package-level value, so the options are not
// shared state.
func encoding() json.Options {
	return json.JoinOptions(
		jsontext.WithIndent("\t"),
		json.Deterministic(true),
		json.FormatNilSliceAsNull(true),
		json.FormatNilMapAsNull(true),
		jsontext.EscapeForHTML(true),
		jsontext.EscapeForJS(true),
		json.WithMarshalers(json.MarshalToFunc(func(enc *jsontext.Encoder, _ *types.Named) error {
			// Called only for a non-nil pointer; nil is written as null.
			return enc.WriteValue(jsontext.Value("{}"))
		})),
	)
}
