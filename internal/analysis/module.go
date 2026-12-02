package analysis

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/typelate/muxt/internal/header"
)

// Module is the muxt packages of a module. Its --format json form is
// schema1.Module, built by internal/output.
type Module struct {
	ModulePath string
	ModuleDir  string
	Packages   []PackageInfo
}

type PackageInfo struct {
	Path           string
	Dir            string
	MuxtVersion    string
	Config         PackageConfig
	Commands       PackageCommands
	ExternalAssets []ExternalAsset
}

type PackageConfig struct {
	RoutesFunction         string
	ReceiverInterface      string
	ReceiverType           string
	ReceiverPackage        string
	TemplateRoutePathsType string
	OutputHTMX             bool
	OutputDatastar         bool
	Logger                 bool
	PathPrefix             bool
	Middleware             bool
}

type PackageCommands struct {
	ListRoutes string
	Calls      string
	Callers    string
	Check      string
	Generate   string
}

// ExternalAsset is a URL in a template file. The text output prints File, Line
// and StartCol; the rest is the stretch of the URL, so a reader can find it
// without counting.
type ExternalAsset struct {
	URL  string
	File string
	Line int
	// StartCol is the 1-based column in bytes of the URL's first byte.
	StartCol int
	// Offset is the 0-based byte offset of the URL's first byte in the file.
	Offset int
	// EndLine is the line of the byte after the URL; a URL ends on its line.
	EndLine int
	// EndCol is the column in bytes of the byte after the URL.
	EndCol int
	// EndOffset is the byte offset of the byte after the URL.
	EndOffset int
}

func (m *Module) WriteTo(w io.Writer) (int64, error) {
	var buf bytes.Buffer
	if err := templates.ExecuteTemplate(&buf, "module.txt.template", m); err != nil {
		return 0, err
	}
	return io.Copy(w, &buf)
}

type goModule struct {
	Path string `json:"Path"`
	Dir  string `json:"Dir"`
}

// headerEntry is the generated-file header found in a directory.
type headerEntry struct {
	dir         string
	args        []string
	command     string // raw args string from the header comment
	muxtVersion string
	// files are the generated files of the directory that carry this header,
	// in the order of their names: --output-multiple-files shares one header
	// among several.
	files []string
}

// Entry is what the muxt.json says about a directory.
type Entry struct {
	// Configured is whether an entry configures the directory: its generate
	// command then carries no flags, which generate rejects there.
	Configured bool
	// RoutePathsType is the hub's paths type qualified by the hub's package
	// name, when the muxt.json has a route_paths key and the directory an
	// entry. The package's own paths type is then the hub's.
	RoutePathsType string
}

// NewModule lists the muxt packages of the module that contains
// workingDirectory: the directories holding a generated file other than a
// hub's. parseHeader turns the arguments recorded in a header into the
// package's configuration and reports false when they do not parse, which
// skips the directory. entry says what the muxt.json holds for a directory.
// Its error names the file and the entry, so it is returned as it is.
func NewModule(workingDirectory string, parseHeader func(args []string) (PackageConfig, bool), entryOf func(dir string) (Entry, error)) (*Module, error) {
	mod, err := listModule(workingDirectory)
	if err != nil {
		return nil, err
	}
	entries, err := scanGeneratedHeaders(mod.Dir)
	if err != nil {
		return nil, err
	}

	var packages []PackageInfo
	for _, entry := range entries {
		config, ok := parseHeader(entry.args)
		if !ok {
			continue
		}
		jsonEntry, err := entryOf(entry.dir)
		if err != nil {
			return nil, err
		}
		if jsonEntry.Configured {
			entry.command = ""
		}
		if jsonEntry.RoutePathsType != "" {
			config.TemplateRoutePathsType = jsonEntry.RoutePathsType
		}
		info, err := newPackageInfo(mod, entry, config)
		if err != nil {
			return nil, err
		}
		packages = append(packages, info)
	}

	return &Module{
		ModulePath: mod.Path,
		ModuleDir:  mod.Dir,
		Packages:   packages,
	}, nil
}

// listModule runs go list in workingDirectory.
func listModule(workingDirectory string) (goModule, error) {
	cmd := exec.Command("go", "list", "-m", "-json")
	cmd.Dir = workingDirectory
	out, err := cmd.Output()
	if err != nil {
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok && len(exitErr.Stderr) > 0 {
			return goModule{}, fmt.Errorf("go list -m: %w: %s", err, bytes.TrimSpace(exitErr.Stderr))
		}
		return goModule{}, fmt.Errorf("go list -m: %w", err)
	}
	var mod goModule
	if err := json.Unmarshal(out, &mod); err != nil {
		return goModule{}, err
	}
	// Outside a module go list reports the command-line-arguments
	// pseudo-module, which has no directory.
	if mod.Dir == "" {
		return goModule{}, fmt.Errorf("%s is not inside a Go module (no go.mod applies)", workingDirectory)
	}
	return mod, nil
}

// scanGeneratedHeaders walks the tree at moduleDir and returns the headers of
// the files generated by muxt, one for each distinct command line in a
// directory, since a package with several route sets holds one generated file
// per set and the files of one set, under --output-multiple-files, share a
// header. The result is in directory order, and within a directory in the
// order of its files' names.
func scanGeneratedHeaders(moduleDir string) ([]headerEntry, error) {
	type headerKey struct{ dir, command string }
	var entries []headerEntry
	seen := map[headerKey]int{}
	err := filepath.WalkDir(moduleDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if isSkippedDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}

		parsed, ok, err := header.Read(path)
		// A hub file is not a routes file: it holds no package of its own.
		if err != nil || !ok || parsed.IsHub() {
			return err
		}
		dir := filepath.Dir(path)
		key := headerKey{dir: dir, command: parsed.Command}
		if i, ok := seen[key]; ok {
			entries[i].files = append(entries[i].files, path)
			return nil
		}
		seen[key] = len(entries)
		entries = append(entries, headerEntry{dir: dir, args: parsed.Args(), command: parsed.Command, muxtVersion: parsed.Version, files: []string{path}})
		return nil
	})
	if err != nil {
		return nil, err
	}
	// The walk visits a directory's files and subdirectories in one name
	// order, so a directory's headers are not always together.
	slices.SortStableFunc(entries, func(a, b headerEntry) int { return strings.Compare(a.dir, b.dir) })
	return entries, nil
}

func isSkippedDir(name string) bool {
	return name == ".git" || name == "vendor" || name == "node_modules" || name == "testdata"
}

// newPackageInfo describes the package in entry's directory.
func newPackageInfo(mod goModule, entry headerEntry, config PackageConfig) (PackageInfo, error) {
	relDir, err := filepath.Rel(mod.Dir, entry.dir)
	if err != nil {
		return PackageInfo{}, err
	}
	pkgPath := mod.Path
	if relDir != "." {
		pkgPath = mod.Path + "/" + filepath.ToSlash(relDir)
	}

	assets, err := findExternalAssets(entry.dir)
	if err != nil {
		return PackageInfo{}, err
	}

	return PackageInfo{
		Path:           pkgPath,
		Dir:            entry.dir,
		MuxtVersion:    entry.muxtVersion,
		Config:         config,
		Commands:       buildCommands(entry.dir, entry.command),
		ExternalAssets: assets,
	}, nil
}

func buildCommands(dir string, headerCommand string) PackageCommands {
	cFlag := "muxt -C " + dir

	gen := cFlag + " generate"
	if headerCommand != "" {
		gen += " " + headerCommand
	}

	return PackageCommands{
		ListRoutes: cFlag,
		Calls:      cFlag + " list-template-calls",
		Callers:    cFlag + " list-template-callers",
		Check:      cFlag + " check",
		Generate:   gen,
	}
}

var externalURLPattern = regexp.MustCompile(`https?://[^\s"'<>` + "`" + `]+`)

func findExternalAssets(dir string) ([]ExternalAsset, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	var assets []ExternalAsset
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".gohtml") {
			continue
		}

		filePath := filepath.Join(dir, entry.Name())
		fileAssets, err := scanFileForExternalAssets(filePath)
		if err != nil {
			return nil, err
		}
		assets = append(assets, fileAssets...)
	}

	return assets, nil
}

// scanFileForExternalAssets finds the URLs in the file, line by line. It reads
// the whole file and splits it itself, not with a bufio.Scanner, because the
// scanner does not say where a line starts and a URL's offset needs that.
func scanFileForExternalAssets(filePath string) ([]ExternalAsset, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}

	var assets []ExternalAsset
	lineStart := 0
	for lineNum := 1; lineStart < len(data); lineNum++ {
		lineEnd := len(data)
		if i := bytes.IndexByte(data[lineStart:], '\n'); i >= 0 {
			lineEnd = lineStart + i
		}
		line := data[lineStart:lineEnd]
		for _, loc := range externalURLPattern.FindAllIndex(line, -1) {
			assets = append(assets, ExternalAsset{
				URL:       string(line[loc[0]:loc[1]]),
				File:      filePath,
				Line:      lineNum,
				StartCol:  loc[0] + 1,
				Offset:    lineStart + loc[0],
				EndLine:   lineNum,
				EndCol:    loc[1] + 1,
				EndOffset: lineStart + loc[1],
			})
		}
		lineStart = lineEnd + 1
	}
	return assets, nil
}
