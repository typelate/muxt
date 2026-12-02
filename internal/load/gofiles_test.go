package load_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/typelate/muxt/internal/load"
)

// TestPackageGoFiles states that a package knows the Go files of every package
// of the loaded graph, one it type checked from source and one it read from
// export data alike.
func TestPackageGoFiles(t *testing.T) {
	dir := writeModule(t, map[string]string{
		"main.go":      templatesGo,
		"index.gohtml": `{{define "home"}}Hello{{end}}`,
	})
	_, pl, err := load.Packages(dir)
	require.NoError(t, err)
	pkg, err := load.Package(dir, pl, []string{"templates"})
	require.NoError(t, err)

	assert.Equal(t, []string{filepath.Join(dir, "main.go")}, pkg.GoFiles["scratch"], "the described package")
	context := pkg.GoFiles["context"]
	require.NotEmpty(t, context, "context, which is an export data import")
	assert.True(t, slices.ContainsFunc(context, func(name string) bool {
		_, err := os.Stat(name)
		return filepath.IsAbs(name) && filepath.Base(name) == "context.go" && err == nil
	}), "files of context = %v, want an existing absolute path to context.go", context)
}
