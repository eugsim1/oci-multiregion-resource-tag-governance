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
	operation          string
	masterCompartment  string
	tagFile            string
	rollbackFile       string
	dryRun             bool
	execute            bool
	confirmTenancy     string
	auth               string
	configFile         string
	profile            string
	region             string
	includeRegions     string
	excludeRegions     string
	includeDescendants bool
	parallelism        int
	pageSize           int
	maxResources       int
	conflictRetries    int
	outputDirectory    string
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

	regions, err := runtime.SelectRegions(splitCSV(options.includeRegions), splitCSV(options.excludeRegions))
	if err != nil {
		return err
	}
	scope, err := runtime.ResolveCompartmentScope(ctx, options.masterCompartment, options.includeDescendants)
	if err != nil {
		return err
	}

	started := time.Now().UTC()
	paths, err := report.Prepare(options.outputDirectory, adapter.Kind(), started)
	if err != nil {
		return err
	}

	var manifest model.TagManifest
	var hits []model.SearchHit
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
		hits, rollbackTargets, err = manager.HitsFromRollback(document, adapter, regions, scope)
	} else {
		manifest, err = config.LoadTagManifest(options.tagFile)
		if err == nil {
			err = config.ValidateForOperation(manifest, options.operation)
		}
		if err == nil {
			hits, err = manager.Discover(ctx, runtime, adapter, regions, scope, options.pageSize, options.parallelism)
		}
	}
	if err != nil {
		return err
	}
	if len(hits) > options.maxResources {
		return fmt.Errorf("discovered %d resources, exceeding --max-resources=%d", len(hits), options.maxResources)
	}

	states, preflightFailures := manager.LoadStates(
		ctx, adapter, hits, options.operation, options.dryRun, options.parallelism,
	)
	rollback := model.RollbackDocument{
		Version:               1,
		CreatedAt:             time.Now().UTC(),
		ResourceKind:          adapter.Kind(),
		TenancyOCID:           runtime.TenancyOCID(),
		MasterCompartmentOCID: options.masterCompartment,
		ScopeCompartmentOCIDs: append([]string(nil), scope...),
		Regions:               append([]string(nil), regions...),
		Resources:             states,
	}
	if err := report.WriteRollback(paths.Rollback, rollback); err != nil {
		return err
	}

	if len(preflightFailures) > 0 {
		if err := finishReports(paths, started, adapter.Kind(), options, runtime.TenancyOCID(), scope, regions, preflightFailures); err != nil {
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
	if err := finishReports(paths, started, adapter.Kind(), options, runtime.TenancyOCID(), scope, regions, changes); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Resource kind: %s\nOperation: %s\nDry run: %t\nResources: %d\nCSV report: %s\nRollback: %s\nSummary: %s\n",
		adapter.Kind(), options.operation, options.dryRun, len(changes), paths.CSV, paths.Rollback, paths.Summary)
	return applyErr
}

func parseResourceFlags(program string, args []string, stderr io.Writer) (resourceOptions, error) {
	var options resourceOptions
	set := flag.NewFlagSet(program, flag.ContinueOnError)
	set.SetOutput(stderr)
	set.StringVar(&options.operation, "operation", "update", "update, delete, or rollback")
	set.StringVar(&options.masterCompartment, "master-compartment", "", "master compartment OCID; scope also includes its siblings")
	set.StringVar(&options.tagFile, "tag-file", "config/tag-operation.example.yaml", "YAML manifest for update/delete")
	set.StringVar(&options.rollbackFile, "rollback-file", "", "rollback JSON created by an earlier run")
	set.BoolVar(&options.dryRun, "dry-run", true, "plan and report without changing OCI")
	set.BoolVar(&options.execute, "execute", false, "required together with --dry-run=false")
	set.StringVar(&options.confirmTenancy, "confirm-tenancy", "", "authenticated tenancy OCID; required for execution")
	set.StringVar(&options.auth, "auth", "config_file", "config_file or instance_principal")
	set.StringVar(&options.configFile, "config-file", "~/.oci/config", "OCI CLI/API-key config path")
	set.StringVar(&options.profile, "profile", "DEFAULT", "OCI config profile")
	set.StringVar(&options.region, "region", "", "bootstrap region override")
	set.StringVar(&options.includeRegions, "include-regions", "", "comma-separated subscribed regions; empty means all READY regions")
	set.StringVar(&options.excludeRegions, "exclude-regions", "", "comma-separated regions to exclude")
	set.BoolVar(&options.includeDescendants, "include-descendants", false, "include descendants below the siblings' common parent")
	set.IntVar(&options.parallelism, "parallelism", 8, "concurrent regional/API workers (1-32)")
	set.IntVar(&options.pageSize, "page-size", 1000, "OCI Search page size (1-1000)")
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
	if strings.TrimSpace(options.masterCompartment) == "" {
		return fmt.Errorf("--master-compartment is required")
	}
	if options.operation == "rollback" && strings.TrimSpace(options.rollbackFile) == "" {
		return fmt.Errorf("--rollback-file is required for rollback")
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
	if options.pageSize < 1 || options.pageSize > 1000 {
		return fmt.Errorf("--page-size must be between 1 and 1000")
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
	scope []string,
	regions []string,
	changes []model.Change,
) error {
	if err := report.WriteChanges(paths.CSV, changes); err != nil {
		return err
	}
	return report.WriteSummary(paths.Summary, model.RunSummary{
		Version:               1,
		StartedAt:             started,
		CompletedAt:           time.Now().UTC(),
		ResourceKind:          kind,
		Operation:             options.operation,
		DryRun:                options.dryRun,
		TenancyOCID:           tenancy,
		MasterCompartmentOCID: options.masterCompartment,
		ScopeCompartmentOCIDs: append([]string(nil), scope...),
		Regions:               append([]string(nil), regions...),
		Counts:                report.Counts(changes),
		CSVReport:             paths.CSV,
		RollbackFile:          paths.Rollback,
	})
}

func splitCSV(value string) []string {
	var result []string
	for _, item := range strings.Split(value, ",") {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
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
