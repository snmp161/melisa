package analysis

import (
	"github.com/snmp161/melisa/internal/report"
	"testing"
)

// TestTCPRetransmitRateThreshold verifies that tcp_retransmits evaluator uses
// RetransRate (rate/sec) and NOT absolute RetransSegs.
func TestTCPRetransmitRateThreshold(t *testing.T) {
	reportData := &report.Report{
		Categories: map[string][]report.Result{
			"network": {
				{
					Collector: "network",
					Category:  "network",
					Data: &report.NetworkData{
						TCP: &report.TCPStats{
							RetransRate: 15.0,  // above warning=10, below critical=50
							RetransSegs: 50000, // high absolute value; must NOT be used
						},
					},
				},
			},
		},
	}

	anomalies := DetectAnomalies(reportData)

	found := false
	for _, a := range anomalies {
		if a.Metric == "tcp_retransmits" {
			found = true
			if a.Severity != "warning" {
				t.Errorf("tcp_retransmits severity = %q, want %q", a.Severity, "warning")
			}
			if a.Value != "15.00" {
				t.Errorf("tcp_retransmits value = %q, want %q (RetransRate, not RetransSegs)", a.Value, "15.00")
			}
		}
	}
	if !found {
		t.Error("expected tcp_retransmits anomaly with RetransRate=15.0 (threshold warning=10)")
	}
}

// TestContainerAnomalyCategory verifies that cpu_throttling and
// container_memory_usage evaluators look ONLY in r.Categories["container"],
// not iterate all categories. This is a regression test for bug #13.
func TestContainerAnomalyCategory(t *testing.T) {
	// Place ContainerData under "container" category -> should be found.
	reportWithContainer := &report.Report{
		Categories: map[string][]report.Result{
			"container": {
				{
					Collector: "container",
					Category:  "container",
					Data: &report.ContainerData{
						CPUPeriodsDelta: 100, CPUThrottledPeriodsDelta: 50, CPUWindowSeconds: 1, // 50% throttled, critical
						MemoryLimit: 1e9, // 1 GB
						MemoryUsage: 9e8, // 900 MB = 90% -> above warning=80
					},
				},
			},
		},
	}

	anomalies := DetectAnomalies(reportWithContainer)

	hasThrottling := false
	hasMemUsage := false
	for _, a := range anomalies {
		if a.Metric == "cpu_throttling" {
			hasThrottling = true
		}
		if a.Metric == "container_memory_usage" {
			hasMemUsage = true
		}
	}
	if !hasThrottling {
		t.Error("expected cpu_throttling anomaly when ContainerData is in 'container' category")
	}
	if !hasMemUsage {
		t.Error("expected container_memory_usage anomaly when ContainerData is in 'container' category")
	}

	// Place ContainerData under "cpu" category (wrong) -> must NOT be found.
	reportWrongCategory := &report.Report{
		Categories: map[string][]report.Result{
			"cpu": {
				{
					Collector: "container",
					Category:  "cpu",
					Data: &report.ContainerData{
						CPUPeriodsDelta: 100, CPUThrottledPeriodsDelta: 50, CPUWindowSeconds: 1,
						MemoryLimit: 1e9,
						MemoryUsage: 9e8,
					},
				},
			},
		},
	}

	anomalies2 := DetectAnomalies(reportWrongCategory)
	for _, a := range anomalies2 {
		if a.Metric == "cpu_throttling" || a.Metric == "container_memory_usage" {
			t.Errorf("container metric %q should NOT be detected when data is in 'cpu' category (bug #13 regression)", a.Metric)
		}
	}
}

// TestDiskAvgLatencyThreshold verifies the disk_avg_latency evaluator triggers
// critical when any device has AvgLatencyMs above the critical threshold (50ms).
func TestDiskAvgLatencyThreshold(t *testing.T) {
	reportData := &report.Report{Categories: map[string][]report.Result{
		"disk": {{
			Collector: "disk", Category: "disk",
			Data: &report.DiskData{Devices: []report.DiskDevice{
				{Name: "sda", AvgLatencyMs: 2.0},
				{Name: "sdb", AvgLatencyMs: 60.0},
			}},
		}},
	}}
	assertAnomaly(t, reportData, "disk_avg_latency", "critical", "60.00")
}

// TestNetworkErrorsPerSecThreshold verifies network_errors_per_sec triggers a
// warning when any interface has ErrorsPerSec above the warning threshold (10).
func TestNetworkErrorsPerSecThreshold(t *testing.T) {
	reportData := &report.Report{Categories: map[string][]report.Result{
		"network": {{
			Collector: "network", Category: "network",
			Data: &report.NetworkData{Interfaces: []report.NetworkInterface{
				{Name: "eth0", ErrorsPerSec: 2.0},
				{Name: "eth1", ErrorsPerSec: 15.0},
			}},
		}},
	}}
	assertAnomaly(t, reportData, "network_errors_per_sec", "warning", "15.00")
}

func assertAnomaly(t *testing.T, reportData *report.Report, metric string, severity report.Severity, value string) {
	t.Helper()
	for _, anomaly := range DetectAnomalies(reportData) {
		if anomaly.Metric != metric {
			continue
		}
		if anomaly.Severity != severity {
			t.Errorf("%s severity = %q, want %q", metric, anomaly.Severity, severity)
		}
		if anomaly.Value != value {
			t.Errorf("%s value = %q, want %q", metric, anomaly.Value, value)
		}
		return
	}
	t.Errorf("expected %s anomaly", metric)
}

// TestHistogramP99Evaluator verifies that histogramP99Evaluator matches a
// histogram named "biolatency" and returns its P99 value. With P99=30 and
// SSD thresholds (warning=5, critical=25) it should trigger critical.
func TestHistogramP99Evaluator(t *testing.T) {
	reportData := &report.Report{
		Categories: map[string][]report.Result{
			"disk": {
				{
					Collector: "biolatency",
					Category:  "disk",
					Histograms: []report.Histogram{
						{
							Name: "biolatency",
							Unit: "ms",
							P99:  30.0, // above critical=25 for SSD
						},
					},
				},
			},
		},
	}

	anomalies := DetectAnomalies(reportData)

	found := false
	for _, a := range anomalies {
		if a.Metric == "biolatency_p99_ssd" {
			found = true
			if a.Severity != "critical" {
				t.Errorf("biolatency_p99_ssd severity = %q, want %q (P99=30, critical=25)", a.Severity, "critical")
			}
			if a.Value != "30.00" {
				t.Errorf("biolatency_p99_ssd value = %q, want %q", a.Value, "30.00")
			}
		}
	}
	if !found {
		t.Error("expected biolatency_p99_ssd anomaly with P99=30 (threshold critical=25)")
	}
}

// TestCPUPSIThreshold verifies cpu_psi_pressure triggers critical when
// CPUData.PSISome10 exceeds the critical threshold (25).
func TestCPUPSIThreshold(t *testing.T) {
	reportData := &report.Report{
		Categories: map[string][]report.Result{
			"cpu": {
				{
					Collector: "cpu",
					Category:  "cpu",
					Data: &report.CPUData{
						IdlePct:   80, // healthy utilization so cpu_utilization won't confuse
						IOWaitPct: 1,
						LoadAvg1:  0.5,
						NumCPUs:   4,
						PSISome10: 30.0, // above critical=25
					},
				},
			},
		},
	}

	anomalies := DetectAnomalies(reportData)

	found := false
	for _, a := range anomalies {
		if a.Metric == "cpu_psi_pressure" {
			found = true
			if a.Severity != "critical" {
				t.Errorf("cpu_psi_pressure severity = %q, want %q (PSISome10=30, critical=25)", a.Severity, "critical")
			}
			if a.Value != "30.00" {
				t.Errorf("cpu_psi_pressure value = %q, want %q", a.Value, "30.00")
			}
		}
	}
	if !found {
		t.Error("expected cpu_psi_pressure anomaly with PSISome10=30 (threshold critical=25)")
	}
}

// TestIOPSIThreshold verifies io_psi_pressure triggers warning when
// DiskData.PSISome10 exceeds the warning threshold (10) but stays below critical (50).
func TestIOPSIThreshold(t *testing.T) {
	reportData := &report.Report{
		Categories: map[string][]report.Result{
			"disk": {
				{
					Collector: "disk",
					Category:  "disk",
					Data: &report.DiskData{
						Devices:   []report.DiskDevice{{Name: "sda"}},
						PSISome10: 15.0, // above warning=10, below critical=50
					},
				},
			},
		},
	}

	anomalies := DetectAnomalies(reportData)

	found := false
	for _, a := range anomalies {
		if a.Metric == "io_psi_pressure" {
			found = true
			if a.Severity != "warning" {
				t.Errorf("io_psi_pressure severity = %q, want %q (PSISome10=15, warning=10)", a.Severity, "warning")
			}
			if a.Value != "15.00" {
				t.Errorf("io_psi_pressure value = %q, want %q", a.Value, "15.00")
			}
		}
	}
	if !found {
		t.Error("expected io_psi_pressure anomaly with PSISome10=15 (threshold warning=10)")
	}
}
