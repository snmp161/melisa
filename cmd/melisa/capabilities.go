package main

import (
	"fmt"
	"github.com/spf13/cobra"
)

func newCapabilitiesCmd(deps commandDependencies) *cobra.Command {
	// --- capabilities command ---
	var capabilitiesJSON bool
	var requiredTier int
	capabilitiesCmd := &cobra.Command{
		Use:   "capabilities",
		Short: "Show available tools and system capabilities",
		RunE: func(_ *cobra.Command, _ []string) error {
			if requiredTier < 0 || requiredTier > 3 {
				return fmt.Errorf("require-tier must be between 0 and 3")
			}
			return deps.capabilities(capabilitiesJSON, requiredTier)
		},
	}
	capabilitiesCmd.Flags().BoolVar(&capabilitiesJSON, "json", false, "Write capabilities as JSON")
	capabilitiesCmd.Flags().IntVar(&requiredTier, "require-tier", 0, "Fail when this tier (1-3) is unavailable")

	return capabilitiesCmd
}
