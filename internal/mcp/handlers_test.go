package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	mcpgo "github.com/mark3labs/mcp-go/mcp"
	"github.com/snmp161/melisa/internal/collector"

	"github.com/snmp161/melisa/internal/orchestrator"
	"github.com/snmp161/melisa/internal/report"
)

func TestCollectMetricsRejectsInvalidCollectionArguments(t *testing.T) {
	tests := []struct {
		name string
		args map[string]any
		want string
	}{
		{name: "unknown profile", args: map[string]any{"profile": "bogus"}, want: "quick, standard, deep"},
		{name: "unknown focus", args: map[string]any{"focus": "bogus"}, want: "unknown focus area"},
		{name: "zero duration", args: map[string]any{"duration": "0s"}, want: "duration must be positive"},
		{name: "negative duration", args: map[string]any{"duration": "-1s"}, want: "duration must be positive"},
		{name: "malformed duration", args: map[string]any{"duration": "bogus"}, want: "invalid duration"},
		{name: "profile type", args: map[string]any{"profile": 1.0}, want: "profile must be a string"},
		{name: "zero pid", args: map[string]any{"pid": 0.0}, want: "pid must be a positive integer"},
		{name: "negative pid", args: map[string]any{"pid": -1.0}, want: "pid must be a positive integer"},
		{name: "fractional pid", args: map[string]any{"pid": 1.5}, want: "pid must be a positive integer"},
		{name: "pid type", args: map[string]any{"pid": "123"}, want: "pid must be a number"},
		{name: "detail", args: map[string]any{"detail": "everything"}, want: "detail must be one of"},
		{name: "zero event limit", args: map[string]any{"max_events": 0.0}, want: "max_events must be a positive integer"},
		{name: "event limit too large", args: map[string]any{"max_events": 10001.0}, want: "max_events must be a positive integer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := mcpgo.CallToolRequest{}
			request.Params.Arguments = tt.args
			result, err := handleCollectMetrics(context.Background(), request, "test")
			if err != nil {
				t.Fatalf("handleCollectMetrics: %v", err)
			}
			if result == nil || !result.IsError {
				t.Fatalf("result = %+v, want tool error", result)
			}
			content, ok := result.Content[0].(mcpgo.TextContent)
			if !ok || !strings.Contains(content.Text, tt.want) {
				t.Fatalf("content = %+v, want substring %q", result.Content, tt.want)
			}
		})
	}
}

type fakeMCPCollector struct {
	name           string
	category       report.Category
	data           any
	calls          int
	receivedConfig collector.CollectConfig
}

func (c *fakeMCPCollector) Name() string {
	if c.name != "" {
		return c.name
	}
	return "cpu_utilization"
}
func (c *fakeMCPCollector) Category() report.Category {
	if c.category != "" {
		return c.category
	}
	return "cpu"
}
func (*fakeMCPCollector) Available() collector.Availability {
	return collector.Availability{Tier: 1}
}
func (c *fakeMCPCollector) Collect(_ context.Context, cfg collector.CollectConfig) (*report.Result, error) {
	c.calls++
	c.receivedConfig = cfg
	data := c.data
	if data == nil {
		data = &report.CPUData{}
	}
	return &report.Result{Collector: c.Name(), Category: c.Category(), Tier: 1, Data: data}, nil
}

func TestCollectMetricsWithInjectedCollectors(t *testing.T) {
	fake := &fakeMCPCollector{}
	collect := func(ctx context.Context, opts orchestrator.Options) (*report.Report, error) {
		opts.Collectors = []collector.Collector{fake}
		return orchestrator.Collect(ctx, opts)
	}
	request := mcpgo.CallToolRequest{}
	request.Params.Arguments = map[string]any{
		"profile":  "quick",
		"focus":    "network,disk",
		"duration": "2s",
		"detail":   "full",
	}
	result, err := handleCollectMetricsWith(context.Background(), request, "test", collect)
	if err != nil {
		t.Fatalf("handleCollectMetricsWith: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected tool error: %+v", result.Content)
	}
	content, ok := result.Content[0].(mcpgo.TextContent)
	if !ok {
		t.Fatalf("unexpected content type: %T", result.Content[0])
	}
	var reportData report.Report
	if err := json.Unmarshal([]byte(content.Text), &reportData); err != nil {
		t.Fatalf("unmarshal report: %v", err)
	}
	if reportData.Metadata.Duration != "2s" {
		t.Errorf("metadata duration = %q", reportData.Metadata.Duration)
	}
	if len(reportData.Metadata.FocusAreas) != 2 || reportData.Metadata.FocusAreas[0] != "network" || reportData.Metadata.FocusAreas[1] != "disk" {
		t.Errorf("focus areas = %v", reportData.Metadata.FocusAreas)
	}
	if reportData.AIContext == nil {
		t.Fatal("AI prompt was not attached")
	}
	if !fake.receivedConfig.Quiet || fake.receivedConfig.Duration.String() != "2s" {
		t.Errorf("collector config = %+v", fake.receivedConfig)
	}
}
