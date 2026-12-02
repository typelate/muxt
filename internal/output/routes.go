package output

import (
	"go/types"

	"github.com/typelate/muxt/internal/analysis"
	"github.com/typelate/muxt/internal/source"
	"github.com/typelate/muxt/output/schema1"
)

// RouteSet is the routes of one templates variable of one package run, which
// is one set of the route listing's output.
type RouteSet struct {
	// Key and Entry name the muxt.json entry the run read, and are empty
	// for a run that read none.
	Key, Entry string
	// Dir is the package's directory as the run selected it.
	Dir string
	// Package is the package the variable is declared in. It holds the types
	// and the places of the definitions the routes were found in.
	Package       source.Package
	Routes        *analysis.Routes
	Configuration analysis.ConfigurationReport
}

// Routes is what muxt prints with --format json.
func Routes(m Meta, sets []RouteSet) schema1.Routes {
	out := schema1.Routes{Schema: schema1.Version, MuxtVersion: m.MuxtVersion, Sets: make([]schema1.RouteSet, len(sets))}
	for i, set := range sets {
		out.Sets[i] = routeSet(set)
	}
	return out
}

func routeSet(set RouteSet) schema1.RouteSet {
	path := set.Package.Types.Path()
	routes := set.Routes
	out := schema1.RouteSet{
		Key:               set.Key,
		Entry:             set.Entry,
		Package:           schema1.Package{Path: path, Dir: set.Dir},
		TemplatesVariable: schema1.Identifier{Name: routes.Variable, Package: path},
		ReceiverMethods:   make([]schema1.Function, len(routes.ReceiverMethods)),
		Functions:         make([]schema1.Function, len(routes.Functions)),
		Routes:            make([]schema1.Route, len(routes.Definitions)),
		Configuration:     configuration(set.Configuration),
	}
	if routes.Receiver != nil {
		out.Receiver = namedIdentifier(routes.Receiver)
	}
	for i, m := range routes.ReceiverMethods {
		out.ReceiverMethods[i] = function(m.Name, m.Signature)
	}
	for i, f := range routes.Functions {
		out.Functions[i] = function(f.Name, f.Signature)
	}
	variable := variableNamed(set.Package, routes.Variable)
	for i, def := range routes.Definitions {
		out.Routes[i] = route(variable, def.String)
	}
	for _, o := range routes.Overrides {
		out.Overrides = append(out.Overrides, schema1.Override{Name: o.Name, Replaced: Position(o.Replaced), Kept: Position(o.Kept)})
	}
	return out
}

// namedIdentifier is the identifier of a named type: its name, and the package
// that declares it.
func namedIdentifier(named *types.Named) *schema1.Identifier {
	id := &schema1.Identifier{Name: named.Obj().Name()}
	if pkg := named.Obj().Pkg(); pkg != nil {
		id.Package = pkg.Path()
	}
	return id
}

// function is a function or method of the given name whose type is "func" and
// signature, which is how the analysis keeps it: the parameters and results.
func function(name, signature string) schema1.Function {
	return schema1.Function{
		Identifier: schema1.Identifier{Name: name},
		Signature:  schema1.Type{Text: "func" + signature},
	}
}

func variableNamed(pkg source.Package, name string) source.Variable {
	for _, v := range pkg.Variables {
		if v.Name == name {
			return v
		}
	}
	return source.Variable{}
}

// route is the route of the template called name. A template whose source is
// unknown has no position.
func route(variable source.Variable, name string) schema1.Route {
	out := schema1.Route{Name: name}
	if pos, ok := variable.NamePosition(name); ok {
		out.Position = Position(pos)
	}
	if def, ok := variable.Definitions[name]; ok {
		out.Template = Position(def.Define.Position)
	}
	return out
}

func configuration(report analysis.ConfigurationReport) []schema1.SettingGroup {
	groups := make([]schema1.SettingGroup, len(report))
	for i, group := range report {
		settings := make([]schema1.Setting, len(group.Settings))
		for j, line := range group.Settings {
			settings[j] = schema1.Setting{Key: line.Key, Value: line.Value.Any()}
		}
		groups[i] = schema1.SettingGroup{Source: group.Source, File: group.File, Settings: settings}
	}
	return groups
}
