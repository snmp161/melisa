package bcc

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/snmp161/melisa/internal/collector"
	"github.com/snmp161/melisa/internal/executor"
	"github.com/snmp161/melisa/internal/report"
)

// BCCCollector adapts an executor.Executor to the Collector interface.
type BCCCollector struct {
	toolName        string
	category        report.Category
	executor        executor.Executor
	checkPrivileges func() error
}

// NewBCCCollector creates a new collector for a specific BCC tool.
func NewBCCCollector(toolName string, exec executor.Executor) (*BCCCollector, error) {
	spec, ok := Registry()[toolName]
	if !ok {
		return nil, fmt.Errorf("unknown BCC tool: %s", toolName)
	}

	return &BCCCollector{
		toolName:        toolName,
		category:        spec.Category,
		executor:        exec,
		checkPrivileges: collector.CheckBPFAccess,
	}, nil
}

func (c *BCCCollector) Name() string {
	return c.toolName
}

func (c *BCCCollector) Category() report.Category {
	return c.category
}

func (c *BCCCollector) Available() collector.Availability {
	if !c.executor.Available(c.toolName) {
		return collector.Availability{
			Tier:   0,
			Reason: fmt.Sprintf("BCC tool '%s' not found", c.toolName),
		}
	}
	if err := c.checkPrivileges(); err != nil {
		return collector.Availability{Tier: 0, Reason: "eBPF privileges unavailable: " + err.Error()}
	}
	return collector.Availability{Tier: 2}
}

func (c *BCCCollector) Collect(ctx context.Context, cfg collector.CollectConfig) (*report.Result, error) {
	spec, ok := Registry()[c.toolName]
	if !ok {
		return nil, fmt.Errorf("tool %s not in registry", c.toolName)
	}
	maxEvents, err := collector.NormalizeMaxEvents(cfg.MaxEventsPerCollector)
	if err != nil {
		return nil, err
	}

	// Determine duration
	duration := cfg.Duration
	// Some tools need a minimum duration
	if duration < 5*time.Second && (c.toolName == toolProfile || c.toolName == toolOffCPUTime) {
		duration = 5 * time.Second
	}

	// Create a sub-context with the tool's own deadline.
	// This ensures event-tracing tools (oomkill, opensnoop, etc.) that don't
	// accept a duration argument are killed after the collection period,
	// rather than waiting for the orchestrator's full timeout buffer.
	toolCtx, toolCancel := context.WithTimeout(ctx, duration+30*time.Second)
	defer toolCancel()
	toolCtx = executor.WithPIDTracker(toolCtx, cfg.PIDTracker)

	// Build arguments
	args := spec.BuildArgs(duration)

	// Inject PID filter for tools that support it
	if spec.PIDFlag != "" && len(cfg.TargetPIDs) > 0 {
		pidArgs := []string{spec.PIDFlag, strconv.Itoa(cfg.TargetPIDs[0])}
		args = append(pidArgs, args...)
	}

	// Run executor
	raw, err := c.executor.Run(toolCtx, c.toolName, args, duration)
	if err != nil {
		return nil, err
	}

	if raw == nil {
		return nil, fmt.Errorf("executor returned no output for %s", c.toolName)
	}

	failure := ""
	if !raw.StoppedByContext && raw.ExitCode != 0 {
		failure = classifyToolFailure(raw)
	}

	if spec.Parser == nil {
		return nil, fmt.Errorf("no parser defined for %s", c.toolName)
	}

	result, parseErr := spec.Parser(raw.Stdout, maxEvents)
	if parseErr == nil && result == nil {
		parseErr = fmt.Errorf("parser returned no result")
	}
	if result == nil {
		result = &report.Result{}
	}
	if failure != "" {
		result.Errors = append(result.Errors, failure)
	}
	if parseErr != nil {
		result.Errors = append(result.Errors, boundedToolError("parse output: "+parseErr.Error()))
	}

	end := time.Now()
	result.Collector = c.toolName
	result.Category = c.category
	result.Tier = 2
	result.StartTime = end.Add(-raw.Duration)
	result.EndTime = end
	if raw.Truncated {
		result.Truncated = true
		result.Errors = append(result.Errors, "BCC output was truncated; results are partial")
	}

	// Filter self-generated events from tabular output
	tracker := cfg.PIDTracker
	if tracker != nil && len(result.Events) > 0 {
		filtered := make([]report.Event, 0, len(result.Events))
		for _, ev := range result.Events {
			if ev.PID != 0 && tracker.IsOwnPID(ev.PID) {
				continue
			}
			filtered = append(filtered, ev)
		}
		result.Events = filtered
	}

	// Apply the configured event limit after parsing and self-event filtering.
	if len(result.Events) > maxEvents {
		result.Events = result.Events[:maxEvents]
		result.Truncated = true
	}

	return result, nil
}
