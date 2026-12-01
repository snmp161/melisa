// melisa — comprehensive Linux system performance analyzer.
//
// Uses BPF/eBPF tools, procfs/sysfs, and standard utilities to produce
// structured JSON reports optimized for AI-driven diagnostics.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	diffpkg "github.com/snmp161/melisa/internal/diff"
	"github.com/snmp161/melisa/internal/installer"

	"github.com/snmp161/melisa/internal/orchestrator"
	"github.com/snmp161/melisa/internal/output"
	"github.com/snmp161/melisa/internal/readiness"
	"github.com/snmp161/melisa/internal/report"
)

var (
	version = "0.4.1"
	//nolint:gochecknoglobals // GoReleaser sets this build metadata with -X.
	commit = "unknown"
	//nolint:gochecknoglobals // GoReleaser sets this build metadata with -X.
	date = "unknown"
)

type commandDependencies struct {
	collect         func(context.Context, orchestrator.Options) (*report.Report, error)
	writeJSON       func(*report.Report, string) error
	writeText       func(*report.Report, string, bool) error
	writeFlameGraph func(*report.Report, string) error
	loadReport      func(string) (*report.Report, error)
	install         func(bool) error
	capabilities    func(bool, int) error
	diff            func(string, string, string, bool) error
	startMCP        func(context.Context) error
}

func defaultCommandDependencies() commandDependencies {
	return commandDependencies{
		collect:         orchestrator.Collect,
		writeJSON:       output.WriteJSON,
		writeText:       output.WriteTextFile,
		writeFlameGraph: output.WriteFlameGraph,
		loadReport:      diffpkg.LoadReport,
		install: func(dryRun bool) error {
			return (&installer.Installer{DryRun: dryRun}).Run()
		},
		capabilities: func(jsonOutput bool, requiredTier int) error {
			capabilities := readiness.Detect(context.Background())
			if jsonOutput {
				data, err := json.MarshalIndent(capabilities, "", "  ")
				if err != nil {
					return err
				}
				fmt.Println(string(data))
			} else {
				fmt.Print(readiness.FormatText(capabilities))
			}
			if requiredTier > capabilities.AchievableTier {
				return &exitError{code: 1, err: fmt.Errorf("tier %d unavailable (achievable %d)", requiredTier, capabilities.AchievableTier)}
			}
			return nil
		},
		diff: runDiff,
	}
}

func main() {
	if err := newRootCmd(defaultCommandDependencies()).Execute(); err != nil {
		os.Exit(errorExitCode(err))
	}
}

func newRootCmd(deps commandDependencies) *cobra.Command {
	rootCmd := &cobra.Command{
		Use:   "melisa",
		Short: "Comprehensive Linux system performance analyzer",
		Long: fmt.Sprintf(`melisa — single Go binary for Linux performance analysis.

Collects metrics via BPF/eBPF tools (Brendan Gregg's ecosystem),
procfs/sysfs, and standard utilities. Produces structured JSON
reports optimized for AI-driven diagnostics and optimization.

Data collection tiers (automatic fallback):

  Tier 1: 8 collectors — always works, no root needed
    CPU       /proc/stat, loadavg, PSI, CFS scheduler params
    Memory    /proc/meminfo, vmstat (reclaim, compaction, THP), PSI,
              buddy info, NUMA topology with distance matrix
    Disk      /proc/diskstats, scheduler, queue depth, PSI
    Network   /proc/net/dev,snmp,netstat,softnet_stat,sockstat,
              /proc/softirqs, conntrack, ss, ethtool (30+ sysctls)
    Process   top-N by CPU/memory, FD count, cgroup filter
    Container cgroup v1/v2 metrics, K8s/Docker detection
    System    OS, kernel, dmesg, filesystems, block devices
    GPU/PCIe  nvidia-smi, PCI→NUMA mapping, cross-NUMA detection

  Tier 2: 67 BCC tools — runqlat, biolatency, tcpconnlat, etc.
          (needs root + bcc-tools installed)
  Tier 3: Native eBPF (cilium/ebpf) — tcpretrans kprobe
          (needs root + kernel ≥ 5.8 + BTF)

Key diagnostics:
  Network   conntrack, softnet, IRQ distribution, NIC hardware,
            TCP extended (ListenOverflows, ZeroWindow, RcvQDrop),
            UDP RcvbufErrors, accept queue depth, 30+ sysctls
  Memory    page reclaim rates (direct vs kswapd), compaction stalls,
            THP splits, NUMA miss ratio, watermark analysis
  GPU       NVIDIA GPU metrics, PCIe NUMA topology, cross-NUMA alerts

37 anomaly detection rules, health score (0-100), actionable recommendations.
MCP server for interactive diagnostics from Claude Desktop / Cursor.
Schema v%s with structured sub-objects for network, memory, GPU data.`, report.SchemaVersion),
		Version: fmt.Sprintf("%s commit %s date %s", version, commit, date),
	}

	collectCmd := newCollectCmd(deps)

	installCmd := newInstallCmd(deps)
	capabilitiesCmd := newCapabilitiesCmd(deps)

	showCmd := newShowCmd(deps)

	diffCmd := newDiffCmd(deps)

	rootCmd.AddCommand(collectCmd, installCmd, capabilitiesCmd, showCmd, diffCmd, newMCPCmd(deps.startMCP))
	return rootCmd
}
