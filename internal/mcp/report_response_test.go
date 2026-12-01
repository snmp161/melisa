package mcp

import (
	"context"
	"encoding/json"
	"testing"

	mcpgo "github.com/mark3labs/mcp-go/mcp"

	"github.com/snmp161/melisa/internal/orchestrator"
	"github.com/snmp161/melisa/internal/report"
)

func detailTestReport() *report.Report {
	return &report.Report{
		Metadata: report.Metadata{Duration: "2s"},
		Categories: map[string][]report.Result{
			"cpu": {{
				Collector: "test", Category: "cpu", Tier: 1,
				Data: &report.CPUData{}, Errors: []string{"partial failure"},
				Events:     []report.Event{{PID: 1}, {PID: 2}},
				Histograms: []report.Histogram{{Name: "latency"}},
				Stacks:     []report.StackTrace{{Stack: "main", Count: 1}},
			}},
		},
		Summary: report.Summary{
			HealthScore:     80,
			Anomalies:       []report.Anomaly{},
			Resources:       map[string]report.USEMetric{},
			Recommendations: []report.Recommendation{{Title: "review"}},
		},
		AIContext: &report.AIContext{},
	}
}

func callDetailHandler(t *testing.T, args map[string]any, reportData *report.Report) []byte {
	t.Helper()
	collect := func(context.Context, orchestrator.Options) (*report.Report, error) {
		return reportData, nil
	}
	request := mcpgo.CallToolRequest{}
	request.Params.Arguments = args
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
	return []byte(content.Text)
}

func TestCollectMetricsDefaultsToSummary(t *testing.T) {
	data := callDetailHandler(t, map[string]any{}, detailTestReport())
	var response map[string]json.RawMessage
	if err := json.Unmarshal(data, &response); err != nil {
		t.Fatalf("unmarshal summary: %v", err)
	}
	for _, key := range []string{"metadata", "summary", "collector_errors", "message"} {
		if _, ok := response[key]; !ok {
			t.Errorf("summary is missing %q", key)
		}
	}
	for _, key := range []string{"categories", "events", "ai_context"} {
		if _, ok := response[key]; ok {
			t.Errorf("summary unexpectedly contains %q", key)
		}
	}
	var errors []collectorError
	if err := json.Unmarshal(response["collector_errors"], &errors); err != nil {
		t.Fatalf("unmarshal collector errors: %v", err)
	}
	if len(errors) != 1 || errors[0].Errors[0] != "partial failure" {
		t.Fatalf("collector errors = %+v", errors)
	}
}

func TestCollectMetricsEventDetailHonorsLimit(t *testing.T) {
	data := callDetailHandler(t, map[string]any{"detail": "events", "max_events": 1.0}, detailTestReport())
	var response detailResponse
	if err := json.Unmarshal(data, &response); err != nil {
		t.Fatalf("unmarshal event response: %v", err)
	}
	if len(response.Events) != 1 || len(response.Events[0].Events) != 1 {
		t.Fatalf("events = %+v", response.Events)
	}
	if !response.Events[0].Truncated {
		t.Fatal("event detail is not marked truncated")
	}
}

func TestCollectMetricsFullDetailHonorsLimitAndIncludesAI(t *testing.T) {
	data := callDetailHandler(t, map[string]any{"detail": "full", "max_events": 1.0}, detailTestReport())
	var reportData report.Report
	if err := json.Unmarshal(data, &reportData); err != nil {
		t.Fatalf("unmarshal full report: %v", err)
	}
	result := reportData.Categories["cpu"][0]
	if len(result.Events) != 1 || !result.Truncated {
		t.Fatalf("full result = %+v", result)
	}
	if reportData.AIContext == nil {
		t.Fatal("full report is missing AI context")
	}
}

func TestResponseForEveryDetailSection(t *testing.T) {
	for _, detail := range []string{"summary", "errors", "events", "histograms", "stacks", "data", "ai_prompt", "full"} {
		t.Run(detail, func(t *testing.T) {
			response, err := responseForDetail(detailTestReport(), detail, 100)
			if err != nil {
				t.Fatalf("responseForDetail: %v", err)
			}
			if _, err := json.Marshal(response); err != nil {
				t.Fatalf("marshal response: %v", err)
			}
		})
	}
}
