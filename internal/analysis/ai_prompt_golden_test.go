package analysis

import (
	"os"
	"testing"

	"github.com/snmp161/melisa/internal/report"
)

func TestAIPromptMatchesGolden(t *testing.T) {
	expected, err := os.ReadFile("testdata/ai_prompt.golden")
	if err != nil {
		t.Fatal(err)
	}
	context := GenerateAIPromptWithScope(goldenAIPromptReport(), []int{42}, []string{"/docker/a"})
	if context.Prompt != string(expected) {
		t.Fatalf("prompt does not match golden\n--- got ---\n%s\n--- want ---\n%s", context.Prompt, expected)
	}
	if len(context.KnownPatterns) != 27 || context.KnownPatterns[0] != "P1: CPU saturation with single-threaded bottleneck (load_avg > num_cpus but one CPU at 100%)" || context.KnownPatterns[26] != "P27: Page cache dirty write amplification (0% cache hit + high dirty page rate -> all I/O is write-through, no read caching benefit)" {
		t.Fatalf("unexpected anti-patterns: %+v", context.KnownPatterns)
	}
}

func goldenAIPromptReport() *report.Report {
	return &report.Report{
		Metadata: report.Metadata{
			Hostname: "prod-web-01", KernelVersion: "5.15.0", CPUs: 8, MemoryGB: 32,
			ContainerEnv: "docker", CgroupVersion: 2, Profile: "standard", Duration: "30s",
			FocusAreas:       []string{"disk", "network"},
			ObserverOverhead: &report.ObserverOverhead{CPUUserMs: 10, CPUSystemMs: 20, MemoryRSSBytes: 3 * 1024 * 1024},
		},
		Summary: report.Summary{
			HealthScore: 65,
			Anomalies: []report.Anomaly{{
				Severity: "critical", Category: "cpu", Message: "CPU at 97%", Value: "97.00", Threshold: "95.00",
			}},
			Resources: map[string]report.USEMetric{"cpu": {Utilization: 97, Saturation: 20, Errors: 2}},
		},
		Categories: map[string][]report.Result{
			"process": {
				{Collector: "opensnoop", Tier: 2, Events: []report.Event{{PID: 42}}},
				{Collector: "oomkill", Tier: 2},
				{Collector: "mdflush", Tier: 2},
			},
			"disk": {
				{Collector: "biolatency", Tier: 2, Histograms: []report.Histogram{{Name: "disk"}}, Errors: []string{"partial"}},
				{Collector: "runqslower", Tier: 2},
			},
			"network": {
				{Collector: "tcpretrans", Tier: 3},
				{Collector: "tcpstates", Tier: 2},
			},
			"stacktrace": {{Collector: "profile", Tier: 2, Stacks: []report.StackTrace{{Stack: "main;work", Count: 1}}}},
		},
	}
}
