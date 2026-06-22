// Package main is the forge-governance controller binary.
// It wraps the forge/governance library controllers and exposes them
// as runnable daemons configured entirely from environment variables.
package main

import (
	"os"

	"github.com/spf13/cobra"
)

func main() {
	root := &cobra.Command{
		Use:   "forge-governance",
		Short: "Forge resource governance controller",
		Long: `forge-governance runs resource lifecycle controllers for the Forge distro.
Each subcommand is a standalone daemon configured from environment variables.`,
	}
	root.AddCommand(dormancyCmd(), autostopCmd(), quotaCmd(), enforceUpdatesCmd(), cleanupCmd())
	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}
