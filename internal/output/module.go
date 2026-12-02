package output

import (
	"github.com/typelate/muxt/internal/analysis"
	"github.com/typelate/muxt/output/schema1"
)

// Module is what muxt explore-module prints with --format json.
//
// The generated files hold no types to ask, so the identifiers carry their
// names, and the package of the receiver when the header gives one.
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
		Config:      packageConfig(p.Config),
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

func packageConfig(c analysis.PackageConfig) schema1.PackageConfig {
	config := schema1.PackageConfig{
		RoutesFunction:         schema1.Identifier{Name: c.RoutesFunction},
		ReceiverInterface:      schema1.Identifier{Name: c.ReceiverInterface},
		TemplateRoutePathsType: schema1.Identifier{Name: c.TemplateRoutePathsType},
		OutputHTMX:             c.OutputHTMX,
		OutputDatastar:         c.OutputDatastar,
		Logger:                 c.Logger,
		PathPrefix:             c.PathPrefix,
		Middleware:             c.Middleware,
	}
	if c.ReceiverType != "" || c.ReceiverPackage != "" {
		config.Receiver = &schema1.Identifier{Name: c.ReceiverType, Package: c.ReceiverPackage}
	}
	return config
}
