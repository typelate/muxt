package format

import "testing"

func TestOpaqueTagReason(t *testing.T) {
	for _, tt := range []struct {
		tag  string
		want Reason
	}{
		{"script", ReasonRawText},
		{"pre", ReasonRawText},
		{"noscript", ReasonRawText},
		{"tspan", ReasonSVGText},
		{"textpath", ReasonSVGText},
		{"mi", ReasonMathMLToken},
		{"annotation-xml", ReasonMathMLToken},
		{"div", ReasonNone},
		{"my-element", ReasonNone},
		{"SCRIPT", ReasonNone}, // the caller lower-cases
	} {
		if got := opaqueTagReason(tt.tag); got != tt.want {
			t.Errorf("opaqueTagReason(%q) = %v, want %v", tt.tag, got, tt.want)
		}
	}
}
