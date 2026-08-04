package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/namespaces"
	ociruntime "github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/oci"
)

func RunNamespace(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	var operation, namespaceFile, authMode, configFile, profile, region string
	var confirmTenancy, outputDirectory string
	var dryRun, execute, allowCascade bool
	set := flag.NewFlagSet("namespace-manager", flag.ContinueOnError)
	set.SetOutput(stderr)
	set.StringVar(&operation, "operation", "create", "create, update, or delete")
	set.StringVar(&namespaceFile, "namespace-file", "config/tag-namespaces.yaml", "namespace YAML file")
	set.BoolVar(&dryRun, "dry-run", true, "plan and report without changing OCI")
	set.BoolVar(&execute, "execute", false, "required together with --dry-run=false")
	set.BoolVar(&allowCascade, "allow-cascade-delete", false, "required for namespace deletion")
	set.StringVar(&confirmTenancy, "confirm-tenancy", "", "authenticated tenancy OCID; required for execution")
	set.StringVar(&authMode, "auth", "config_file", "config_file or instance_principal")
	set.StringVar(&configFile, "config-file", "~/.oci/config", "OCI CLI/API-key config path")
	set.StringVar(&profile, "profile", "DEFAULT", "OCI config profile")
	set.StringVar(&region, "region", "", "bootstrap region override; IAM uses the home region")
	set.StringVar(&outputDirectory, "output-dir", "reports", "root directory for timestamped reports")
	if err := set.Parse(args); err != nil {
		return err
	}
	if set.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments: %s", strings.Join(set.Args(), " "))
	}
	if operation != "create" && operation != "update" && operation != "delete" {
		return fmt.Errorf("--operation must be create, update, or delete")
	}
	if !dryRun && !execute {
		return fmt.Errorf("execution requires both --dry-run=false and --execute")
	}
	if execute && dryRun {
		return fmt.Errorf("--execute requires --dry-run=false")
	}
	if operation == "delete" && !dryRun && !allowCascade {
		return fmt.Errorf("namespace deletion requires --allow-cascade-delete")
	}

	config, err := namespaces.LoadConfig(namespaceFile)
	if err != nil {
		return err
	}
	runtime, err := ociruntime.NewRuntime(ctx, ociruntime.AuthOptions{
		Mode: authMode, ConfigFile: expandHome(configFile), Profile: profile, Region: region,
	})
	if err != nil {
		return err
	}
	if !dryRun && confirmTenancy != runtime.TenancyOCID() {
		return fmt.Errorf("--confirm-tenancy must exactly match the authenticated tenancy OCID %s", runtime.TenancyOCID())
	}
	started := time.Now().UTC()
	changes, applyErr := namespaces.Apply(ctx, namespaces.NewOCIAPI(runtime), config, namespaces.ApplyOptions{
		Operation: operation, DryRun: dryRun, TenancyOCID: runtime.TenancyOCID(), AllowCascadeDelete: allowCascade,
	})
	paths, reportErr := namespaces.WriteReports(outputDirectory, started, namespaces.ReportDocument{
		Version: 1, StartedAt: started, CompletedAt: time.Now().UTC(), TenancyOCID: runtime.TenancyOCID(),
		Operation: operation, DryRun: dryRun, Changes: changes,
	})
	if reportErr != nil {
		return reportErr
	}
	fmt.Fprintf(stdout, "Operation: %s\nDry run: %t\nNamespaces: %d\nCSV report: %s\nJSON report: %s\n",
		operation, dryRun, len(changes), paths.CSV, paths.JSON)
	return applyErr
}
