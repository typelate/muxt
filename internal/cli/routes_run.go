package cli

import (
	"github.com/spf13/cobra"

	"github.com/typelate/muxt/internal/analysis"
	"github.com/typelate/muxt/internal/generate"
	"github.com/typelate/muxt/internal/load"
	"github.com/typelate/muxt/internal/output"
)

// routesJob is one package directory the route listing reads. It is a
// setRun because the listing reads what generate reads: the same
// directories, in the same order, resolved the same way.
type routesJob struct {
	setRun
	// Report is the Configuration section the listing starts with.
	Report analysis.ConfigurationReport
}

// newRoutesJobs is a routesJob for each job sel chose, each with the report of
// its configuration: the muxt.json it came from, or the flags and defaults.
func newRoutesJobs(sel selection) []routesJob {
	sets := setsOf(sel.Packages)
	jobs := make([]routesJob, len(sets))
	for i, job := range sets {
		report := newConfigurationReport(sel.EntryFile(job), job)
		jobs[i] = routesJob{setRun: job, Report: report}
	}
	return jobs
}

// definitions is the part of the job's configuration the listing resolves with.
func (j routesJob) definitions() analysis.DefinitionsConfiguration {
	return analysis.DefinitionsConfiguration{
		Verbose:            j.Config.Verbose,
		ReceiverPackage:    j.Config.ReceiverPackage,
		ReceiverType:       j.Config.ReceiverType,
		TemplatesVariables: j.Config.TemplatesVariables,
	}
}

// rootSpec is the jobSpec of bare muxt. Only the three shared flags are read
// from the command line, so the rest of its Fallback is what an empty entry
// gives.
func rootSpec(flagConfig analysis.DefinitionsConfiguration, settings []setting, getEnv func(string) string) jobSpec {
	return jobSpec{
		Name:     rootCommandName,
		Settings: settings,
		Scope:    eachEntry,
		Verbose:  flagConfig.Verbose,
		Fallback: func(dir string) (generate.RoutesFileConfiguration, error) {
			config, err := defaultConfiguration(dir, getEnv)
			if err != nil {
				return generate.RoutesFileConfiguration{}, err
			}
			config.ReceiverPackage = flagConfig.ReceiverPackage
			config.ReceiverType = flagConfig.ReceiverType
			config.TemplatesVariables = flagConfig.TemplatesVariables
			return config, nil
		},
	}
}

// routesRunner lists jobs from one load, a package after the packages it
// imports. version is the muxt version a JSON output states.
func routesRunner(loadPackages packageLoader, version func() (string, bool)) func(*cobra.Command, []routesJob) error {
	return func(cmd *cobra.Command, jobs []routesJob) error {
		packageJobs := make([]setRun, len(jobs))
		for i, job := range jobs {
			packageJobs[i] = job.setRun
		}
		sets, err := newJSONSets[output.RouteSet](cmd)
		if err != nil {
			return err
		}
		err = runSets(cmd, loadPackages, packageJobs, jobVisitor{
			Visit: func(i int, job setRun, l *load.Loaded, keyed bool) (bool, error) {
				config := jobs[i].definitions()
				pkg, receiver, err := l.PackageWithReceiver(job.Config.OutputDirectory(job.Dir), load.ReceiverName{Package: config.ReceiverPackage, Type: config.ReceiverType}, config.TemplatesVariables)
				if err != nil {
					printMultiLineError(cmd, err)
					if entryErr, ok := entryVariableError(job, err); ok {
						return false, entryErr
					}
					return false, err
				}
				results, err := analysis.NewRoutes(pkg, receiver)
				if err != nil {
					printMultiLineError(cmd, err)
					return false, err
				}
				if sets.collect(func() []output.RouteSet {
					collected := make([]output.RouteSet, 0, len(results))
					for _, result := range results {
						set := output.RouteSet{Dir: job.Dir, Package: pkg, Routes: result, Configuration: jobs[i].Report}
						if keyed {
							set.Key, set.Entry = job.Key, job.Where()
						}
						collected = append(collected, set)
					}
					return collected
				}) {
					return false, nil
				}
				for n, result := range results {
					listing := routesText{Routes: result, configuration: jobs[i].Report, printConfiguration: n == 0}
					if keyed {
						listing.key = job.Name()
					}
					if err := writeText(cmd, cmd.OutOrStdout(), listing); err != nil {
						return false, err
					}
				}
				return false, nil
			},
		})
		if err != nil {
			return err
		}
		return sets.write(cmd, func(sets []output.RouteSet) any {
			routes := output.Routes(metaFor(version), sets)
			return &routes
		})
	}
}
