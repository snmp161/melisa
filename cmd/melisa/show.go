package main

import (
	"fmt"
	"github.com/spf13/cobra"

	"github.com/snmp161/melisa/internal/output"
)

func newShowCmd(deps commandDependencies) *cobra.Command {
	var showFormat, showOutput, flameGraphPath string
	showCmd := &cobra.Command{
		Use:   "show <report.json>",
		Short: "Render a saved report",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if showFormat != "text" && showFormat != "json" {
				return fmt.Errorf("format must be text or json")
			}
			if flameGraphPath == "-" {
				return fmt.Errorf("flamegraph output must be a file path")
			}
			reportData, err := deps.loadReport(args[0])
			if err != nil {
				return err
			}
			if flameGraphPath != "" {
				if err := deps.writeFlameGraph(reportData, flameGraphPath); err != nil {
					return err
				}
			}
			if showFormat == "json" {
				return deps.writeJSON(reportData, showOutput)
			}
			return deps.writeText(reportData, showOutput, output.UseColor(showOutput))
		},
	}
	showCmd.Flags().StringVar(&showFormat, "format", "text", "Output format: text or json")
	showCmd.Flags().StringVarP(&showOutput, "output", "o", "-", "Output file path (- for stdout)")
	showCmd.Flags().StringVar(&flameGraphPath, "flamegraph", "", "Write stack traces as an SVG flame graph")

	return showCmd
}
