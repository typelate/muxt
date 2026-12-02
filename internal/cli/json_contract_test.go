package cli

import (
	stdjson "encoding/json"
	"encoding/json/v2"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/typelate/muxt/internal/output"
	"github.com/typelate/muxt/output/schema1"
)

// jsonContract states what every command's --format json output promises its
// reader: it decodes into the public type of its command with unknown members
// rejected, by encoding/json/v2 and by encoding/json, and encodes back to the
// same bytes. The commands build and encode schema1's types, so the two cannot
// disagree; this is the test that says so when one does.
//
// It returns the decoded value for a test to read. Every key named "file" or
// "dir" must hold an absolute path.
func jsonContract[T any](t *testing.T, stdout string) T {
	t.Helper()
	var v2 T
	require.NoError(t, json.Unmarshal([]byte(stdout), &v2, json.RejectUnknownMembers(true)), "decoding with encoding/json/v2, unknown members rejected:\n%s", stdout)

	var v1 T
	dec := stdjson.NewDecoder(strings.NewReader(stdout))
	dec.DisallowUnknownFields()
	require.NoError(t, dec.Decode(&v1), "decoding with encoding/json, unknown members refused")

	got, err := output.Encode(&v2)
	require.NoError(t, err, "encoding the decoded value")
	assert.Equal(t, stdout, string(got), "the decoded output encodes back to the same bytes")

	var tree any
	require.NoError(t, stdjson.Unmarshal([]byte(stdout), &tree), "decoding into a tree")
	requireAbsolutePaths(t, "$", tree)
	return v2
}

// requireAbsolutePaths fails for each "file" or "dir" member below node that is
// not an absolute path.
func requireAbsolutePaths(t *testing.T, where string, node any) {
	t.Helper()
	switch node := node.(type) {
	case map[string]any:
		for key, value := range node {
			if path, ok := value.(string); ok && (key == "file" || key == "dir") {
				assert.True(t, filepath.IsAbs(path), "%s.%s = %q, want an absolute path", where, key, path)
			}
			requireAbsolutePaths(t, where+"."+key, value)
		}
	case []any:
		for i, value := range node {
			requireAbsolutePaths(t, where+"["+strconv.Itoa(i)+"]", value)
		}
	}
}

// goldenJSON compares stdout with the golden at testdata/json/name.json after
// the directory of the fixture became $DIR, so a golden holds no machine path.
func goldenJSON(t *testing.T, name, dir, stdout string) {
	t.Helper()
	for _, d := range []string{dir, resolvedDir(t, dir)} {
		stdout = strings.ReplaceAll(stdout, d, "$DIR")
	}
	checkGolden(t, filepath.Join("testdata", "json", name+".json"), stdout)
}

func contractModuleWithAsset(t *testing.T) string {
	t.Helper()
	wd := newTwoPackageModule(t)
	writeTestFile(t, filepath.Join(wd, "a"), "assets.gohtml", `{{define "assets"}}
<script src="https://cdn.example.com/x.js"></script>
{{end}}
`)
	_, _, err := execute(t, wd, "-C", "a", "generate", "--output-routes-func-with-logger-param")
	require.NoError(t, err, "generate")
	return wd
}

func TestJSONContract(t *testing.T) {
	t.Run("explore-module", func(t *testing.T) {
		wd := contractModuleWithAsset(t)

		stdout, _, err := execute(t, wd, "explore-module", "--format", "json")
		require.NoError(t, err, "explore-module --format json")

		got := jsonContract[schema1.Module](t, stdout)
		assert.Equal(t, schema1.Version, got.Schema, "schema")
		require.Len(t, got.Packages, 1, "packages")
		assets := got.Packages[0].ExternalAssets
		require.Len(t, assets, 1, "external assets")
		want := "https://cdn.example.com/x.js"
		assert.Equal(t, want, assets[0].URL, "asset url")
		pos := assets[0].Position
		assert.Equal(t, len(want), pos.EndOffset-pos.Offset, "the asset's position covers its URL")
		assert.Equal(t, pos.Line, pos.EndLine, "the asset ends on its line")
		assert.Equal(t, pos.Column+len(want), pos.EndColumn, "the asset's end column is the byte after it")
		goldenJSON(t, "explore-module", wd, stdout)
	})

	t.Run("explore-module over several entries", func(t *testing.T) {
		if testing.Short() {
			t.Skip("generates with the go command")
		}
		dir := generatedEntryModule(t, map[string]string{".": "Root", "workspace": "Space"}, nil)

		stdout, _, err := execute(t, dir, "explore-module", "--format", "json")
		require.NoError(t, err, "explore-module --format json")

		got := jsonContract[schema1.Module](t, stdout)
		require.Len(t, got.Packages, 2, "packages")
		for _, p := range got.Packages {
			require.NotNil(t, p.Config.Receiver, "%s receiver", p.Path)
			assert.NotEmpty(t, p.Config.Receiver.Name, "%s receiver name", p.Path)
		}
		goldenJSON(t, "explore-module-entries", dir, stdout)
	})
}
