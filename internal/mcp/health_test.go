package mcp

import (
	"context"
	"encoding/json"
	"testing"

	mcpgo "github.com/mark3labs/mcp-go/mcp"
	"github.com/snmp161/melisa/internal/collector"

	"github.com/snmp161/melisa/internal/orchestrator"
	"github.com/snmp161/melisa/internal/report"
)

func TestGetHealthUsesExplicitCollectorsAndRealLoadAverage(t *testing.T) {
	cpu := &fakeMCPCollector{data: &report.CPUData{LoadAvg1: 1.25, NumCPUs: 4}}
	container := &fakeMCPCollector{name: "container_info", category: "container"}
	gpu := &fakeMCPCollector{name: "gpu_pcie", category: "gpu"}
	collectors := []collector.Collector{cpu, container, gpu}

	result, err := handleGetHealthWith(context.Background(), mcpgo.CallToolRequest{}, "test", orchestrator.Collect, collectors)
	if err != nil {
		t.Fatalf("handleGetHealthWith: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected health error: %+v", result.Content)
	}
	content, ok := result.Content[0].(mcpgo.TextContent)
	if !ok {
		t.Fatalf("unexpected content type: %T", result.Content[0])
	}
	var summary struct {
		LoadAvg       float64  `json:"load_avg"`
		CPUSaturation *float64 `json:"cpu_saturation"`
	}
	if err := json.Unmarshal([]byte(content.Text), &summary); err != nil {
		t.Fatalf("unmarshal health summary: %v", err)
	}
	if summary.LoadAvg != 1.25 {
		t.Errorf("load_avg = %v, want 1.25", summary.LoadAvg)
	}
	if summary.CPUSaturation == nil {
		t.Fatal("cpu_saturation is missing")
	}
	for name, collector := range map[string]*fakeMCPCollector{
		"cpu": cpu, "container": container, "gpu": gpu,
	} {
		if collector.calls != 1 {
			t.Errorf("%s collector calls = %d, want 1", name, collector.calls)
		}
	}
}
