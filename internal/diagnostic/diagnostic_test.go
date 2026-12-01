package diagnostic_test

import (
	"testing"

	"github.com/typelate/muxt/internal/diagnostic"
)

// TestSeverityNote states what a note is: a third severity that is not the
// zero value, and that String writes as it writes an error, so a command
// prints it with no prefix.
func TestSeverityNote(t *testing.T) {
	if diagnostic.Note == diagnostic.Error || diagnostic.Note == diagnostic.Warning {
		t.Errorf("diagnostic.Note = %d, want a value apart from Error (%d) and Warning (%d)", diagnostic.Note, diagnostic.Error, diagnostic.Warning)
	}
	if got := (diagnostic.Diagnostic{}).Severity; got != diagnostic.Error {
		t.Errorf("zero Severity = %d, want Error (%d)", got, diagnostic.Error)
	}
	d := diagnostic.Diagnostic{
		Severity: diagnostic.Note,
		Place:    diagnostic.Place{File: "a.gohtml", Line: 2, Column: 3},
		Message:  "left as written: raw text element",
	}
	const want = "a.gohtml:2:3: left as written: raw text element"
	if got := d.String(); got != want {
		t.Errorf("Diagnostic{Severity: Note}.String() = %q, want %q", got, want)
	}
}

func TestDiagnosticString(t *testing.T) {
	for _, tt := range []struct {
		name string
		d    diagnostic.Diagnostic
		want string
	}{
		{
			name: "file line column message and fix",
			d: diagnostic.Diagnostic{
				Place:   diagnostic.Place{File: "/m/muxt.json", Line: 3, Column: 7},
				Message: "unknown key",
				Fix:     "remove it",
			},
			want: "/m/muxt.json:3:7: unknown key; remove it",
		},
		{
			name: "warning reads as an error does",
			d: diagnostic.Diagnostic{
				Severity: diagnostic.Warning,
				Place:    diagnostic.Place{File: "/m/muxt.json", Line: 3, Column: 7},
				Message:  "unknown key",
				Fix:      "remove it",
			},
			want: "/m/muxt.json:3:7: unknown key; remove it",
		},
		{
			name: "no fix",
			d: diagnostic.Diagnostic{
				Place:   diagnostic.Place{File: "/m/muxt.json", Line: 3, Column: 7},
				Message: "unknown key",
			},
			want: "/m/muxt.json:3:7: unknown key",
		},
		{
			name: "no file",
			d: diagnostic.Diagnostic{
				Place:   diagnostic.Place{Within: "GET /{id}"},
				Message: "no handler",
				Fix:     "define one",
			},
			want: "GET /{id}: no handler; define one",
		},
		{
			name: "no place",
			d: diagnostic.Diagnostic{
				Message: "no handler",
				Fix:     "define one",
			},
			want: "no handler; define one",
		},
		{
			name: "a line in no file",
			d: diagnostic.Diagnostic{
				Place:   diagnostic.Place{Line: 1, Column: 30},
				Message: "html/template escapes this",
			},
			want: "1:30: html/template escapes this",
		},
		{
			name: "no line",
			d: diagnostic.Diagnostic{
				Place:   diagnostic.Place{File: "/m/muxt.json"},
				Message: "unknown key",
				Fix:     "remove it",
			},
			want: "/m/muxt.json: unknown key; remove it",
		},
		{
			name: "within the file",
			d: diagnostic.Diagnostic{
				Place:   diagnostic.Place{File: "/m/muxt.json", Within: `packages["a"][0]`},
				Message: "unknown key",
				Fix:     "remove it",
			},
			want: `/m/muxt.json: packages["a"][0]: unknown key; remove it`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.d.String(); got != tt.want {
				t.Errorf("Diagnostic.String() = %q, want %q", got, tt.want)
			}
		})
	}
}
