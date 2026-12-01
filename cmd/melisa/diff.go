package main

import (
	"encoding/json"
	"fmt"
	"github.com/spf13/cobra"
	"os"

	diffpkg "github.com/snmp161/melisa/internal/diff"
)

func newDiffCmd(deps commandDependencies) *cobra.Command {
	// --- diff command ---
	var (
		diffOutput string
		diffJSON   bool
	)

	diffCmd := &cobra.Command{
		Use:   "diff <baseline.json> <current.json>",
		Short: "Compare two melisa reports",
		Long:  "Produce a diff report showing USE deltas, new/resolved anomalies, histogram changes.",
		Args:  cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			return deps.diff(args[0], args[1], diffOutput, diffJSON)
		},
	}
	diffCmd.Flags().StringVarP(&diffOutput, "output", "o", "-", "Output diff file path")
	diffCmd.Flags().BoolVar(&diffJSON, "json", false, "Write JSON diff to stdout")

	return diffCmd
}

// runDiff handles the `diff` command.
func runDiff(baselinePath, currentPath, outputPath string, jsonStdout bool) error {
	baseline, err := diffpkg.LoadReport(baselinePath)
	if err != nil {
		return fmt.Errorf("load baseline: %w", err)
	}
	current, err := diffpkg.LoadReport(currentPath)
	if err != nil {
		return fmt.Errorf("load current: %w", err)
	}

	result := diffpkg.Compare(baseline, current)

	if outputPath == "-" {
		if jsonStdout {
			data, err := json.MarshalIndent(result, "", "  ")
			if err != nil {
				return err
			}
			fmt.Println(string(data))
		} else {
			fmt.Print(diffpkg.FormatDiff(result))
		}
	} else {
		// Write JSON diff
		data, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			return err
		}
		// #nosec G306 -- preserve the established diff output permissions.
		return os.WriteFile(outputPath, data, 0644)
	}
	return nil
}
