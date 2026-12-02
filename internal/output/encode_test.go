package output_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/typelate/muxt/internal/output"
)

// TestEncode states that --format json writes a result as encoding/json did
// before muxt moved to encoding/json/v2: indented with tabs, map members sorted
// by key on every run, <, >, & and U+2028 escaped, and a newline at the end.
func TestEncode(t *testing.T) {
	type result struct {
		Counts map[string]int `json:"counts"`
		Source string         `json:"source"`
	}
	counts := make(map[string]int)
	for i := range 16 {
		counts[fmt.Sprintf("pkg%02d", 15-i)] = i
	}

	var want strings.Builder
	want.WriteString("{\n\t\"counts\": {\n")
	for i := range 16 {
		separator := ","
		if i == 15 {
			separator = ""
		}
		fmt.Fprintf(&want, "\t\t\"pkg%02d\": %d%s\n", i, 15-i, separator)
	}
	want.WriteString("\t},\n\t\"source\": \"\\u003cp\\u003e{{.A}} \\u0026 {{.B}}\\u003c/p\\u003e\\u2028\"\n}\n")

	// Map iteration order changes run to run, so one lucky ordering must not
	// pass.
	for range 20 {
		got, err := output.Encode(result{Counts: counts, Source: "<p>{{.A}} & {{.B}}</p> "})
		if err != nil {
			t.Fatalf("Encode() error: %v", err)
		}
		if string(got) != want.String() {
			t.Fatalf("Encode() =\n%s\nwant\n%s", got, want.String())
		}
	}
}
