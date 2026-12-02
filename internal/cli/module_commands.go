package cli

import (
	"cmp"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/typelate/muxt/internal/analysis"
	"github.com/typelate/muxt/internal/fakeserver"
	"github.com/typelate/muxt/internal/generate"
	"github.com/typelate/muxt/internal/load"
	"github.com/typelate/muxt/internal/output"
)

// parseModuleHeader reads the arguments recorded in a generated file's
// header into what analysis.NewModule reports about the package. It reports
// false when they do not parse.
func parseModuleHeader(args []string) (analysis.PackageConfig, bool) {
	config, err := headerConfiguration(args)
	if err != nil {
		return analysis.PackageConfig{}, false
	}
	return analysis.PackageConfig{
		RoutesFunction:         cmp.Or(config.RoutesFunction, generate.DefaultRoutesFunctionName),
		ReceiverInterface:      cmp.Or(config.ReceiverInterface, generate.DefaultReceiverInterfaceName),
		ReceiverType:           config.ReceiverType,
		ReceiverPackage:        config.ReceiverPackage,
		TemplateRoutePathsType: cmp.Or(config.TemplateRoutePathsTypeName, generate.DefaultTemplateRoutePathsTypeName),
		OutputHTMX:             config.OutputHTMX,
		OutputDatastar:         config.OutputDatastar,
		Logger:                 config.Logger,
		PathPrefix:             config.PathPrefix,
		Middleware:             config.Middleware,
	}, true
}

func exploreModuleCommand(workingDirectory *string, getEnv func(string) string, version func() (string, bool)) *cobra.Command {
	cmd := &cobra.Command{
		Use:     exploreModuleCommandName,
		Aliases: []string{"explore"},
		Short:   "Explore all muxt packages in the module",
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			if err := checkFormat(cmd); err != nil {
				return err
			}
			result, err := analysis.NewModule(*workingDirectory, parseModuleHeader, entryHook(getEnv))
			if err != nil {
				return err
			}
			asJSON, err := isJSON(cmd)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(cmd, output.Module(metaFor(version), result))
			}
			return writeResult(cmd, cmd.OutOrStdout(), result)
		},
	}

	addVerboseFlagToFlagSet(cmd.Flags(), new(bool)) // accepted for consistency with sibling commands
	cmd.Flags().String("format", "text", "output format (text or json)")

	return cmd
}

func generateFakeServerCommand(workingDirectory *string, getEnv func(string) string) *cobra.Command {
	var outputDir string

	cmd := &cobra.Command{
		Use:   generateFakeServerCommandName + " [package-dir]",
		Short: "Generate a fake server main.go for exploring routes (unstable -- do not depend on the fake interface)",
		Long: `Generate a main.go and internal/fake/receiver.go containing a counterfeiter fake
and an httptest server for interactively exploring routes. The target package
must be a library (not main).

WARNING: The generated fake interface is unstable and should not be relied upon.
This command is intended for exploratory use only.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			// One main.go is written, so one package is served.
			if len(args) > 1 {
				return fmt.Errorf("%s takes one package directory, got %d: %s", generateFakeServerCommandName, len(args), strings.Join(args, " "))
			}
			packageDir := *workingDirectory
			if len(args) == 1 {
				packageDir = absoluteDir(*workingDirectory, args[0])
			}

			mod, err := analysis.NewModule(*workingDirectory, parseModuleHeader, entryHook(getEnv))
			if err != nil {
				return err
			}

			outDir := absoluteDir(*workingDirectory, cmp.Or(outputDir, filepath.Join("cmd", "explore-goland")))
			importPath, err := fakeImportPath(mod, outDir)
			if err != nil {
				return err
			}
			relOut, err := filepath.Rel(*workingDirectory, outDir)
			if err != nil {
				relOut = outDir
			}

			pkg, err := packageInDirectory(mod, packageDir)
			if err != nil {
				return err
			}
			_, pl, err := load.Packages(pkg.Dir)
			if err != nil {
				return err
			}
			files, err := fakeserver.Generate(newFakeServerConfig(pkg, importPath), pl)
			if err != nil {
				return err
			}
			if err := writeFakeServer(outDir, files); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Run: go run ./%s\n", relOut)
			return nil
		},
	}

	addVerboseFlagToFlagSet(cmd.Flags(), new(bool)) // accepted for consistency with sibling commands
	cmd.Flags().StringVarP(&outputDir, "output", "o", "", "output directory (default: ./cmd/explore-goland)")

	return cmd
}

func absoluteDir(wd, dir string) string {
	if filepath.IsAbs(dir) {
		return dir
	}
	return filepath.Join(wd, dir)
}

func fakeImportPath(mod *analysis.Module, outDir string) (string, error) {
	rel, err := filepath.Rel(mod.ModuleDir, outDir)
	if err != nil {
		return "", fmt.Errorf("computing fake import path: %w", err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("-o %s is outside the module at %s: the fake server must be in the module to import its package", outDir, mod.ModuleDir)
	}
	// path.Join drops the "." that the module root's own rel would leave.
	return path.Join(mod.ModulePath, filepath.ToSlash(rel), "internal", "fake"), nil
}

// SeveralRouteSetsError reports a directory with several generated route sets
// given to a command that serves one routes function. Dir is the directory and
// RoutesFunctions the function of each set, in the order explore-module lists
// them. No fix is offered: the command has no flag to choose a set.
type SeveralRouteSetsError struct {
	Dir             string
	RoutesFunctions []string
}

// Error returns the directory, the count and the functions on one line.
func (e *SeveralRouteSetsError) Error() string {
	return fmt.Sprintf("%s has %d route sets (%s); %s serves one routes function and has no way to choose", e.Dir, len(e.RoutesFunctions), strings.Join(e.RoutesFunctions, ", "), generateFakeServerCommandName)
}

// packageInDirectory is the one package of mod in dir. A directory with
// several route sets is several packages of mod, and none is the one.
func packageInDirectory(mod *analysis.Module, dir string) (analysis.PackageInfo, error) {
	var found []analysis.PackageInfo
	for _, pkg := range mod.Packages {
		if pkg.Dir == dir {
			found = append(found, pkg)
		}
	}
	switch len(found) {
	case 0:
		return analysis.PackageInfo{}, fmt.Errorf("no muxt-generated package found at %s", dir)
	case 1:
		return found[0], nil
	}
	several := &SeveralRouteSetsError{Dir: dir}
	for _, pkg := range found {
		several.RoutesFunctions = append(several.RoutesFunctions, pkg.Config.RoutesFunction)
	}
	return analysis.PackageInfo{}, several
}

func newFakeServerConfig(pkg analysis.PackageInfo, fakeImportPath string) fakeserver.Config {
	return fakeserver.Config{
		PackagePath:       pkg.Path,
		PackageDir:        pkg.Dir,
		RoutesFunction:    pkg.Config.RoutesFunction,
		ReceiverInterface: pkg.Config.ReceiverInterface,
		Logger:            pkg.Config.Logger,
		PathPrefix:        pkg.Config.PathPrefix,
		Middleware:        pkg.Config.Middleware,
		FakeImportPath:    fakeImportPath,
	}
}

func writeFakeServer(outDir string, files *fakeserver.Files) error {
	fakeDir := filepath.Join(outDir, "internal", "fake")
	if err := os.MkdirAll(fakeDir, 0o755); err != nil {
		return err
	}
	// Written as generated files are, so a symlink that leaves the
	// directory is refused and a file is replaced whole or not at all.
	if _, err := replaceFile(filepath.Join(outDir, "main.go"), files.Main); err != nil {
		return err
	}
	_, err := replaceFile(filepath.Join(fakeDir, "receiver.go"), files.Fake)
	return err
}
