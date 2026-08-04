package main

import (
	"context"
	"fmt"
	"os"

	"github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/cli"
)

func main() {
	if err := cli.RunNamespace(context.Background(), os.Args[1:], os.Stdout, os.Stderr); err != nil && !cli.IsHelp(err) {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
