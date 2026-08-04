package main

import (
	"context"
	"fmt"
	"os"

	"github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/cli"
	"github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/manager"
	ociruntime "github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/oci"
	"github.com/eugsim1/oci-multiregion-resource-tag-governance/resources/autonomousdatabase"
)

func main() {
	err := cli.RunResource(context.Background(), "adb-tag-manager", os.Args[1:], os.Stdout, os.Stderr,
		func(runtime *ociruntime.Runtime) manager.Adapter { return autonomousdatabase.New(runtime) })
	if err != nil && !cli.IsHelp(err) {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
