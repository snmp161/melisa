package collector

import (
	"github.com/snmp161/melisa/internal/report"
	"strings"
	"testing"
)

func TestSchedulerTunablesDebugfsFallback(t *testing.T) {
	procRoot := t.TempDir()
	sysRoot := t.TempDir()
	writeCollectorFixture(t, sysRoot, "kernel/debug/sched/latency_ns", "24000000\n")
	writeCollectorFixture(t, sysRoot, "kernel/debug/sched/min_granularity_ns", "3000000\n")
	collector := NewCPUCollectorWithRoots(procRoot, sysRoot)
	data := &report.CPUData{}
	var resultErrors sourceErrors
	collector.setSchedulerTunables(data, &resultErrors)
	if data.SchedLatencyNS != 24000000 || data.SchedMinGranularityNS != 3000000 {
		t.Fatalf("scheduler values = %+v", data)
	}
	if len(resultErrors) != 0 {
		t.Fatalf("unexpected errors: %v", resultErrors)
	}
}

func TestSchedulerTunablesEEVDFBaseSlice(t *testing.T) {
	procRoot := t.TempDir()
	sysRoot := t.TempDir()
	writeCollectorFixture(t, sysRoot, "kernel/debug/sched/base_slice_ns", "700000\n")
	collector := NewCPUCollectorWithRoots(procRoot, sysRoot)
	data := &report.CPUData{}
	var resultErrors sourceErrors
	collector.setSchedulerTunables(data, &resultErrors)
	if data.SchedMinGranularityNS != 700000 {
		t.Fatalf("base slice = %d", data.SchedMinGranularityNS)
	}
	joined := strings.Join(resultErrors, "\n")
	if strings.Contains(joined, "base_slice_ns") {
		t.Fatalf("successful base slice reported unavailable: %v", resultErrors)
	}
	if !strings.Contains(joined, "sched_latency_ns") {
		t.Fatalf("missing latency was not reported: %v", resultErrors)
	}
}

func TestSchedulerTunablesUnavailableEverywhere(t *testing.T) {
	collector := NewCPUCollectorWithRoots(t.TempDir(), t.TempDir())
	data := &report.CPUData{}
	var resultErrors sourceErrors
	collector.setSchedulerTunables(data, &resultErrors)
	joined := strings.Join(resultErrors, "\n")
	if !strings.Contains(joined, "sched_latency_ns") || !strings.Contains(joined, "base_slice_ns") {
		t.Fatalf("errors = %v", resultErrors)
	}
}
