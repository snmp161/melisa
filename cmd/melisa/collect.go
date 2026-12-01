package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/snmp161/melisa/internal/logging"
	"github.com/snmp161/melisa/internal/orchestrator"
	"github.com/snmp161/melisa/internal/output"
	"github.com/snmp161/melisa/internal/report"
)

func newCollectCmd(deps commandDependencies) *cobra.Command {
	// --- collect command ---
	var (
		collectProfile   string
		collectFocus     string
		collectOutput    string
		collectFormat    string
		collectFailOn    string
		collectNagios    bool
		collectExpensive bool
		collectMaxPar    int
		collectTimeLimit string
		collectDryRun    bool
		collectAIPrompt  bool
		collectDuration  string
		collectPID       int
		collectCgroup    string
		collectMaxEvents int
		collectQuiet     bool
		collectVerbose   bool
		collectPprof     string
	)

	collectCmd := &cobra.Command{
		Use:   "collect",
		Short: "Collect system performance metrics",
		Long: `Run all available collectors and produce a structured JSON report.

Collectors run in two phases to avoid observer effect:
  Phase 1: Tier 1 (procfs/sysfs) — CPU, memory, disk, network, process, container
  Phase 2: Tier 2/3 (BCC/eBPF) — histograms, events, stack traces

Network collector includes deep diagnostics:
  conntrack, softnet stats, IRQ distribution, NIC hardware details,
  TCP extended counters (ListenOverflows, PruneCalled, etc.)

Profiles: quick (10s), standard (30s), deep (60s)

Examples:
  melisa collect --profile quick -o report.json
  melisa collect --profile standard --focus network -o net.json
  melisa collect --profile deep --pid 12345 -o app.json`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if collectFormat != "json" && collectFormat != "text" {
				return fmt.Errorf("format must be json or text")
			}
			if collectFailOn != "" && collectFailOn != string(report.SeverityWarning) && collectFailOn != string(report.SeverityCritical) {
				return fmt.Errorf("fail-on must be warning or critical")
			}
			if collectPprof != "" {
				stop, err := startCPUProfile(collectPprof)
				if err != nil {
					return err
				}
				defer stop()
			}

			opts := orchestrator.Options{
				Profile:               collectProfile,
				Focus:                 collectFocus,
				Duration:              collectDuration,
				Quiet:                 collectQuiet,
				Verbose:               collectVerbose,
				Version:               version,
				AIPrompt:              collectAIPrompt,
				Logger:                logging.New(os.Stderr, collectQuiet, collectVerbose),
				MaxEventsPerCollector: collectMaxEvents,
				AllowExpensive:        collectExpensive,
				MaxParallel:           collectMaxPar,
				TimeBudget:            collectTimeLimit,
			}
			if collectPID > 0 {
				opts.TargetPIDs = []int{collectPID}
			}
			if collectCgroup != "" {
				opts.TargetCgroups = []string{collectCgroup}
			}

			if collectDryRun {
				plan, err := orchestrator.Preview(cmd.Context(), opts)
				if err != nil {
					return err
				}
				return output.WritePlanFile(plan, collectOutput, collectFormat)
			}

			reportData, err := deps.collect(cmd.Context(), opts)
			outcomeErr := collectionExitError(reportData, err, collectFailOn, collectNagios)
			if err != nil {
				return outcomeErr
			}
			if collectFormat == "text" {
				if err := deps.writeText(reportData, collectOutput, output.UseColor(collectOutput)); err != nil {
					return err
				}
			} else if err := deps.writeJSON(reportData, collectOutput); err != nil {
				return err
			}
			return outcomeErr
		},
	}

	collectCmd.Flags().StringVarP(&collectProfile, "profile", "p", "standard", "Collection profile: quick, standard, deep")
	collectCmd.Flags().StringVarP(&collectFocus, "focus", "f", "", "Focus areas: cpu,memory,disk,network,process,container,stacks,all (comma-separated)")
	collectCmd.Flags().StringVarP(&collectOutput, "output", "o", "-", "Output file path (- for stdout)")
	collectCmd.Flags().StringVar(&collectFormat, "format", "json", "Output format: json or text")
	collectCmd.Flags().StringVar(&collectFailOn, "fail-on", "", "Return a failure status for warning or critical anomalies")
	collectCmd.Flags().BoolVar(&collectNagios, "nagios", false, "Use Nagios-compatible exit codes with --fail-on")
	collectCmd.Flags().BoolVar(&collectAIPrompt, "ai-prompt", false, "Include AI analysis prompt in output")
	collectCmd.Flags().StringVar(&collectDuration, "duration", "", "Positive duration override (e.g. 15s, 1m)")
	collectCmd.Flags().IntVar(&collectPID, "pid", 0, "Filter to specific PID")
	collectCmd.Flags().StringVar(&collectCgroup, "cgroup", "", "Filter to a relative or absolute v1/v2 cgroup path, e.g. /system.slice/nginx.service")
	collectCmd.Flags().IntVar(&collectMaxEvents, "max-events", 1000, "Max events per collector (0=1000, max 100000)")
	collectCmd.Flags().BoolVar(&collectExpensive, "allow-expensive", false, "Include expensive tracers and run them during host pressure")
	collectCmd.Flags().IntVar(&collectMaxPar, "max-parallel", 2, "Maximum concurrent Tier 2/3 tools (0=2, max 32)")
	collectCmd.Flags().StringVar(&collectTimeLimit, "time-budget", "", "Total collection time budget (e.g. 45s)")
	collectCmd.Flags().BoolVar(&collectDryRun, "dry-run", false, "Preview selected collectors, arguments, and skips without running them")
	collectCmd.Flags().BoolVarP(&collectQuiet, "quiet", "q", false, "Suppress progress output")
	collectCmd.Flags().BoolVarP(&collectVerbose, "verbose", "v", false, "Enable debug logging")
	collectCmd.Flags().StringVar(&collectPprof, "pprof", "", "Write CPU profile to file (e.g. melisa_cpu.prof)")
	return collectCmd
}
