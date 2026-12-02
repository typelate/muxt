package analysis_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/typelate/muxt/command/schema0"
	"github.com/typelate/muxt/internal/analysis"
	"github.com/typelate/muxt/internal/load"
	"github.com/typelate/muxt/internal/load/loadtest"
	"github.com/typelate/muxt/internal/output"
)

const stretchServerGo = `package server

import "io"

func Render(w io.Writer, data any) error {
	return templates.ExecuteTemplate(w, "page", data)
}
`

// TestReferenceStretches states what a reference's position and name_position
// cover, as the bytes of the file they name: the position is the whole
// {{template}} action or ExecuteTemplate call, and name_position the template
// name inside its quotes, wherever the template text was written.
func TestReferenceStretches(t *testing.T) {
	for _, tt := range []struct {
		name     string
		files    map[string]string
		template string
		kind     string
		position string
		nameText string
	}{
		{
			name: "a template action in a template file",
			files: map[string]string{
				"server.go":   stretchServerGo,
				"page.gohtml": "{{define \"page\"}}<ul>{{- template \"item\" . -}}</ul>{{end}}\n{{define \"item\"}}<li></li>{{end}}\n",
			},
			template: "item", kind: "template",
			position: `{{- template "item" . -}}`, nameText: "item",
		},
		{
			name: "a template action in an interpreted Go string with escaped quotes",
			files: map[string]string{
				"server.go": stretchServerGo,
				"templates.go": "package server\n\nimport \"html/template\"\n\n" +
					"var templates = template.Must(template.New(\"\").Parse(\"{{define \\\"page\\\"}}\\n{{template \\\"item\\\" .}}{{end}}{{define \\\"item\\\"}}x{{end}}\"))\n",
			},
			template: "item", kind: "template",
			position: `{{template \"item\" .}}`, nameText: "item",
		},
		{
			name: "a block is its opening clause",
			files: map[string]string{
				"server.go":   stretchServerGo,
				"page.gohtml": "{{define \"page\"}}{{block \"over\" .}}body{{end}}{{end}}\n",
			},
			template: "over", kind: "template",
			position: `{{block "over" .}}`, nameText: "over",
		},
		{
			name: "an ExecuteTemplate call",
			files: map[string]string{
				"server.go":   stretchServerGo,
				"page.gohtml": "{{define \"page\"}}x{{end}}\n",
			},
			template: "page", kind: "execute_template",
			position: `templates.ExecuteTemplate(w, "page", data)`, nameText: "page",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			files := tt.files
			if _, ok := files["templates.go"]; !ok {
				files["templates.go"] = templatesGo
			}
			dir := t.TempDir()
			pl := loadtest.Package(t, dir, "example.com/server", files)
			pkg, err := load.Package(dir, pl, []string{"templates"})
			require.NoError(t, err)
			result, err := analysis.NewTemplateCallers(analysis.TemplateCallersConfiguration{TemplatesVariables: []string{"templates"}}, pkg)
			require.NoError(t, err)
			got := output.TemplateCallers(snapshotMeta(), referenceSets(dir, pkg, result.Variables))

			var ref *schema0.TemplateReference
			for _, templates := range got.Sets[0].Templates {
				if templates.Name != tt.template {
					continue
				}
				for i, r := range templates.References {
					if r.Kind == tt.kind {
						ref = &templates.References[i]
					}
				}
			}
			require.NotNil(t, ref, "a %s reference of %s in %+v", tt.kind, tt.template, got.Sets[0].Templates)

			require.Equal(t, tt.position, fileBytes(t, ref.Position), "the bytes of position")
			require.NotNil(t, ref.NamePosition, "name_position")
			require.Equal(t, tt.nameText, fileBytes(t, *ref.NamePosition), "the bytes of name_position")
		})
	}
}

// fileBytes are the bytes of pos's file from its offset to its end offset.
func fileBytes(t *testing.T, pos schema0.Position) string {
	t.Helper()
	data, err := os.ReadFile(pos.File)
	require.NoError(t, err)
	require.LessOrEqual(t, pos.EndOffset, len(data), "end_offset of %+v", pos)
	require.LessOrEqual(t, pos.Offset, pos.EndOffset, "offset of %+v", pos)
	return string(data[pos.Offset:pos.EndOffset])
}
