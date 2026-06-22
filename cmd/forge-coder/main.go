// Package main is the forge-coder unified binary.
// It bundles all Forge controller subcommands into a single deployable binary.
// Deploy one binary instead of eight separate containers where operational
// complexity allows it.
//
// Usage: forge-coder <group> <subcommand> [flags]
//
// Groups: governance, identity, boundary, branding, aibridge
package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

const version = "0.1.0"

func main() {
	root := &cobra.Command{
		Use:     "forge-coder",
		Short:   "Forge Coder unified controller binary",
		Version: version,
		Long: `forge-coder bundles all Forge premium-parity controllers into a single
binary. Each subcommand corresponds to a dedicated container in the full
microservices deployment.

Environment variables are read per subcommand (see each --help for details).`,
	}

	root.AddCommand(
		governanceCmd(),
		identityCmd(),
		boundaryCmd(),
		brandingCmd(),
		aibridgeCmd(),
	)

	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
