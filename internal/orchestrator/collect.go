package orchestrator

import (
	"context"
	"fmt"
	"io"

	"github.com/snmp161/melisa/internal/collector"
	"github.com/snmp161/melisa/internal/logging"

	"github.com/snmp161/melisa/internal/analysis"
	"github.com/snmp161/melisa/internal/report"
)

// Options defines one collection request shared by CLI and MCP.
type Options struct {
	Profile               string
	Focus                 string
	Duration              string
	TargetPIDs            []int
	TargetCgroups         []string
	MaxEventsPerCollector int
	Quiet                 bool
	Verbose               bool
	Version               string
	ProcRoot              string
	SysRoot               string
	AIPrompt              bool
	AllowExpensive        bool
	MaxParallel           int
	TimeBudget            string
	HostLockFactory       func() (io.Closer, error)
	Logger                *logging.Logger
	Collectors            []collector.Collector
}

// Collect validates options, selects collectors, runs them, and builds a report.
func Collect(ctx context.Context, opts Options) (*report.Report, error) {
	cfg, collectors, err := prepareConfig(opts)
	if err != nil {
		return nil, err
	}
	reportData, err := New(collectors, cfg).Run(ctx)
	if err != nil {
		return nil, err
	}
	if opts.AIPrompt {
		reportData.AIContext = analysis.GenerateAIPromptWithScope(reportData, opts.TargetPIDs, opts.TargetCgroups)
	}
	return reportData, nil
}

func prepareConfig(opts Options) (collector.CollectConfig, []collector.Collector, error) {
	profile, err := ResolveProfile(opts.Profile)
	if err != nil {
		return collector.CollectConfig{}, nil, err
	}
	focus, err := ParseFocus(opts.Focus)
	if err != nil {
		return collector.CollectConfig{}, nil, err
	}
	normalizedCgroups := make([]string, len(opts.TargetCgroups))
	for i, target := range opts.TargetCgroups {
		normalizedCgroups[i], err = collector.NormalizeCgroupPath(target)
		if err != nil {
			return collector.CollectConfig{}, nil, err
		}
	}
	opts.TargetCgroups = normalizedCgroups
	maxEvents, err := collector.NormalizeMaxEvents(opts.MaxEventsPerCollector)
	if err != nil {
		return collector.CollectConfig{}, nil, err
	}

	cfg := collector.DefaultConfig()
	cfg.Profile = opts.Profile
	cfg.Focus = focus
	cfg.Duration = profile.Duration
	cfg.TargetPIDs = append([]int(nil), opts.TargetPIDs...)
	cfg.TargetCgroups = append([]string(nil), opts.TargetCgroups...)
	cfg.Quiet = opts.Quiet
	cfg.Verbose = opts.Verbose
	cfg.Logger = opts.Logger
	cfg.Version = opts.Version
	cfg.MaxEventsPerCollector = maxEvents
	cfg.AllowExpensive = opts.AllowExpensive
	if opts.MaxParallel < 0 || opts.MaxParallel > 32 {
		return collector.CollectConfig{}, nil, fmt.Errorf("max-parallel must be between 0 and 32 (0 means 2)")
	}
	if opts.MaxParallel != 0 {
		cfg.MaxParallel = opts.MaxParallel
	}
	if opts.TimeBudget != "" {
		cfg.TimeBudget, err = ParseDuration(opts.TimeBudget)
		if err != nil {
			return collector.CollectConfig{}, nil, err
		}
	}
	if opts.ProcRoot != "" {
		cfg.ProcRoot = opts.ProcRoot
	}
	if opts.SysRoot != "" {
		cfg.SysRoot = opts.SysRoot
	}
	if opts.Duration != "" {
		cfg.Duration, err = ParseDuration(opts.Duration)
		if err != nil {
			return collector.CollectConfig{}, nil, err
		}
	}

	collectors := opts.Collectors
	cfg.HostLockFactory = opts.HostLockFactory
	if cfg.HostLockFactory == nil && collectors == nil {
		cfg.HostLockFactory = func() (io.Closer, error) { return acquireHostLock() }
	}
	cfg.ExplicitCollectors = collectors != nil
	if collectors == nil {
		collectors = RegisterCollectors(cfg)
	}
	if len(collectors) == 0 {
		return collector.CollectConfig{}, nil, fmt.Errorf("no collectors available")
	}
	return cfg, collectors, nil
}
