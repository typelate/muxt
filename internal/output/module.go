package output

import (
	"cmp"
	"go/token"
	"strings"

	"github.com/typelate/muxt/internal/analysis"
	"github.com/typelate/muxt/output/schema1"
)

// Module is what muxt explore-module prints with --format json.
//
// explore-module loads no types, so an identifier's position is where parsing
// the module's files found its declaration. It is absent for a receiver in a
// package outside the module, for a paths type a hub declares, and for a name
// no file declares.
func Module(m Meta, mod *analysis.Module) schema1.Module {
	packages := make([]schema1.ModulePackage, len(mod.Packages))
	for i, p := range mod.Packages {
		packages[i] = modulePackage(p)
	}
	return schema1.Module{
		Schema:      schema1.Version,
		MuxtVersion: m.MuxtVersion,
		Path:        mod.ModulePath,
		Dir:         mod.ModuleDir,
		Packages:    packages,
	}
}

func modulePackage(p analysis.PackageInfo) schema1.ModulePackage {
	var assets []schema1.ExternalAsset
	for _, a := range p.ExternalAssets {
		assets = append(assets, schema1.ExternalAsset{
			URL: a.URL,
			Position: schema1.Position{
				File: a.File, Line: a.Line, Column: a.StartCol, Offset: a.Offset,
				EndLine: a.EndLine, EndColumn: a.EndCol, EndOffset: a.EndOffset,
			},
		})
	}
	return schema1.ModulePackage{
		Package:     schema1.Package{Path: p.Path, Dir: p.Dir},
		GeneratedBy: p.MuxtVersion,
		Config:      packageConfig(p),
		Commands: schema1.PackageCommands{
			ListRoutes: p.Commands.ListRoutes,
			Calls:      p.Commands.Calls,
			Callers:    p.Commands.Callers,
			Check:      p.Commands.Check,
			Generate:   p.Commands.Generate,
		},
		ExternalAssets: assets,
	}
}

func packageConfig(p analysis.PackageInfo) schema1.PackageConfig {
	c, d := p.Config, p.Declarations
	config := schema1.PackageConfig{
		RoutesFunction:         declared(c.RoutesFunction, p.Path, d.RoutesFunction),
		ReceiverInterface:      declared(c.ReceiverInterface, p.Path, d.ReceiverInterface),
		TemplateRoutePathsType: declared(c.TemplateRoutePathsType, p.Path, d.TemplateRoutePathsType),
		OutputHTMX:             c.OutputHTMX,
		OutputDatastar:         c.OutputDatastar,
		Logger:                 c.Logger,
		PathPrefix:             c.PathPrefix,
		Middleware:             c.Middleware,
	}
	// A paths type a hub declares is written with the hub's package name, which
	// is not an import path: the identifier is its text alone.
	if strings.Contains(c.TemplateRoutePathsType, ".") {
		config.TemplateRoutePathsType = schema1.Identifier{Name: c.TemplateRoutePathsType}
	}
	if c.ReceiverType != "" || c.ReceiverPackage != "" {
		receiver := declared(c.ReceiverType, cmp.Or(c.ReceiverPackage, p.Path), d.Receiver)
		config.Receiver = &receiver
	}
	return config
}

// declared is the identifier name of package pkg, with the place of its
// declaration when the parse of the package's files found it.
func declared(name, pkg string, at token.Position) schema1.Identifier {
	id := schema1.Identifier{Name: name, Package: pkg}
	if at.IsValid() {
		pos := Position(at)
		id.Position = &pos
	}
	return id
}
