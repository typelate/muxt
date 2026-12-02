// Package schema1 holds the structures the muxt command prints with
// --format json. Decode a command's standard output into the type named
// for it: Routes for muxt, TemplateCalls for muxt list-template-calls,
// TemplateCallers for muxt list-template-callers, Module for muxt
// explore-module and Mutations for muxt test-template-mutations.
//
// Every key is snake_case. The commands build and encode these types, so the
// structures and the output cannot disagree. A member that a later muxt adds
// does not change Version; a removed or renamed member, or one that changes
// meaning, is a new package, schema2.
package schema1

// Version is the schema number every output of this package carries, as the
// value of its "schema" member.
const Version = 1

// Position is a place in a file, or a stretch of it when the end is set.
type Position struct {
	// File is the absolute path of the file.
	File string `json:"file"`
	// Line is 1-based.
	Line int `json:"line"`
	// Column is 1-based and counts bytes, not runes.
	Column int `json:"column"`
	// Offset is the 0-based byte offset in the file.
	Offset int `json:"offset"`
	// EndLine is the line of the end of a stretch; it is set with EndColumn
	// and EndOffset.
	EndLine int `json:"end_line,omitzero"`
	// EndColumn is the column of the byte after the stretch.
	EndColumn int `json:"end_column,omitzero"`
	// EndOffset is the byte offset of the byte after the stretch.
	EndOffset int `json:"end_offset,omitzero"`
}

// Identifier is a Go identifier and where it is declared.
type Identifier struct {
	// Name is the identifier as written in Go.
	Name string `json:"name"`
	// Package is the import path of the declaring package; it is absent for
	// a builtin such as string or error.
	Package string `json:"package,omitzero"`
	// Position is the declaration; it is absent for a builtin, and for a
	// declaration go/types does not know the place of.
	Position *Position `json:"position,omitzero"`
}

// Type is a Go type as text, with each mention of a named type in it.
type Type struct {
	// Text is the type as Go writes it, such as "*TemplateData[*Server, []Row]".
	Text string `json:"text"`
	// Names has one element per mention, in the order of Text.
	Names []TypeName `json:"names,omitzero"`
}

// TypeName is one mention of a named type inside the text of a Type.
type TypeName struct {
	Identifier
	// Start is the byte offset of the mention in the text.
	Start int `json:"start"`
	// End is the byte offset of the byte after the mention.
	End int `json:"end"`
}

// Function is a function or method and its signature.
type Function struct {
	Identifier
	// Signature is the function's type, such as
	// "func(ctx context.Context, id int) (User, error)".
	Signature Type `json:"signature"`
}

// Package is a Go package of the module.
type Package struct {
	// Path is the import path.
	Path string `json:"path"`
	// Dir is the absolute directory.
	Dir string `json:"dir"`
}

// Routes is the output of muxt --format json: the routes of each route set.
type Routes struct {
	Schema      int    `json:"schema"`
	MuxtVersion string `json:"muxt_version"`
	// Sets has one element per templates variable of each package run, so a
	// run over one package has one. It is never a bare array at the top.
	Sets []RouteSet `json:"sets"`
}

// RouteSet is the routes of one templates variable.
type RouteSet struct {
	// Key is the muxt.json packages key, an import path; it is absent when
	// the run did not read a muxt.json.
	Key string `json:"key,omitzero"`
	// Entry names the entry of Key as packages["KEY"][i] does; it is absent
	// with Key.
	Entry             string     `json:"entry,omitzero"`
	Package           Package    `json:"package"`
	TemplatesVariable Identifier `json:"templates_variable"`
	// Receiver is the type the routes call methods of; it is absent when the
	// set has none.
	Receiver        *Identifier `json:"receiver,omitzero"`
	ReceiverMethods []Function  `json:"receiver_methods"`
	// Functions are the template functions of the set.
	Functions     []Function     `json:"functions"`
	Routes        []Route        `json:"routes"`
	Overrides     []Override     `json:"overrides,omitzero"`
	Configuration []SettingGroup `json:"configuration"`
}

// Route is one template whose name is a route.
type Route struct {
	// Name is the template name as written.
	Name string `json:"name"`
	// Position is the name inside its {{define}} clause, with its end.
	Position Position `json:"position"`
	// Template is the stretch of the file from the {{define}} to its {{end}};
	// the body of the template is that stretch.
	Template Position `json:"template"`
}

// Override is a route name defined twice: the later definition replaced the
// earlier one.
type Override struct {
	Name string `json:"name"`
	// Replaced is the definition that no longer serves the route.
	Replaced Position `json:"replaced"`
	// Kept is the definition that does.
	Kept Position `json:"kept"`
}

// SettingGroup is the settings that one source gave a route set.
type SettingGroup struct {
	// Source is "flags", "defaults", "package_defaults" or the place of the
	// muxt.json entry.
	Source string `json:"source"`
	// File is the absolute path of the muxt.json; it is absent for flags and
	// defaults.
	File     string    `json:"file,omitzero"`
	Settings []Setting `json:"settings"`
}

// Setting is one configuration value.
type Setting struct {
	// Key is the muxt.json key, such as "output_file".
	Key string `json:"key"`
	// Value is a string, a boolean or a list of strings.
	Value any `json:"value"`
}

// TemplateCalls is the output of muxt list-template-calls.
type TemplateCalls struct {
	Schema      int           `json:"schema"`
	MuxtVersion string        `json:"muxt_version"`
	Sets        []TemplateSet `json:"sets"`
}

// TemplateCallers is the output of muxt list-template-callers; its shape is
// that of TemplateCalls.
type TemplateCallers TemplateCalls

// TemplateSet is the template references of one templates variable.
type TemplateSet struct {
	// Key is the muxt.json packages key; it is absent when the run did not
	// read a muxt.json.
	Key string `json:"key,omitzero"`
	// Entry names the entry of Key as packages["KEY"][i] does; it is absent
	// with Key.
	Entry             string               `json:"entry,omitzero"`
	Package           Package              `json:"package"`
	TemplatesVariable Identifier           `json:"templates_variable"`
	Templates         []TemplateReferences `json:"templates"`
}

// TemplateReferences is what one template calls, or is called by.
type TemplateReferences struct {
	Name       string              `json:"name"`
	References []TemplateReference `json:"references"`
}

// TemplateReference is one {{template}} action or ExecuteTemplate call.
type TemplateReference struct {
	// Name is the template the reference names.
	Name string `json:"name"`
	// Kind is "template" or "execute_template".
	Kind     string   `json:"kind"`
	Position Position `json:"position"`
	// Data is the type the template is given; it is absent when muxt does
	// not know it.
	Data *Type `json:"data,omitzero"`
}

// Module is the output of muxt explore-module.
type Module struct {
	Schema      int    `json:"schema"`
	MuxtVersion string `json:"muxt_version"`
	// Path is the module path.
	Path string `json:"path"`
	// Dir is the absolute directory of the module.
	Dir      string          `json:"dir"`
	Packages []ModulePackage `json:"packages"`
}

// ModulePackage is a package of the module that holds a generated routes file.
type ModulePackage struct {
	Package
	// GeneratedBy is the muxt version recorded in the generated file.
	GeneratedBy    string          `json:"generated_by,omitzero"`
	Config         PackageConfig   `json:"config"`
	Commands       PackageCommands `json:"commands"`
	ExternalAssets []ExternalAsset `json:"external_assets,omitzero"`
}

// PackageConfig is what the generated file says it was generated with.
type PackageConfig struct {
	RoutesFunction         Identifier  `json:"routes_function"`
	ReceiverInterface      Identifier  `json:"receiver_interface"`
	Receiver               *Identifier `json:"receiver,omitzero"`
	TemplateRoutePathsType Identifier  `json:"template_route_paths_type"`
	OutputHTMX             bool        `json:"output_htmx,omitzero"`
	OutputDatastar         bool        `json:"output_datastar,omitzero"`
	Logger                 bool        `json:"logger,omitzero"`
	PathPrefix             bool        `json:"path_prefix,omitzero"`
	Middleware             bool        `json:"middleware,omitzero"`
}

// PackageCommands is a shell command for each muxt command that takes the
// package, each beginning with muxt -C and the package's directory.
type PackageCommands struct {
	ListRoutes string `json:"list_routes"`
	Calls      string `json:"calls"`
	Callers    string `json:"callers"`
	Check      string `json:"check"`
	Generate   string `json:"generate"`
}

// ExternalAsset is a URL in a package's files that the browser fetches from
// another host.
type ExternalAsset struct {
	URL string `json:"url"`
	// Position covers the URL, from its first byte to the byte after it.
	Position Position `json:"position"`
}

// Mutations is the output of muxt test-template-mutations.
type Mutations struct {
	Schema      int    `json:"schema"`
	MuxtVersion string `json:"muxt_version"`
	// Baseline is absent when the run did not run the tests unmutated.
	Baseline Baseline `json:"baseline,omitzero"`
	DryRun   bool     `json:"dry_run"`
	Seed     uint64   `json:"seed"`
	// Templates is the number of templates mutated.
	Templates  int `json:"templates"`
	Complexity int `json:"complexity"`
	Total      int `json:"total"`
	Killed     int `json:"killed"`
	// Flaky counts the kills that did not repeat.
	Flaky   int       `json:"flaky,omitzero"`
	Missed  int       `json:"missed"`
	Skipped int       `json:"skipped"`
	Groups  []Group   `json:"groups"`
	Trimmed []Trimmed `json:"trimmed"`
	// Diff is the revision comparison the run was limited to.
	Diff      string `json:"diff,omitzero"`
	DiffError string `json:"diff_error,omitzero"`
	// Unchanged are the templates --diff left out.
	Unchanged []Unchanged `json:"unchanged,omitzero"`
	// CoverageKnown is whether the run knew which nodes the tests reach.
	CoverageKnown bool        `json:"coverage_known,omitzero"`
	Unreached     []Unreached `json:"unreached,omitzero"`
	// IncludeUncoveredNodes is whether the run mutated nodes no test reaches.
	IncludeUncoveredNodes bool   `json:"include_uncovered_nodes,omitzero"`
	Note                  string `json:"note,omitzero"`
}

// Baseline is the unmutated run of the tests.
type Baseline struct {
	Passed  bool    `json:"passed"`
	Seconds float64 `json:"seconds,omitzero"`
}

// Unchanged is a template --diff did not mutate.
type Unchanged struct {
	Template string `json:"template"`
	// File is the absolute path of the file that holds the template.
	File     string `json:"file"`
	DataType Type   `json:"data_type"`
}

// Group is the templates one call site executes.
type Group struct {
	CallSite  Position         `json:"call_site"`
	Entry     string           `json:"entry"`
	DataType  Type             `json:"data_type"`
	Templates []TemplateReport `json:"templates"`
}

// TemplateReport is the mutations of one template.
type TemplateReport struct {
	Template string `json:"template"`
	// File is the absolute path of the file that holds the template.
	File            string   `json:"file"`
	DataType        Type     `json:"data_type"`
	ViaTemplateCall bool     `json:"via_template_call"`
	Complexity      int      `json:"complexity"`
	Results         []Result `json:"results"`
}

// Result is what happened to one mutant.
type Result struct {
	// Status is KILL, MISS or another status the test run gave; its values
	// are data, not keys.
	Status   string   `json:"status"`
	Operator string   `json:"operator"`
	Position Position `json:"position"`
	Original string   `json:"original"`
	Mutated  string   `json:"mutated"`
	Reason   string   `json:"reason,omitzero"`
	Seconds  float64  `json:"seconds,omitzero"`
}

// Trimmed is a template a call site would have repeated, left out because
// another call site already mutates it.
type Trimmed struct {
	CallSite    Position `json:"call_site"`
	Template    string   `json:"template"`
	DataType    Type     `json:"data_type"`
	FirstSeenAt Position `json:"first_seen_at"`
}

// Unreached is a mutant of a node no test reaches.
type Unreached struct {
	Template string `json:"template"`
	// File is the absolute path of the file that holds the template.
	File     string   `json:"file"`
	Position Position `json:"position"`
	Operator string   `json:"operator"`
	Mutated  string   `json:"mutated"`
}
