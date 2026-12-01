package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/snmp161/melisa/internal/collector"
	"github.com/snmp161/melisa/internal/logging"

	"github.com/snmp161/melisa/internal/orchestrator"
	"github.com/snmp161/melisa/internal/report"

	// healthCheckTimeout is the maximum time for a quick health check.
	"github.com/snmp161/melisa/internal/analysis"
)

const healthCheckTimeout = 30 * time.Second

// collectMetricsTimeout is the maximum time for a full profile run.
const collectMetricsTimeout = 5 * time.Minute

// handleGetHealth runs a quick Tier 1 check and returns health score summary.
func handleGetHealth(ctx context.Context, request mcp.CallToolRequest, version string) (*mcp.CallToolResult, error) {
	cfg := collector.DefaultConfig()
	cfg.Profile = "quick"
	return handleGetHealthWith(ctx, request, version, orchestrator.Collect, orchestrator.RegisterCollectors(cfg))
}

func handleGetHealthWith(ctx context.Context, _ mcp.CallToolRequest, version string, collect collectFunc, allCollectors []collector.Collector) (*mcp.CallToolResult, error) {
	ctx, cancel := context.WithTimeout(ctx, healthCheckTimeout)
	defer cancel()

	tier1Names := map[string]bool{
		"system_info":     true,
		"cpu_utilization": true,
		"memory_info":     true,
		"disk_stats":      true,
		"network_stats":   true,
		"process_info":    true,
		"container_info":  true,
		"gpu_pcie":        true,
	}
	var filtered []collector.Collector
	for _, c := range allCollectors {
		if tier1Names[c.Name()] {
			filtered = append(filtered, c)
		}
	}
	if len(filtered) == 0 {
		return errResult("no collectors available"), nil
	}

	reportData, err := collect(ctx, orchestrator.Options{
		Profile:    "quick",
		Duration:   "1s",
		Version:    version,
		Quiet:      true,
		Logger:     logging.New(os.Stderr, true, false),
		Collectors: filtered,
	})
	if err != nil {
		return errResult(fmt.Sprintf("collection failed: %v", err)), nil
	}

	loadAvg := 0.0
	for _, result := range reportData.Categories["cpu"] {
		if cpu, ok := result.Data.(*report.CPUData); ok {
			loadAvg = cpu.LoadAvg1
			break
		}
	}
	cpuSaturation := reportData.Summary.Resources["cpu"].Saturation
	anomalies := reportData.Summary.Anomalies
	if anomalies == nil {
		anomalies = []report.Anomaly{}
	}

	summary := map[string]any{
		"health_score":   reportData.Summary.HealthScore,
		"anomalies":      anomalies,
		"load_avg":       loadAvg,
		"cpu_saturation": cpuSaturation,
		"message":        "System health check complete. Use 'collect_metrics' for detailed diagnostics.",
	}

	jsonData, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return errResult(fmt.Sprintf("json marshal failed: %v", err)), nil
	}
	return newTextResult(string(jsonData)), nil
}

type collectFunc func(context.Context, orchestrator.Options) (*report.Report, error)

// handleCollectMetrics runs a full profile.
func handleCollectMetrics(ctx context.Context, request mcp.CallToolRequest, version string) (*mcp.CallToolResult, error) {
	return handleCollectMetricsWith(ctx, request, version, orchestrator.Collect)
}

func handleCollectMetricsWith(ctx context.Context, request mcp.CallToolRequest, version string, collect collectFunc) (*mcp.CallToolResult, error) {
	ctx, cancel := context.WithTimeout(ctx, collectMetricsTimeout)
	defer cancel()

	args := getArgs(request)
	profile, err := strictStringArg(args, "profile", "quick")
	if err != nil {
		return errResult(err.Error()), nil
	}
	focus, err := strictStringArg(args, "focus", "")
	if err != nil {
		return errResult(err.Error()), nil
	}
	duration, err := strictStringArg(args, "duration", "")
	if err != nil {
		return errResult(err.Error()), nil
	}
	detail, err := strictStringArg(args, "detail", "summary")
	if err != nil {
		return errResult(err.Error()), nil
	}
	if !validDetail(detail) {
		return errResult("detail must be one of summary, errors, events, histograms, stacks, data, ai_prompt, full"), nil
	}
	maxEvents, err := eventLimitArgument(args)
	if err != nil {
		return errResult(err.Error()), nil
	}
	pids, err := pidArgument(args)
	if err != nil {
		return errResult(err.Error()), nil
	}

	opts := orchestrator.Options{
		Profile:    profile,
		Focus:      focus,
		Duration:   duration,
		TargetPIDs: pids,
		Version:    version,
		Quiet:      true,
		Logger:     logging.New(os.Stderr, true, false),
		AIPrompt:   detail == "ai_prompt" || detail == "full",
	}
	reportData, err := collect(ctx, opts)
	if err != nil {
		return errResult(fmt.Sprintf("collection failed: %v", err)), nil
	}
	response, err := responseForDetail(reportData, detail, maxEvents)
	if err != nil {
		return errResult(err.Error()), nil
	}

	jsonData, err := json.Marshal(response)
	if err != nil {
		return errResult(fmt.Sprintf("json marshal failed: %v", err)), nil
	}

	return newTextResult(string(jsonData)), nil
}

// handleExplainAnomaly provides detailed explanation for a specific anomaly metric.
func handleExplainAnomaly(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := getArgs(request)
	anomalyID := stringArg(args, "anomaly_id", "")
	if anomalyID == "" {
		return errResult("anomaly_id is required"), nil
	}

	desc, ok := analysis.AnomalyExplanation(anomalyID)
	if !ok {
		return newTextResult(fmt.Sprintf(
			"No specific explanation for anomaly '%s'. "+
				"General recommendation: check USE metrics (Utilization, Saturation, Errors) "+
				"for the affected subsystem. Run 'collect_metrics' with appropriate focus area.",
			anomalyID,
		)), nil
	}

	return newTextResult(desc), nil
}

// handleListAnomalies returns all known anomaly metric IDs grouped by category.
func handleListAnomalies(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	type entry struct {
		ID       string `json:"id"`
		Category string `json:"category"`
		Brief    string `json:"brief"`
		Legacy   bool   `json:"legacy"`
	}
	catalog := analysis.AnomalyCatalog()
	entries := make([]entry, 0, len(catalog))
	for _, info := range catalog {
		entries = append(entries, entry{ID: info.ID, Category: string(info.Category), Brief: info.Brief, Legacy: info.Legacy})
	}
	jsonData, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return errResult(fmt.Sprintf("json marshal failed: %v", err)), nil
	}
	return newTextResult(string(jsonData)), nil
}

// getArgs safely extracts the arguments map from a CallToolRequest.
// Returns an empty map if Arguments is nil or not a map.
func getArgs(request mcp.CallToolRequest) map[string]any {
	if request.Params.Arguments == nil {
		return map[string]any{}
	}
	args, ok := request.Params.Arguments.(map[string]any)
	if !ok {
		return map[string]any{}
	}
	return args
}

// stringArg extracts a string argument with a default value.
func stringArg(args map[string]any, key, defaultVal string) string {
	val, ok := args[key]
	if !ok || val == nil {
		return defaultVal
	}
	s, ok := val.(string)
	if !ok || s == "" {
		return defaultVal
	}
	return s
}

// newTextResult creates a successful MCP tool result with text content.
func newTextResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			mcp.TextContent{
				Type: "text",
				Text: text,
			},
		},
	}
}

// errResult creates an MCP tool error result (IsError=true).
// This is returned as a tool-level error, not a transport-level JSON-RPC error.
func errResult(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{
			mcp.TextContent{
				Type: "text",
				Text: msg,
			},
		},
	}
}
