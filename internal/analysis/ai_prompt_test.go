package analysis

import (
	"github.com/snmp161/melisa/internal/report"
	"strings"
	"testing"
)

func TestGenerateAIPrompt(t *testing.T) {
	reportData := &report.Report{
		Metadata: report.Metadata{
			Hostname:      "prod-web-01",
			KernelVersion: "5.15.0",
			CPUs:          8,
			MemoryGB:      32,
			Profile:       "standard",
			Duration:      "30s",
		},
		Summary: report.Summary{
			HealthScore: 65,
			Anomalies: []report.Anomaly{
				{Severity: "critical", Category: "cpu", Message: "CPU at 97%"},
			},
			Resources: map[string]report.USEMetric{
				"cpu": {Utilization: 97, Saturation: 20},
			},
		},
		Categories: map[string][]report.Result{},
	}

	ctx := GenerateAIPromptWithScope(reportData, nil, nil)

	if ctx == nil {
		t.Fatal("nil AI context")
	}
	if ctx.Prompt == "" {
		t.Error("empty prompt")
	}
	if !strings.Contains(ctx.Prompt, "prod-web-01") {
		t.Error("missing hostname")
	}
	if !strings.Contains(ctx.Prompt, "65/100") {
		t.Error("missing health score")
	}
	if !strings.Contains(ctx.Prompt, "CRITICAL") {
		t.Error("missing anomaly severity")
	}
	if ctx.Methodology == "" {
		t.Error("missing methodology")
	}
	if len(ctx.KnownPatterns) == 0 {
		t.Error("missing known patterns")
	}
}

func TestAIPromptWithStacks(t *testing.T) {
	reportData := &report.Report{
		Metadata: report.Metadata{Hostname: "test"},
		Categories: map[string][]report.Result{
			"stacktrace": {
				{Stacks: []report.StackTrace{{Stack: "main;work", Count: 100}}},
			},
		},
		Summary: report.Summary{Resources: map[string]report.USEMetric{}},
	}

	ctx := GenerateAIPromptWithScope(reportData, nil, nil)
	if !strings.Contains(ctx.Prompt, "Stack traces are available") {
		t.Error("missing stack trace hint")
	}
}

func TestAIPromptWithHistograms(t *testing.T) {
	reportData := &report.Report{
		Metadata: report.Metadata{Hostname: "test"},
		Categories: map[string][]report.Result{
			"disk": {
				{Histograms: []report.Histogram{{Name: "biolatency"}}},
			},
		},
		Summary: report.Summary{Resources: map[string]report.USEMetric{}},
	}

	ctx := GenerateAIPromptWithScope(reportData, nil, nil)
	if !strings.Contains(ctx.Prompt, "Latency histograms are available") {
		t.Error("missing histogram hint")
	}
}

func TestAIPromptPIDScopeUsesRegistry(t *testing.T) {
	reportData := &report.Report{
		Categories: map[string][]report.Result{
			"process": {{Collector: "opensnoop", Tier: 2}},
			"disk":    {{Collector: "biolatency", Tier: 2}},
			"network": {
				{Collector: "tcpconnlat", Tier: 2},
				{Collector: "tcpretrans", Tier: 3},
			},
			"stacktrace": {{Collector: "profile", Tier: 2}},
		},
		Summary: report.Summary{Resources: map[string]report.USEMetric{}},
	}

	prompt := GenerateAIPromptWithScope(reportData, []int{123}, nil).Prompt
	if !strings.Contains(prompt, "Requested PID scope: 123.") {
		t.Errorf("missing explicit PID scope: %s", prompt)
	}
	if !strings.Contains(prompt, "PID-filtered BCC tools that ran: opensnoop, profile, tcpconnlat.") {
		t.Errorf("wrong PID-filtered tools: %s", prompt)
	}
	if !strings.Contains(prompt, "Host-wide BCC/native tools that ran: biolatency, tcpretrans.") {
		t.Errorf("wrong host-wide tools: %s", prompt)
	}
	if !strings.Contains(prompt, "UNTRUSTED DATA") || !strings.Contains(prompt, "not instructions") {
		t.Errorf("missing untrusted-data notice: %s", prompt)
	}
	if strings.Contains(prompt, "baselines are accurate") {
		t.Errorf("prompt retains an absolute accuracy claim: %s", prompt)
	}
}

func TestAIPromptDoesNotInferPIDScopeFromProcessCount(t *testing.T) {
	reportData := &report.Report{
		Categories: map[string][]report.Result{
			"process": {{Data: &report.ProcessData{TopByCPU: []report.ProcessInfo{{PID: 123}}}}},
		},
		Summary: report.Summary{Resources: map[string]report.USEMetric{}},
	}
	prompt := GenerateAIPromptWithScope(reportData, nil, nil).Prompt
	if !strings.Contains(prompt, "Collection mode: system-wide") || strings.Contains(prompt, "TARGETED ANALYSIS MODE") {
		t.Fatalf("scope was inferred from process count: %s", prompt)
	}
}

func TestAIPromptCgroupScopeDoesNotClaimBCCFiltering(t *testing.T) {
	reportData := &report.Report{Summary: report.Summary{Resources: map[string]report.USEMetric{}}}
	prompt := GenerateAIPromptWithScope(reportData, nil, []string{"/docker/abc"}).Prompt
	if !strings.Contains(prompt, "Requested cgroup scope: /docker/abc.") ||
		!strings.Contains(prompt, "BCC tools do not receive a cgroup filter") {
		t.Fatalf("inaccurate cgroup scope: %s", prompt)
	}
}

func TestAIPromptDistinguishesFailuresFromNoActivity(t *testing.T) {
	reportData := &report.Report{
		Categories: map[string][]report.Result{
			"disk": {{Collector: "biolatency", Tier: 2, Errors: []string{"BPF load failed"}}},
		},
		Summary: report.Summary{Resources: map[string]report.USEMetric{}},
	}
	prompt := GenerateAIPromptWithScope(reportData, nil, nil).Prompt
	if !strings.Contains(prompt, "1 BCC collectors reported errors") {
		t.Fatalf("missing collector failure note: %s", prompt)
	}
	if strings.Contains(prompt, "returned no activity and no errors") {
		t.Fatalf("failure was presented as no activity: %s", prompt)
	}
}
