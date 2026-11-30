package format_test

import (
	"bytes"
	htmltemplate "html/template"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/typelate/htt"
	"github.com/typelate/htt/lex"

	analysis "github.com/typelate/muxt/internal/analysis/html"
	"github.com/typelate/muxt/internal/template/format"
	"github.com/typelate/muxt/internal/template/format/internal/rendering"
)

func parse(t *testing.T, input string) htt.Node {
	t.Helper()
	tree, err := htt.ParseTree("test", "test", input, nil, lex.NewOptions())
	require.NoError(t, err)
	return tree.Root
}

func TestCustomDelimiters(t *testing.T) {
	for _, tt := range []struct {
		name  string
		input string
		want  string
		left  string
		right string
	}{
		{
			name:  "custom delimiters action",
			input: "<p><% .Name %></p>",
			left:  "<%",
			right: "%>",
			want:  "<p><%.Name%></p>",
		},
		{
			name:  "custom delimiters branch",
			input: "<% if .Show %>\n<p>yes</p>\n  <% end %>",
			left:  "<%",
			right: "%>",
			want:  "<%if .Show%>\n\t<p>yes</p>\n<%end%>",
		},
		{
			name:  "custom delimiters define",
			input: "<% define \"foo\" %>\n  <p>hi</p>\n<% end %>",
			left:  "<%",
			right: "%>",
			want:  "<%define \"foo\"%>\n<p>hi</p>\n<%end%>",
		},
		{
			name:  "custom delimiters template call",
			input: `<td><% template "comp" .X %></td>`,
			left:  "<%",
			right: "%>",
			want:  "<td><%template \"comp\" .X%></td>",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tree, err := htt.ParseTree("test", "test", tt.input, nil, lex.Options{
				EmitComment: true,
				ParseHTML:   true,
				LeftDelim:   tt.left,
				RightDelim:  tt.right,
				BreakOK:     true,
				ContinueOK:  true,
			})
			require.NoError(t, err)
			got := format.Node(tree.Root, format.Delimiters(tt.left, tt.right))
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestIdempotency(t *testing.T) {
	inputs := []string{
		"<div><p>hello</p></div>",
		`<div class="foo" id="bar"><p>text</p></div>`,
		`{{if .A}}<p>a</p>{{else}}<p>b</p>{{end}}`,
		`{{range .Items}}<li>{{.}}</li>{{end}}`,
		`{{define "foo"}}<p>content</p>{{end}}`,
		"<!DOCTYPE html><html><body><p>hi</p></body></html>",
		"<pre>  preserved  </pre>",
		"<script>var x = 1;</script>",
		`{{if .A -}}<p>a</p>{{end}}`,
		`{{range .Items -}}<li>{{.}}</li>{{end}}`,
		`{{define "foo" -}}<p>content</p>{{end}}`,
		`{{if .A -}}<p>a</p>{{else -}}<p>b</p>{{end}}`,
		"<div>\n\t<p>first</p>\n\n\t<p>second</p>\n</div>",
		"<pre>  line one\n\n  line two  </pre>",
		// Template calls
		`<td>{{template "comp" .X}}</td>`,
		`<th>1 Year<br>{{template "note" ""}}</th>`,
		// Branch bodies on one line
		`{{if .Show}}<p>yes</p>{{end}}`,
		`{{with .X}}<p>{{.Value}}</p>{{else}}<p>fallback</p>{{end}}`,
		`{{if .A}}<p>a</p>{{else if .B}}<p>b</p>{{else}}<p>c</p>{{end}}`,
		// Spacing between elements
		`<p><span>a</span> <span>b</span></p>`,
		// Trim markers
		`{{- if .Label -}}{{.Label}}{{- else -}}Entity[{{.ID}}]{{- end -}}`,
		// Spaces between adjacent actions
		`<p>&copy; {{.Year}} {{.Title}}</p>`,
		// Prose with elements
		`<p>Visit <a href="#">link</a> for info.</p>`,
		`<p><strong>Notice:</strong> {{.Message}}</p>`,
		// A define body on one line
		`{{define "comp"}}{{.Value}}{{end}}`,
		// No line width: a long line stays one line.
		`{{define "x"}}<b>a</b>{{end}}` + "\n\n" + `{{define "y"}}<b>b</b>{{end}}`,
		`{{define "x"}}<b>` + strings.Repeat("a", 100) + `</b>{{end}}{{define "y"}}<b>b</b>{{end}}`,
		`<br>{{define "x"}}<p>` + strings.Repeat("a", 44) + `</p>{{end}}<br>`,
		// Adjacent defines with no run between them (found by fuzzing
		// against the earlier layout engine).
		`{{define "a"}}{{end}}{{define "b"}}{{end}}<p></p>0`,
		// A define body ending in an unclosed element.
		"{{define \"0\"}}\n<A0>{{end}}0",
		// {{else}}{{with}} is not merged into {{else with}}.
		"{{if .}}{{else}}{{with .}}{{end}}{{end}}<A>",
	}
	for _, input := range inputs {
		t.Run(input, func(t *testing.T) {
			root1 := parse(t, input)
			first := format.Node(root1)

			root2 := parse(t, first)
			second := format.Node(root2)

			assert.Equal(t, first, second, "not idempotent")
		})
	}
}

func TestFormattingEdgeCases(t *testing.T) {
	data := map[string]any{
		"Title":   "Hello",
		"Show":    true,
		"A":       true,
		"B":       false,
		"X":       map[string]any{"Value": "inner"},
		"Items":   []map[string]any{{"Name": "alpha", "Active": true}},
		"Name":    "World",
		"Value":   "42",
		"Active":  true,
		"Done":    false,
		"URL":     "https://example.com",
		"Label":   "click",
		"Class":   "main",
		"ID":      7,
		"Year":    2026,
		"Message": "hello",
	}

	tests := []struct {
		name  string
		input string
	}{
		// --- Inline text flow around elements ---
		{name: "text before inline element", input: `<p>Hello <em>world</em></p>`},
		{name: "text after inline element", input: `<p><em>Hello</em> world</p>`},
		{name: "text surrounding inline element", input: `<p>Visit <a href="#">here</a> now.</p>`},
		{name: "punctuation after inline element", input: `<p>See <a href="#">this</a>.</p>`},
		{name: "comma after inline element", input: `<p>Read <a href="#">more</a>, then continue.</p>`},
		{name: "multiple inline elements with text", input: `<p><em>Hello</em> and <strong>world</strong>!</p>`},
		{name: "nested inline elements", input: `<p><strong><em>bold italic</em></strong> text</p>`},

		// --- Adjacent actions ---
		{name: "adjacent actions no space", input: `<p>{{.Name}}{{.Value}}</p>`},
		{name: "adjacent actions with space", input: `<p>{{.Name}} {{.Value}}</p>`},
		{name: "action after text", input: `<p>Hello {{.Name}}</p>`},
		{name: "action before text", input: `<p>{{.Name}} is here</p>`},
		{name: "action between text", input: `<p>Hello {{.Name}} world</p>`},
		{name: "multiple actions with spaces", input: `<p>{{.Name}} {{.Value}} {{.Title}}</p>`},

		// --- Void elements ---
		{name: "br in text", input: `<p>Line 1<br>Line 2</p>`},
		{name: "adjacent br", input: `<p><br><br></p>`},
		{name: "br between text", input: `<p>before<br>after</p>`},
		{name: "img in text", input: `<p>See <img src="x.png" alt="pic"> here</p>`},
		{name: "adjacent void and inline", input: `<p><br><span>text</span></p>`},

		// --- Mixed content ---
		{name: "inline element then action", input: `<p><strong>Label:</strong> {{.Value}}</p>`},
		{name: "action then inline element", input: `<p>{{.Title}} <em>emphasized</em></p>`},
		{name: "text action element mixed", input: `<p>Copyright {{.Year}} <a href="#">{{.Name}}</a></p>`},

		// --- Block elements with inline children ---
		{name: "div with inline children", input: `<div><span>a</span> <span>b</span> <span>c</span></div>`},
		{name: "li with inline content", input: `<li><a href="#">{{.Name}}</a></li>`},
		{name: "td with mixed content", input: `<td>{{.Name}} ({{.Value}})</td>`},

		// --- Misnested formatting elements ---
		{name: "li held open past formatting end tag", input: `<b><li>0</b><b><li></li> </b>`},
		{name: "li held open inside a block", input: `<div><b><li>0</b><b><li></li> </b></div>`},
		{name: "li held open under a span", input: `<b><span><li>0</b><b><li></li> </b>`},
		{name: "li held open after its span closes", input: `<b><span><li>0</span></b><b><li></li> </b>`},
		{name: "ul held open under a span", input: `<em><span><ul><li>0</em><em><li></li> </em>`},
		{name: "unread li closed by a later li", input: `<li/x><b>0<li></li> </b>`},
		{name: "unread li in a ul", input: `<ul><li/x><b>0</b></ul><div><p>b</p></div>`},
		{name: "pre closes its p", input: `<p><pre></p>  0`},
		{name: "div closes its p", input: `<p><div></p>  0`},
		{name: "ul closes its p", input: `<p>a<ul><li>b</li></ul></p>  <b>0</b>`},
		{name: "div end tag pops pre", input: `<div><pre></span>  0</div>`},
		{name: "pre past an if end", input: `{{if .Show}}<pre>{{end}}  0`},
		{name: "pre past an if end in a div", input: `<div>{{if .Show}}<pre>{{end}}  0</div>`},
		{name: "pre past an if end in a section", input: `<section><div>{{if .Show}}<pre>{{end}}  0</div></section>`},
		{name: "closed pre in an if", input: `{{if .Show}}<pre> x </pre>{{end}}  <p> y </p>`},
		{name: "pre after a closed p", input: `<p>a</p>  <pre> x </pre>`},
		{name: "unread li closes its p", input: `<p><li/x>0</p><b>0<li></li> </b>`},
		{name: "unread dt closes its dd", input: `<dd><dt/x>0</dd><b>0<dt></dt> </b>`},

		// --- Markup html/template writes as text ---
		{name: "bogus comment after block", input: `<div></div><!x>0`},
		{name: "processing instruction after block", input: `<div></div><?x>0`},
		{name: "bogus comment before if", input: `<div></div><!x>{{if .Show}}0{{end}}`},

		// --- Whitespace normalization (browser-equivalent, standard formatter behavior) ---
		{name: "multiple spaces between words", input: `<p>Hello     world</p>`},
		{name: "newline between inline elements", input: "<p><span>a</span>\n<span>b</span></p>"},
		{name: "tab between inline elements", input: "<p><span>a</span>\t<span>b</span></p>"},
		{name: "space before closing tag", input: `<p>text </p>`},
		{name: "space after opening tag", input: `<p> text</p>`},

		// --- Long inline content (should NOT wrap prose) ---
		{name: "long paragraph with link", input: `<p>This is a sentence with <a href="#">a link</a> embedded in it that might be long enough to matter.</p>`},

		// --- Empty and minimal ---
		{name: "empty paragraph", input: `<p></p>`},
		{name: "whitespace only paragraph", input: `<p>   </p>`},
		{name: "single space paragraph", input: `<p> </p>`},
		{name: "empty inline element", input: `<p><span></span></p>`},

		// --- Control flow with inline content ---
		{name: "if with inline text", input: `<p>{{if .Show}}visible{{end}} always</p>`},
		{name: "if-else inline", input: `<p>{{if .Show}}yes{{else}}no{{end}} text</p>`},
		{name: "range producing inline", input: `<span>{{range .Items}}{{.Name}} {{end}}</span>`},

		// --- Prose content that exceeds line width ---
		{name: "medium paragraph", input: `<p>This is a medium length paragraph with some text.</p>`},
		{name: "paragraph with emphasis", input: `<p>This is a paragraph with <em>emphasized words</em> inside it.</p>`},
		{name: "paragraph just over 80 chars", input: `<p>This paragraph is written to be just slightly over eighty characters in total width.</p>`},

		// --- Indentation introduced in text content ---
		{name: "heading with text", input: `<h1>Page Title</h1>`},
		{name: "heading with action", input: `<h1>{{.Title}}</h1>`},
		{name: "li with text and action", input: `<li>Item: {{.Name}}</li>`},
		{name: "dd with prose", input: `<dd>A description of the term that is relatively short.</dd>`},

		// --- Source formatting variations (whitespace normalization expected) ---
		{name: "already indented paragraph", input: "<p>\n\tSome text\n</p>"},
		{name: "already indented with inline", input: "<p>\n\t<strong>Bold</strong> text\n</p>"},

		// --- Define semantic preservation ---
		{name: "inline define stays inline", input: `{{define "comp"}}{{.Value}}{{end}}`},
		{name: "block define stays block", input: `{{define "header"}}<header><h1>{{.Title}}</h1></header>{{end}}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Parse and format
			root1 := parse(t, tt.input)
			formatted := format.Node(root1)

			// Idempotency check
			root2 := parse(t, formatted)
			second := format.Node(root2)
			assert.Equal(t, formatted, second, "not idempotent\nformatted: %q\nsecond:    %q", formatted, second)

			// Render input template
			inputTmpl, err := htmltemplate.New("test").Parse(tt.input)
			require.NoError(t, err, "input is not valid html/template")
			var inputBuf bytes.Buffer
			require.NoError(t, inputTmpl.Execute(&inputBuf, data))

			// Render formatted template
			fmtTmpl, err := htmltemplate.New("test").Parse(formatted)
			require.NoError(t, err, "formatted output is not valid html/template: %s", formatted)
			var fmtBuf bytes.Buffer
			require.NoError(t, fmtTmpl.Execute(&fmtBuf, data))

			inputHTML := inputBuf.String()
			fmtHTML := fmtBuf.String()

			// Log for inspection
			if formatted != tt.input {
				t.Logf("input:     %s", tt.input)
				t.Logf("formatted: %s", formatted)
				t.Logf("rendered input:  %s", inputHTML)
				t.Logf("rendered fmt:    %s", fmtHTML)
			}

			// The rendered page must match. Formatting may add or normalize
			// whitespace the browser collapses, so the check is the oracle's,
			// not byte equality.
			diff, err := rendering.Diff(inputHTML, fmtHTML, rendering.Body, nil)
			require.NoError(t, err)
			assert.Empty(t, diff, "rendered output changed!\nformatted template: %s", formatted)
		})
	}
}

func TestDefineSemanticPreservation(t *testing.T) {
	// Formatting a define must not change the rendered output of callers.
	// The bug: defineNode adds a leading newline+tab and a trailing newline
	// around the body, turning <wrap>inner</wrap> into <wrap>\n\tinner\n</wrap>
	// when the define is invoked.
	tests := []struct {
		name string
		src  string
	}{
		{
			name: "inline action body",
			src:  `{{define "comp"}}{{.Value}}{{end}}` + "\n" + `<td>{{template "comp" .X}}</td>`,
		},
		{
			name: "block element body",
			src:  `{{define "wrap"}}<p>{{.Value}}</p>{{end}}` + "\n" + `<div>{{template "wrap" .X}}</div>`,
		},
		{
			name: "nested block elements",
			src:  `{{define "card"}}<header><h1>{{.Value}}</h1></header>{{end}}` + "\n" + `<div>{{template "card" .X}}</div>`,
		},
		{
			// V4: the body's edges are collapse-only, so the source line
			// breaks render as spaces next to the inline caller's text and
			// no trim marker may remove them.
			name: "inline body called inline",
			src:  "{{define \"x\"}}\n<span>{{.Value}}</span>\n{{end}}<p>x{{template \"x\" .X}}y</p>",
		},
		{
			// The edge spaces render next to the caller's text; block
			// layout would need markers that remove them, so the body
			// stays inline.
			name: "spaced edges called inline",
			src:  `{{define "x"}} <span>a</span><div>{{.Value}}</div><span>c</span> {{end}}<p>x{{template "x" .X}}y</p>`,
		},
	}

	data := map[string]any{"X": map[string]any{"Value": "inner"}}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := parse(t, tt.src)
			formatted := format.Node(root)

			inputTmpl, err := htmltemplate.New("test").Parse(tt.src)
			require.NoError(t, err, "input is not valid html/template")
			var inputBuf bytes.Buffer
			require.NoError(t, inputTmpl.Execute(&inputBuf, data), "input template execution failed")

			fmtTmpl, err := htmltemplate.New("test").Parse(formatted)
			require.NoError(t, err, "formatted output is not valid html/template: %s", formatted)
			var fmtBuf bytes.Buffer
			require.NoError(t, fmtTmpl.Execute(&fmtBuf, data), "formatted template execution failed")

			diff, err := rendering.Diff(inputBuf.String(), fmtBuf.String(), rendering.Body, nil)
			require.NoError(t, err)
			assert.Empty(t, diff,
				"rendered page changed after formatting\ninput template:     %s\nformatted template: %s",
				tt.src, formatted)
		})
	}
}

func TestAttributesAndLineEndings(t *testing.T) {
	for _, tt := range []struct {
		name, input, want string
	}{
		{
			name:  "attributes on one line stay on one line",
			input: `<div class="a" id="b" data-x="1" data-y="2">x</div>`,
			want:  `<div class="a" id="b" data-x="1" data-y="2">x</div>`,
		},
		{
			name:  "one long attribute is not wrapped",
			input: `<a href="https://example.com/` + strings.Repeat("a", 92) + `">x</a>`,
			want:  `<a href="https://example.com/` + strings.Repeat("a", 92) + `">x</a>`,
		},
		{
			name:  "continuation lines take one tab past the tag",
			input: "<input type=\"text\"\n    name=\"x\"\nrequired>",
			want:  "<input type=\"text\"\n\tname=\"x\"\n\trequired>",
		},
		{
			name:  "continuation lines keep alignment spaces after tabs",
			input: "<input type=\"text\"\n\t\t    name=\"x\"\nrequired>",
			want:  "<input type=\"text\"\n\t    name=\"x\"\n\trequired>",
		},
		{
			name:  "attribute list re-indented one tab deeper than its tag",
			input: "<div>\n<p>\n<input type=\"text\"\n      name=\"x\"\n  required>\n</p>\n</div>",
			want:  "<div>\n\t<p>\n\t\t<input type=\"text\"\n\t\t\tname=\"x\"\n\t\t\trequired>\n\t</p>\n</div>",
		},
		{
			name:  "closing bracket on its own line stays there",
			input: "<input\n  type=\"text\"\n  name=\"x\"\n>",
			want:  "<input\n\ttype=\"text\"\n\tname=\"x\"\n>",
		},
		{
			name:  "spaces between attributes as written",
			input: `<div  class="a"   id="b"  >x</div>`,
			want:  `<div  class="a"   id="b"  >x</div>`,
		},
		{
			name:  "attribute value with a line break keeps its lines",
			input: "<div title=\"one\n  two\n\tthree\" id=\"x\">y</div>",
			want:  "<div title=\"one\n  two\n\tthree\" id=\"x\">y</div>",
		},
		{
			name:  "attribute values keep their source quoting",
			input: `<div a='x' b=y c="z" d={{.X}} e='{{.Y}}'>w</div>`,
			want:  `<div a='x' b=y c="z" d={{.X}} e='{{.Y}}'>w</div>`,
		},
		{
			name:  "attributes joined without a space stay joined",
			input: `<div a="x"b="y" {{.X}}{{.Y}}=1>w</div>`,
			want:  `<div a="x"b="y" {{.X}}{{.Y}}=1>w</div>`,
		},
		{
			name:  "unquoted value that runs into an action",
			input: `<A 0={ {{0}}0>`,
			want:  `<A 0={ {{0}}0>`,
		},
		{
			name:  "control flow in an open tag is written from source",
			input: `<A {{if0}}{{end}}0><A>`,
			want:  `<A {{if0}}{{end}}0><A>`,
		},
		{
			name:  "branch attributes are written from source",
			input: `<div  {{if .A}}class="a"{{else}}  id="b"{{end}}   data-x>w</div>`,
			want:  `<div  {{if .A}}class="a"{{else}}  id="b"{{end}}   data-x>w</div>`,
		},
		{
			name:  "comment action in an open tag",
			input: `<a {{/* c */}} b>x</a>`,
			want:  `<a {{/* c */}} b>x</a>`,
		},
		{
			name:  "self-closing slash kept on a non-void element",
			input: `<A0 x />`,
			want:  `<A0 x />`,
		},
		{
			name:  "CRLF becomes LF",
			input: "<div>\r\n<p>a</p>\r\n</div>\r\n<pre>\r\nx\r\n</pre>\r\n",
			want:  "<div>\n\t<p>a</p>\n</div>\n<pre>\nx\n</pre>\n",
		},
		{
			name:  "CRLF in a broken attribute list",
			input: "<input type=\"text\"\r\n  name=\"x\">\r\n",
			want:  "<input type=\"text\"\n\tname=\"x\">\n",
		},
		{
			name:  "final blank lines collapse to one",
			input: "<p>a</p>\n\n\n",
			want:  "<p>a</p>\n\n",
		},
		{
			name:  "final run kept: none",
			input: "<p>a</p>",
			want:  "<p>a</p>",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := format.Source("t.gohtml", tt.input)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got, "Source(%q)", tt.input)
			again, err := format.Source("t.gohtml", got)
			require.NoError(t, err)
			assert.Equal(t, got, again, "not idempotent")
		})
	}
}

// TestNodeCarriageReturn checks that Node, whose tree's positions refer
// to the source as parsed, leaves a node holding a carriage return as
// written: only Source normalizes line endings, before parsing.
func TestNodeCarriageReturn(t *testing.T) {
	for _, input := range []string{
		"<div>\r\n<p>a</p>\r\n</div>",
		"<div style=\"white-space:pre-line\">a\r \nb</div>",
	} {
		if got := format.Node(parse(t, input)); got != input {
			t.Errorf("Node(%q) = %q, want it as written", input, got)
		}
	}
}

// TestCSSEntryPoints documents where author CSS comes from: Node and
// Source read only the CSS that Styles names and the template's own
// <style> elements. Without AuthorCSSKnown, an element with a class or id
// is unknown (decision 1) and its content is left as written, even next
// to a <style> element: that may not be all the CSS (Task 21).
func TestCSSEntryPoints(t *testing.T) {
	const input = "<div class=\"c\">\n<p>a</p>\n</div>"
	t.Run("Node without CSS", func(t *testing.T) {
		assert.Equal(t, input, format.Node(parse(t, input)))
	})
	t.Run("Source with author CSS known", func(t *testing.T) {
		got, err := format.Source("t.gohtml", input, format.Styles(analysis.WhitespaceOptions{AuthorCSSKnown: true}))
		require.NoError(t, err)
		assert.Equal(t, "<div class=\"c\">\n\t<p>a</p>\n</div>", got)
	})
	t.Run("Source with a style element", func(t *testing.T) {
		got, err := format.Source("t.gohtml", "<style>.d{}</style>"+input)
		require.NoError(t, err)
		assert.Equal(t, "<style>.d{}</style>"+input, got)
	})
}

// TestStartTagOverLinesOfAnElementLeftAsWritten states that an element the
// formatter leaves as written, because its white-space is unknown (a
// class, with author CSS unknown) or preserved (pre), stays whole only
// when its content spans lines. A line break between its attributes is
// inside the tag, where white-space is never rendered: the tag's lines are
// re-indented, and an element of unknown white-space no longer keeps its
// list of siblings as written.
func TestStartTagOverLinesOfAnElementLeftAsWritten(t *testing.T) {
	for _, tt := range []struct {
		name, input, want string
		// known is whether the author CSS is known: with it an element with
		// a class is sure, and only one that preserves white-space, as pre
		// does, is left as written.
		known bool
	}{
		{
			name:  "pre with its start tag over two lines keeps its content",
			known: true,
			input: "<div>\n      <p>hi</p>\n<pre class=\"x\"\n   id=\"y\">a  b</pre>\n</div>",
			want:  "<div>\n\t<p>hi</p>\n\t<pre class=\"x\"\n\t\tid=\"y\">a  b</pre>\n</div>",
		},
		{
			name:  "pre whose content is over two lines stays as written",
			known: true,
			input: "<div>\n      <p>hi</p>\n<pre class=\"x\"\n   id=\"y\">a\n  b</pre>\n</div>",
			want:  "<div>\n\t<p>hi</p>\n<pre class=\"x\"\n   id=\"y\">a\n  b</pre>\n</div>",
		},
		{
			name:  "start tag over two lines",
			input: "<div>\n      <p>hi</p>\n<a class=\"select\"\n   href=\"/x\">x</a>\n</div>",
			want:  "<div>\n\t<p>hi</p>\n\t<a class=\"select\"\n\t\thref=\"/x\">x</a>\n</div>",
		},
		{
			name:  "void element's start tag over two lines",
			input: "<div>\n      <p>hi</p>\n<img class=\"select\"\n   src=\"/x\">\n</div>",
			want:  "<div>\n\t<p>hi</p>\n\t<img class=\"select\"\n\t\tsrc=\"/x\">\n</div>",
		},
		{
			name:  "start tag over two lines beside the list",
			input: "<div>\n      <p>hi</p>\n</div>\n<a id=\"select\"\n   href=\"/x\">x</a>",
			want:  "<div>\n\t<p>hi</p>\n</div>\n<a id=\"select\"\n\thref=\"/x\">x</a>",
		},
		{
			name:  "content over two lines stays as written, and its list with it",
			input: "<div>\n      <p>hi</p>\n<a class=\"select\">x\ny</a>\n</div>",
			want:  "<div>\n      <p>hi</p>\n<a class=\"select\">x\ny</a>\n</div>",
		},
		{
			name:  "start tag and content over lines stay as written",
			input: "<div>\n      <p>hi</p>\n<a class=\"select\"\n   href=\"/x\">x\ny</a>\n</div>",
			want:  "<div>\n      <p>hi</p>\n<a class=\"select\"\n   href=\"/x\">x\ny</a>\n</div>",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := format.Source("t.gohtml", tt.input, format.Styles(analysis.WhitespaceOptions{AuthorCSSKnown: tt.known}))
			require.NoError(t, err)
			assert.Equal(t, tt.want, got, "Source(%q)", tt.input)
		})
	}
}

// TestUnparsedMarkup checks markup the template parser reads as text but
// the browser reads as a tag. When it changes how the rest of the file
// tokenizes (a raw text start tag with a < in an attribute name, a bogus
// comment), or a self-closed element that is not void stands outside SVG
// and MathML, the file is left as written; any other unread tag leaves
// only its parent, and the ancestors up to a clean block, as written.
func TestUnparsedMarkup(t *testing.T) {
	for _, tt := range []struct {
		name, input, want string
	}{
		{name: "start tag with < in its attributes", input: "<teXtAreA </teXtAreA><A  >0", want: "<teXtAreA </teXtAreA><A  >0"},
		{name: "bogus end tag", input: "<div>a</ b>  <p>  c</p></div>", want: "<div>a</ b>  <p>  c</p></div>"},
		{name: "comment action first", input: "{{/* c */}}<div>a</ b>  <p>  c</p></div>", want: "{{/* c */}}<div>a</ b>  <p>  c</p></div>"},
		{name: "unmatched end tag makes its parent unsure", input: "<div><p>a</p></b></div><div>\n<p>b</p>\n</div>", want: "<div><p>a</p></b></div><div>\n\t<p>b</p>\n</div>"},
		{name: "unread start tag keeps its parent as written, and its list with it", input: "<ul>\n<span{{.A}}>x</span>\n</ul><div>\n<p>b</p>\n</div>", want: "<ul>\n<span{{.A}}>x</span>\n</ul><div>\n<p>b</p>\n</div>"},
		{name: "unread special start tag keeps its parent as written, and its list with it", input: "<ul>\n<li{{.A}}>x</li>\n</ul><div>\n<p>b</p>\n</div>", want: "<ul>\n<li{{.A}}>x</li>\n</ul><div>\n<p>b</p>\n</div>"},
		{name: "unread start tag on a line of its own: what follows reindents", input: "<main>\n<ul>\n<span{{.A}}>x</span>\n</ul>\n</main>\n<div>\n<p>b</p>\n</div>", want: "<main>\n<ul>\n<span{{.A}}>x</span>\n</ul>\n</main>\n<div>\n\t<p>b</p>\n</div>"},
		{name: "less-than in prose is text", input: "<div>\na < b\n<p>c</p>\n</div>", want: "<div>\n\ta < b\n\t<p>c</p>\n</div>"},
		{name: "unread a start tag is reopened", input: "<div><a/x></div><div><p>0</p>0</div>", want: "<div><a/x></div><div><p>0</p>0</div>"},
		{name: "bogus comment body is live markup", input: "<!<style>  </style><a>", want: "<!<style>  </style><a>"},
		{name: "processing instruction body is live markup", input: "<?<pre>  a</pre>?><div><p>b</p></div>", want: "<?<pre>  a</pre>?><div><p>b</p></div>"},
		{name: "pre closing a p keeps the file as written", input: "<p><pre></p>  0", want: "<p><pre></p>  0"},
		{name: "pre closing a p keeps its parent as written", input: "<div><p><pre></p>  0</div>\n<div>\n<p>b</p>\n</div>", want: "<div><p><pre></p>  0</div>\n<div>\n\t<p>b</p>\n</div>"},
		{name: "stray span end tag leaves pre open", input: "<span><pre></span>  0", want: "<span><pre></span>  0"},
		{name: "formatting end tag leaves pre open", input: "<b><pre></b>  0", want: "<b><pre></b>  0"},
		{name: "p end tag behind a button leaves pre open", input: "<p><button><pre></p>  0</button>", want: "<p><button><pre></p>  0</button>"},
		{name: "p end tag behind an object leaves pre open", input: "<p><object><pre></p>  0</object>", want: "<p><object><pre></p>  0</object>"},
		{name: "stray end tag in a span keeps its parent as written", input: "<div><span><pre></span>  0</div>\n<div>\n<p>b</p>\n</div>", want: "<div><span><pre></span>  0</div>\n<div>\n\t<p>b</p>\n</div>"},
		{name: "if end leaves pre open", input: "{{if .Show}}<pre>{{end}}  0", want: "{{if .Show}}<pre>{{end}}  0"},
		{name: "if end leaves pre open in a div", input: "<div>{{if .Show}}<pre>{{end}}  0</div>", want: "<div>{{if .Show}}<pre>{{end}}  0</div>"},
		{name: "if end leaves pre open in a nested div", input: "<section>\n<div>{{if .Show}}<pre>{{end}}  0</div>\n</section>", want: "<section>\n\t<div>{{if .Show}}<pre>{{end}}  0</div>\n</section>"},
		{name: "closed pre in an if still formats", input: "{{if .Show}}\n<pre> x </pre>\n{{end}}\n  <p> y </p>", want: "{{if .Show}}\n\t<pre> x </pre>\n{{end}}\n<p> y </p>"},
		{name: "pre after a closed p still formats", input: "<p>a</p>\n  <pre> x </pre>", want: "<p>a</p>\n<pre> x </pre>"},
		{name: "abruptly closed comment", input: "<a>0<!-->-->0", want: "<a>0<!-->-->0"},
		{name: "abruptly closed comment with a dash", input: "<a>0<!--->-->0", want: "<a>0<!--->-->0"},
		{name: "comment with --!> before its --> still formats", input: "<div>\n<!-- a --!> b -->\n<p>c</p>\n</div>", want: "<div>\n\t<!-- a --!> b -->\n\t<p>c</p>\n</div>"},
		{name: "empty comment still formats", input: "<div>\n<!---->\n<p>c</p>\n</div>", want: "<div>\n\t<!---->\n\t<p>c</p>\n</div>"},
		{name: "comment with inner dashes still formats", input: "<div>\n<!-- a -- b -->\n<p>c</p>\n</div>", want: "<div>\n\t<!-- a -- b -->\n\t<p>c</p>\n</div>"},
		{name: "unread pre before an if", input: "<pre/x>{{if .}}<a>\n{{end}}", want: "<pre/x>{{if .}}<a>\n{{end}}"},
		{name: "unread textarea", input: "<textarea/x>  0", want: "<textarea/x>  0"},
		{name: "unread pre in a div", input: "<div><pre/x>  0</div>  <p> y </p>", want: "<div><pre/x>  0</div>  <p> y </p>"},
		{name: "unread pre past a formatting end tag", input: "<b><pre/x></b>  0", want: "<b><pre/x></b>  0"},
		{name: "unread pre then a pre", input: "<pre/x><pre>  0", want: "<pre/x><pre>  0"},
		{name: "unread pre closed by an end tag read as text", input: "<pre/x>  0</pre>  <p> y </p>", want: "<pre/x>  0</pre>  <p> y </p>"},
		{name: "unread span that author CSS preformats", input: "<style>span{white-space:pre}</style><span/x>{{if .}}<a>\n{{end}}", want: "<style>span{white-space:pre}</style><span/x>{{if .}}<a>\n{{end}}"},
		{name: "brace before end keeps a space", input: "<div>\n{{if .}}a{ {{end}}\n<p></p>\n</div>", want: "<div>\n\t{{if .}}a{ {{end}}\n\t<p></p>\n</div>"},
		{name: "brace before a trimmed end", input: "<div>\n{{if .}}a{ {{- end}}\n<p></p>\n</div>", want: "<div>\n\t{{if .}}a{ {{- end}}\n\t<p></p>\n</div>"},
		{name: "brace before a comment action", input: "<div>\n{{if .}}a{ {{/* c */}}{{end}}\n<p></p>\n</div>", want: "<div>\n\t{{if .}}a{ {{/* c */}}{{end}}\n\t<p></p>\n</div>"},
		{name: "brace before else keeps a space", input: "<div>\n{{if .}}a{ {{else}}b{{end}}\n<p></p>\n</div>", want: "<div>\n\t{{if .}}a{ {{else}}b{{end}}\n\t<p></p>\n</div>"},
		{name: "brace after an action joins it: the action ends at the first }}", input: "<div>\n<p></p>\n{{if .}} }a{{end}}\n</div>", want: "<div>\n\t<p></p>\n\t{{if .}} }a{{end}}\n</div>"},
		{name: "tags in script are raw text", input: "<script>a <b</script><div>\n<p>c</p>\n</div>", want: "<script>a <b</script><div>\n\t<p>c</p>\n</div>"},
		{name: "self-closed pre holds what follows", input: "<pre/> 00", want: "<pre/> 00"},
		{name: "self-closed span holds what follows", input: "<div><span/>  a</div><div><p>b</p></div>", want: "<div><span/>  a</div><div><p>b</p></div>"},
		{name: "self-closed in a define body", input: "{{define \"x\"}}<path/>\n  a{{end}}\n<div>\n<p>b</p>\n</div>", want: "{{define \"x\"}}<path/>\n  a{{end}}\n<div>\n\t<p>b</p>\n</div>"},
		{name: "self-closed in a define keeps only that define", input: "{{define \"icon\"}}<path d=\"M0\"/>\n  a{{end}}\n{{define \"page\"}}\n<div>\n<p>b</p>\n</div>\n{{end}}", want: "{{define \"icon\"}}<path d=\"M0\"/>\n  a{{end}}\n{{define \"page\"}}\n<div>\n\t<p>b</p>\n</div>\n{{end}}"},
		{name: "self-closed in a define called in the file", input: "{{define \"icon\"}}<path/>{{end}}<div>{{template \"icon\"}}  a  b</div>", want: "{{define \"icon\"}}<path/>{{end}}<div>{{template \"icon\"}}  a  b</div>"},
		{name: "self-closed pre breaks out of svg", input: "<svg><pre/>  a  b</svg>", want: "<svg><pre/>  a  b</svg>"},
		{name: "self-closed pre breaks out of svg in a div", input: "<div><svg><pre/>  a  b</svg></div>", want: "<div><svg><pre/>  a  b</svg></div>"},
		{name: "self-closed path after a breakout tag in svg", input: "<svg><b></b><path/>  a  b</svg>", want: "<svg><b></b><path/>  a  b</svg>"},
		{name: "self-closed pre breaks out of svg across lines", input: "<svg><pre/>\n\n  a  b\n</svg>", want: "<svg><pre/>\n\n  a  b\n</svg>"},
		{name: "self-closed in foreignObject", input: "<svg><foreignObject><div/>  a</foreignObject></svg><div><p>b</p></div>", want: "<svg><foreignObject><div/>  a</foreignObject></svg><div><p>b</p></div>"},
		{name: "self-closed in svg closes", input: "<svg><path/></svg>\n<div>\n<p>b</p>\n</div>", want: "<svg><path/></svg>\n<div>\n\t<p>b</p>\n</div>"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := format.Source("t.gohtml", tt.input)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got, "Source(%q)", tt.input)
		})
	}
}
