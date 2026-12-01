package main

import (
	"github.com/spf13/cobra"
)

func newInstallCmd(deps commandDependencies) *cobra.Command {
	// --- install command ---
	var installDryRun bool

	installCmd := &cobra.Command{
		Use:   "install",
		Short: "Install BPF tools and dependencies",
		Long:  "Detect the Linux distribution and install bcc-tools, bpftrace, perf, FlameGraph.",
		RunE: func(_ *cobra.Command, _ []string) error {
			return deps.install(installDryRun)
		},
	}
	installCmd.Flags().BoolVar(&installDryRun, "dry-run", false, "Show what would be installed")

	return installCmd
}
