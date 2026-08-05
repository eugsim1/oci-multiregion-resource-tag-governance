package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/config"
	"github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/manager"
	"github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/model"
	ociruntime "github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/oci"
	"github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/report"
)

type AdapterFactory func(*ociruntime.Runtime) manager.Adapter

type resourceOptions struct {
	operation       string
	targetFile      string
	definedTagsFile string
	tagFile         string
	rollbackFile    string
	dryRun          bool
	execute         bool
	confirmTenancy  string
	auth            string
	configFile      string
	profile         string
	region          string
	parallelism     int
	maxResources    int
	conflictRetries int
	outputDirectory string
}

func RunResource(
	ctx context.Context,
	program string,
	args []string,
	stdout io.Writer,
	stderr io.Writer,
	factory AdapterFactory,
) error {
	options, err := parseResourceFlags(program, args, stderr)
	if err != nil {
		return err
	}
	if err := validateResourceOptions(options); err != nil {
		return err
	}

	runtime, err := ociruntime.NewRuntime(ctx, ociruntime.AuthOptions{
		Mode:       options.auth,
		ConfigFile: expandHome(options.configFile),
		Profile:    options.profile,
		Region:     options.region,
	})
	if err != nil {
		return err
	}
	adapter := factory(runtime)
	if !options.dryRun && options.confirmTenancy != runtime.TenancyOCID() {
		return fmt.Errorf("--confirm-tenancy must exactly match the authenticated tenancy OCID %s", runtime.TenancyOCID())
	}

	started := time.Now().UTC()
	paths, err := report.Prepare(options.outputDirectory, adapter.Kind(), started)
	if err != nil {
		return err
	}

	var manifest model.TagManifest
	var targets []model.ResourceTarget
	rollbackTargets := map[string]model.ResourceState{}
	if options.operation == "rollback" {
		document, loadErr := report.LoadRollback(options.rollbackFile)
		if loadErr != nil {
			return loadErr
		}
		if document.TenancyOCID != runtime.TenancyOCID() {
			return fmt.Errorf("rollback tenancy %s does not match authenticated tenancy %s", document.TenancyOCID, runtime.TenancyOCID())
		}
		if document.ResourceKind != adapter.Kind() {
			return fmt.Errorf("rollback resource kind %q does not match %q", document.ResourceKind, adapter.Kind())
		}
		targets, rollbackTargets, err = manager.TargetsFromRollback(document, adapter)
	} else {
		if options.definedTagsFile != "" {
			manifest, err = config.LoadDefinedTagUpdates(options.definedTagsFile)
		} else {
			manifest, err = config.LoadTagManifest(options.tagFile)
		}
		if err == nil {
			err = config.ValidateForOperation(manifest, options.operation)
		}
		if err == nil {
			targets, err = config.LoadTargets(options.targetFile, adapter.ResourceTypes())
		}
	}
	if err != nil {
		return err
	}
	regions, err := runtime.SelectRegions(targetRegions(targets), nil)
	if err != nil {
		return fmt.Errorf("validate target regions: %w", err)
	}
	if len(targets) > options.maxResources {
		return fmt.Errorf("target file contains %d resources, exceeding --max-resources=%d", len(targets), options.maxResources)
	}

	states, preflightFailures := manager.LoadStates(
		ctx, adapter, targets, options.operation, options.dryRun, options.parallelism,
	)
	rollback := model.RollbackDocument{
		Version:      1,
		CreatedAt:    time.Now().UTC(),
		ResourceKind: adapter.Kind(),
		TenancyOCID:  runtime.TenancyOCID(),
		TargetFile:   options.targetFile,
		Regions:      append([]string(nil), regions...),
		Resources:    states,
	}
	if err := report.WriteRollback(paths.Rollback, rollback); err != nil {
		return err
	}

	if len(preflightFailures) > 0 {
		if err := finishReports(paths, started, adapter.Kind(), options, runtime.TenancyOCID(), regions, preflightFailures); err != nil {
			return err
		}
		return fmt.Errorf("preflight failed for %d resource(s); no resource was changed; see %s", len(preflightFailures), paths.CSV)
	}

	changes, applyErr := manager.Apply(ctx, adapter, states, manager.ApplyOptions{
		Operation:       options.operation,
		DryRun:          options.dryRun,
		Parallelism:     options.parallelism,
		ConflictRetries: options.conflictRetries,
		Manifest:        manifest,
		RollbackTargets: rollbackTargets,
	})
	if err := finishReports(paths, started, adapter.Kind(), options, runtime.TenancyOCID(), regions, changes); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Resource kind: %s\nOperation: %s\nDry run: %t\nTarget file: %s\nResources: %d\nCSV report: %s\nRollback: %s\nSummary: %s\n",
		adapter.Kind(), options.operation, options.dryRun, options.targetFile, len(changes), paths.CSV, paths.Rollback, paths.Summary)
	return applyErr
}

func parseResourceFlags(program string, args []string, stderr io.Writer) (resourceOptions, error) {
	var options resourceOptions
	set := flag.NewFlagSet(program, flag.ContinueOnError)
	set.SetOutput(stderr)
	set.StringVar(&options.operation, "operation", "update", "update, delete, or rollback")
	set.StringVar(&options.targetFile, "target-file", "", "line-oriented exact resource OCID allow-list for update/delete")
	set.StringVar(&options.definedTagsFile, "defined-tags-file", "", "line-oriented Namespace.Key=Value assignments for update")
	set.StringVar(&options.tagFile, "tag-file", "", "legacy YAML manifest for update/delete")
	set.StringVar(&options.rollbackFile, "rollback-file", "", "rollback JSON created by an earlier run")
	set.BoolVar(&options.dryRun, "dry-run", true, "plan and report without changing OCI")
	set.BoolVar(&options.execute, "execute", false, "required together with --dry-run=false")
	set.StringVar(&options.confirmTenancy, "confirm-tenancy", "", "authenticated tenancy OCID; required for execution")
	set.StringVar(&options.auth, "auth", "config_file", "config_file or instance_principal")
	set.StringVar(&options.configFile, "config-file", "~/.oci/config", "OCI CLI/API-key config path")
	set.StringVar(&options.profile, "profile", "DEFAULT", "OCI config profile")
	set.StringVar(&options.region, "region", "", "bootstrap region override")
	set.IntVar(&options.parallelism, "parallelism", 8, "concurrent API workers (1-32)")
	set.IntVar(&options.maxResources, "max-resources", 10000, "safety limit on resources in one run")
	set.IntVar(&options.conflictRetries, "conflict-retries", 3, "ETag conflict attempts (1-10)")
	set.StringVar(&options.outputDirectory, "output-dir", "reports", "root directory for timestamped reports")
	if err := set.Parse(args); err != nil {
		return options, err
	}
	if set.NArg() != 0 {
		return options, fmt.Errorf("unexpected positional arguments: %s", strings.Join(set.Args(), " "))
	}
	return options, nil
}

func validateResourceOptions(options resourceOptions) error {
	if options.operation != "update" && options.operation != "delete" && options.operation != "rollback" {
		return fmt.Errorf("--operation must be update, delete, or rollback")
	}
	if options.operation == "rollback" {
		if strings.TrimSpace(options.rollbackFile) == "" {
			return fmt.Errorf("--rollback-file is required for rollback")
		}
		if options.targetFile != "" || options.definedTagsFile != "" || options.tagFile != "" {
			return fmt.Errorf("rollback reads its exact targets and tag maps from --rollback-file; do not supply target/tag files")
		}
	} else {
		if strings.TrimSpace(options.targetFile) == "" {
			return fmt.Errorf("--target-file is required for update/delete")
		}
		if options.operation == "update" {
			if (options.definedTagsFile == "") == (options.tagFile == "") {
				return fmt.Errorf("update requires exactly one of --defined-tags-file or --tag-file")
			}
		} else {
			if options.definedTagsFile != "" {
				return fmt.Errorf("delete requires --tag-file; --defined-tags-file only describes update values")
			}
			if options.tagFile == "" {
				return fmt.Errorf("delete requires --tag-file")
			}
		}
	}
	if !options.dryRun && !options.execute {
		return fmt.Errorf("execution requires both --dry-run=false and --execute")
	}
	if options.execute && options.dryRun {
		return fmt.Errorf("--execute requires --dry-run=false")
	}
	if options.parallelism < 1 || options.parallelism > 32 {
		return fmt.Errorf("--parallelism must be between 1 and 32")
	}
	if options.maxResources < 1 {
		return fmt.Errorf("--max-resources must be positive")
	}
	if options.conflictRetries < 1 || options.conflictRetries > 10 {
		return fmt.Errorf("--conflict-retries must be between 1 and 10")
	}
	return nil
}

func finishReports(
	paths report.Paths,
	started time.Time,
	kind string,
	options resourceOptions,
	tenancy string,
	regions []string,
	changes []model.Change,
) error {
	if err := report.WriteChanges(paths.CSV, changes); err != nil {
		return err
	}
	return report.WriteSummary(paths.Summary, model.RunSummary{
		Version:      1,
		StartedAt:    started,
		CompletedAt:  time.Now().UTC(),
		ResourceKind: kind,
		Operation:    options.operation,
		DryRun:       options.dryRun,
		TenancyOCID:  tenancy,
		TargetFile:   options.targetFile,
		Regions:      append([]string(nil), regions...),
		Counts:       report.Counts(changes),
		CSVReport:    paths.CSV,
		RollbackFile: paths.Rollback,
	})
}

func targetRegions(targets []model.ResourceTarget) []string {
	seen := map[string]struct{}{}
	var regions []string
	for _, target := range targets {
		if _, duplicate := seen[target.Region]; duplicate {
			continue
		}
		seen[target.Region] = struct{}{}
		regions = append(regions, target.Region)
	}
	return regions
}

func expandHome(path string) string {
	if path != "~" && !strings.HasPrefix(path, "~/") && !strings.HasPrefix(path, `~\`) {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	if path == "~" {
		return home
	}
	return filepath.Join(home, path[2:])
}

func IsHelp(err error) bool {
	return errors.Is(err, flag.ErrHelp)
}
