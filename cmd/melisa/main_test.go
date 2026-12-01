package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/snmp161/melisa/internal/collector"

	"github.com/snmp161/melisa/internal/orchestrator"
	"github.com/snmp161/melisa/internal/report"
	"github.com/spf13/cobra"
)

type commandCaptures struct {
	options           orchestrator.Options
	receivedConfig    collector.CollectConfig
	collectorCalls    int
	collectCalls      int
	writeCalls        int
	textCalls         int
	textColor         bool
	flameGraphCalls   int
	flameGraphPath    string
	loadPath          string
	outputPath        string
	report            *report.Report
	installCalls      int
	installDryRun     bool
	capabilitiesCalls int
	capabilitiesJSON  bool
	requireTier       int
	diffCalls         int
	diffBaseline      string
	diffCurrent       string
	diffOutput        string
	diffJSON          bool
	mcpCalls          int
	stdout            bytes.Buffer
}

type fakeCommandCollector struct {
	captures *commandCaptures
}

func (*fakeCommandCollector) Name() string              { return "cpu_utilization" }
func (*fakeCommandCollector) Category() report.Category { return "cpu" }
func (*fakeCommandCollector) Available() collector.Availability {
	return collector.Availability{Tier: 1}
}
func (c *fakeCommandCollector) Collect(_ context.Context, cfg collector.CollectConfig) (*report.Result, error) {
	c.captures.collectorCalls++
	c.captures.receivedConfig = cfg
	return &report.Result{Collector: c.Name(), Category: c.Category(), Tier: 1, Data: &report.CPUData{}}, nil
}

func newTestRootCmd() (*cobra.Command, *commandCaptures) {
	captures := &commandCaptures{}
	deps := commandDependencies{
		collect: func(ctx context.Context, opts orchestrator.Options) (*report.Report, error) {
			captures.collectCalls++
			captures.options = opts
			opts.Collectors = []collector.Collector{&fakeCommandCollector{captures: captures}}
			return orchestrator.Collect(ctx, opts)
		},
		writeJSON: func(reportData *report.Report, path string) error {
			captures.writeCalls++
			captures.report = reportData
			captures.outputPath = path
			return nil
		},
		writeText: func(reportData *report.Report, path string, color bool) error {
			captures.textCalls++
			captures.report = reportData
			captures.outputPath = path
			captures.textColor = color
			return nil
		},
		writeFlameGraph: func(_ *report.Report, path string) error {
			captures.flameGraphCalls++
			captures.flameGraphPath = path
			return nil
		},
		loadReport: func(path string) (*report.Report, error) {
			captures.loadPath = path
			return &report.Report{Metadata: report.Metadata{Hostname: "saved-host"}}, nil
		},
		install: func(dryRun bool) error {
			captures.installCalls++
			captures.installDryRun = dryRun
			return nil
		},
		capabilities: func(jsonOutput bool, tier int) error {
			captures.capabilitiesCalls++
			captures.capabilitiesJSON = jsonOutput
			captures.requireTier = tier
			return nil
		},
		diff: func(baseline, current, output string, jsonStdout bool) error {
			captures.diffCalls++
			captures.diffBaseline = baseline
			captures.diffCurrent = current
			captures.diffOutput = output
			captures.diffJSON = jsonStdout
			return nil
		},
		startMCP: func(context.Context) error {
			captures.mcpCalls++
			return nil
		},
	}
	cmd := newRootCmd(deps)
	cmd.SetOut(&captures.stdout)
	cmd.SetErr(&captures.stdout)
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	return cmd, captures
}

func TestCLIProfileSetsCorrectDuration(t *testing.T) {
	tests := []struct {
		profile string
		want    time.Duration
	}{
		{profile: "quick", want: 10 * time.Second},
		{profile: "standard", want: 30 * time.Second},
		{profile: "deep", want: 60 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.profile, func(t *testing.T) {
			cmd, captures := newTestRootCmd()
			cmd.SetArgs([]string{"collect", "--profile", tt.profile})
			if err := cmd.Execute(); err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if captures.receivedConfig.Profile != tt.profile || captures.receivedConfig.Duration != tt.want {
				t.Fatalf("config = profile %q, duration %v; want %q, %v", captures.receivedConfig.Profile, captures.receivedConfig.Duration, tt.profile, tt.want)
			}
		})
	}
}

func TestCLICollectFlagsReachCollectionAndWriter(t *testing.T) {
	cmd, captures := newTestRootCmd()
	cmd.SetArgs([]string{
		"collect",
		"--profile", "quick",
		"--focus", "network,disk",
		"--output", "result.json",
		"--ai-prompt",
		"--duration", "15s",
		"--pid", "1234",
		"--cgroup", "/docker/abc",
		"--max-events", "500",
		"--quiet",
		"--verbose",
	})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	cfg := captures.receivedConfig
	if cfg.Duration != 15*time.Second {
		t.Errorf("duration = %v, want 15s", cfg.Duration)
	}
	if !slices.Equal(cfg.Focus, []string{"network", "disk"}) {
		t.Errorf("focus = %v", cfg.Focus)
	}
	if !slices.Equal(cfg.TargetPIDs, []int{1234}) {
		t.Errorf("PIDs = %v", cfg.TargetPIDs)
	}
	if !slices.Equal(cfg.TargetCgroups, []string{"/docker/abc"}) {
		t.Errorf("cgroups = %v", cfg.TargetCgroups)
	}
	if cfg.MaxEventsPerCollector != 500 {
		t.Errorf("max events = %d, want 500", cfg.MaxEventsPerCollector)
	}
	if !cfg.Quiet || !cfg.Verbose {
		t.Errorf("quiet=%v verbose=%v, want both true", cfg.Quiet, cfg.Verbose)
	}
	if captures.outputPath != "result.json" || captures.writeCalls != 1 {
		t.Errorf("output path = %q, write calls = %d", captures.outputPath, captures.writeCalls)
	}
	if captures.report == nil || captures.report.AIContext == nil {
		t.Fatal("AI prompt was not attached to the collected report")
	}
}

func TestCLICollectDefaults(t *testing.T) {
	cmd, captures := newTestRootCmd()
	cmd.SetArgs([]string{"collect"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	cfg := captures.receivedConfig
	if cfg.Profile != "standard" || cfg.Duration != 30*time.Second {
		t.Errorf("defaults = profile %q duration %v", cfg.Profile, cfg.Duration)
	}
	if cfg.MaxEventsPerCollector != 1000 {
		t.Errorf("max events = %d, want 1000", cfg.MaxEventsPerCollector)
	}
	if cfg.TargetPIDs != nil || cfg.TargetCgroups != nil || cfg.Focus != nil {
		t.Errorf("unexpected default filters: %+v", cfg)
	}
	if captures.outputPath != "-" {
		t.Errorf("output = %q, want stdout", captures.outputPath)
	}
}

func TestCLIRejectsInvalidCollectionArguments(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "profile", args: []string{"collect", "--profile", "bogus"}, want: "unknown profile"},
		{name: "focus", args: []string{"collect", "--focus", "bogus"}, want: "unknown focus area"},
		{name: "zero duration", args: []string{"collect", "--duration", "0s"}, want: "duration must be positive"},
		{name: "negative duration", args: []string{"collect", "--duration", "-1s"}, want: "duration must be positive"},
		{name: "malformed duration", args: []string{"collect", "--duration", "bogus"}, want: "invalid duration"},
		{name: "cgroup parent", args: []string{"collect", "--cgroup", "../etc"}, want: "parent-directory"},
		{name: "cgroup outside", args: []string{"collect", "--cgroup", "/etc/passwd"}, want: "outside /sys/fs/cgroup"},
		{name: "negative max events", args: []string{"collect", "--max-events", "-1"}, want: "max-events must be between"},
		{name: "max events too large", args: []string{"collect", "--max-events", "100001"}, want: "max-events must be between"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd, captures := newTestRootCmd()
			cmd.SetArgs(tt.args)
			err := cmd.Execute()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Execute error = %v, want substring %q", err, tt.want)
			}
			if captures.collectorCalls != 0 || captures.writeCalls != 0 {
				t.Fatalf("collection or writer called for invalid input: %+v", captures)
			}
		})
	}
}

func TestCLIPprofFlag(t *testing.T) {
	cmd, captures := newTestRootCmd()
	path := filepath.Join(t.TempDir(), "cpu.prof")
	cmd.SetArgs([]string{"collect", "--pprof", path})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat pprof: %v", err)
	}
	if info.Size() == 0 {
		t.Fatal("pprof file is empty")
	}
	if captures.collectCalls != 1 {
		t.Fatalf("collect calls = %d", captures.collectCalls)
	}
}

func TestCLIInstall(t *testing.T) {
	for _, tt := range []struct {
		name   string
		args   []string
		dryRun bool
	}{
		{name: "default", args: []string{"install"}},
		{name: "dry run", args: []string{"install", "--dry-run"}, dryRun: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cmd, captures := newTestRootCmd()
			cmd.SetArgs(tt.args)
			if err := cmd.Execute(); err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if captures.installCalls != 1 || captures.installDryRun != tt.dryRun {
				t.Fatalf("install calls = %d, dry run = %v", captures.installCalls, captures.installDryRun)
			}
		})
	}
}

func TestCLICapabilities(t *testing.T) {
	cmd, captures := newTestRootCmd()
	cmd.SetArgs([]string{"capabilities"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if captures.capabilitiesCalls != 1 {
		t.Fatalf("capabilities calls = %d", captures.capabilitiesCalls)
	}
}

func TestCLIDiff(t *testing.T) {
	cmd, captures := newTestRootCmd()
	cmd.SetArgs([]string{"diff", "before.json", "after.json", "--output", "diff.json", "--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if captures.diffCalls != 1 || captures.diffBaseline != "before.json" || captures.diffCurrent != "after.json" || captures.diffOutput != "diff.json" || !captures.diffJSON {
		t.Fatalf("unexpected diff call: %+v", captures)
	}

	cmd, captures = newTestRootCmd()
	cmd.SetArgs([]string{"diff", "before.json"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("diff accepted one input file")
	}
	if captures.diffCalls != 0 {
		t.Fatal("diff ran with invalid arguments")
	}
}

func TestCLIMCP(t *testing.T) {
	cmd, captures := newTestRootCmd()
	cmd.SetArgs([]string{"mcp"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if captures.mcpCalls != 1 {
		t.Fatalf("MCP calls = %d", captures.mcpCalls)
	}
}

func TestCLIHelpListsEverySubcommand(t *testing.T) {
	cmd, captures := newTestRootCmd()
	cmd.SetArgs([]string{"--help"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	for _, name := range []string{"collect", "install", "capabilities", "diff", "mcp"} {
		if !strings.Contains(captures.stdout.String(), name) {
			t.Errorf("help does not mention %q", name)
		}
	}
}

func TestCLIVersion(t *testing.T) {
	cmd, captures := newTestRootCmd()
	cmd.SetArgs([]string{"--version"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	for _, expected := range []string{version, "commit " + commit, "date " + date} {
		if !strings.Contains(captures.stdout.String(), expected) {
			t.Errorf("version output = %q, missing %q", captures.stdout.String(), expected)
		}
	}
}

func TestCLIPropagatesCollectionErrors(t *testing.T) {
	captures := &commandCaptures{}
	want := errors.New("collection failed")
	deps := commandDependencies{
		collect: func(context.Context, orchestrator.Options) (*report.Report, error) {
			captures.collectCalls++
			return nil, want
		},
		writeJSON: func(*report.Report, string) error {
			captures.writeCalls++
			return nil
		},
	}
	cmd := newRootCmd(deps)
	cmd.SetArgs([]string{"collect"})
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	if err := cmd.Execute(); !errors.Is(err, want) {
		t.Fatalf("Execute error = %v, want %v", err, want)
	}
	if captures.writeCalls != 0 {
		t.Fatal("writer called after collection failure")
	}
}

func TestCLIAcceptsAbsoluteCgroupForms(t *testing.T) {
	for _, tt := range []struct {
		name string
		path string
	}{
		{name: "v2", path: "/sys/fs/cgroup/system.slice/nginx.service"},
		{name: "v1 cpu", path: "/sys/fs/cgroup/cpu/system.slice/nginx.service"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cmd, captures := newTestRootCmd()
			cmd.SetArgs([]string{"collect", "--cgroup", tt.path})
			if err := cmd.Execute(); err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if !slices.Equal(captures.receivedConfig.TargetCgroups, []string{"/system.slice/nginx.service"}) {
				t.Fatalf("cgroups = %v", captures.receivedConfig.TargetCgroups)
			}
		})
	}
}

func TestCLICollectTextFormat(t *testing.T) {
	cmd, captures := newTestRootCmd()
	cmd.SetArgs([]string{"collect", "--format", "text", "-o", "summary.txt"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if captures.textCalls != 1 || captures.writeCalls != 0 || captures.outputPath != "summary.txt" {
		t.Fatalf("output calls = text:%d json:%d path:%q", captures.textCalls, captures.writeCalls, captures.outputPath)
	}
}

func TestCLIRejectsInvalidFormatBeforeCollection(t *testing.T) {
	cmd, captures := newTestRootCmd()
	cmd.SetArgs([]string{"collect", "--format", "yaml"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("invalid format was accepted")
	}
	if captures.collectCalls != 0 {
		t.Fatal("collection ran with invalid format")
	}
}

func TestCLIShow(t *testing.T) {
	cmd, captures := newTestRootCmd()
	cmd.SetArgs([]string{"show", "saved.json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if captures.loadPath != "saved.json" || captures.textCalls != 1 || captures.writeCalls != 0 {
		t.Fatalf("show calls = load:%q text:%d json:%d", captures.loadPath, captures.textCalls, captures.writeCalls)
	}
	if captures.report.Metadata.Hostname != "saved-host" {
		t.Fatalf("loaded report = %+v", captures.report)
	}
}

func TestCLIShowFlameGraph(t *testing.T) {
	cmd, captures := newTestRootCmd()
	cmd.SetArgs([]string{"show", "saved.json", "--flamegraph", "stacks.svg"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if captures.flameGraphCalls != 1 || captures.flameGraphPath != "stacks.svg" || captures.textCalls != 1 {
		t.Fatalf("flame graph calls = %d path %q text calls = %d", captures.flameGraphCalls, captures.flameGraphPath, captures.textCalls)
	}

	cmd, captures = newTestRootCmd()
	cmd.SetArgs([]string{"show", "saved.json", "--flamegraph", "-"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("flamegraph accepted stdout")
	}
	if captures.loadPath != "" {
		t.Fatal("report loaded for invalid flamegraph destination")
	}
}

func TestCLIShowJSON(t *testing.T) {
	cmd, captures := newTestRootCmd()
	cmd.SetArgs([]string{"show", "saved.json", "--format", "json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if captures.writeCalls != 1 || captures.textCalls != 0 {
		t.Fatalf("show calls = text:%d json:%d", captures.textCalls, captures.writeCalls)
	}
}
