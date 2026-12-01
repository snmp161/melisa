package analysis

import (
	"github.com/snmp161/melisa/internal/report"
	"testing"
)

func TestSaturationRejectsFormerFalsePositives(t *testing.T) {
	t.Run("busy server with many TIME_WAIT sockets", func(t *testing.T) {
		reportData := &report.Report{Categories: map[string][]report.Result{
			"network": {{Data: &report.NetworkData{TCP: &report.TCPStats{TimeWaitCount: 100000}}}},
		}}
		resources := ComputeUSEMetrics(reportData)
		if got := resources["network"].Saturation; got != 0 {
			t.Fatalf("network saturation = %v, want 0", got)
		}
		if score := ComputeHealthScore(resources, nil); score != 100 {
			t.Fatalf("health score = %d, want 100", score)
		}
	})

	t.Run("unthrottled container with cumulative history", func(t *testing.T) {
		container := &report.ContainerData{
			Runtime: "docker", CPUQuota: 1, CPUPeriod: 2,
			CPUThrottledPeriods: 999999, CPUThrottledTime: 999999999,
			CPUPeriodsDelta: 1000, CPUThrottledPeriodsDelta: 0, CPUThrottledTimeDelta: 0, CPUWindowSeconds: 1,
		}
		reportData := &report.Report{Categories: map[string][]report.Result{"container": {{Data: container}}}}
		resources := ComputeUSEMetrics(reportData)
		if got := resources["container_cpu"]; got.Utilization != 0 || got.Saturation != 0 {
			t.Fatalf("container metrics = %+v", got)
		}
		if score := ComputeHealthScore(resources, nil); score != 100 {
			t.Fatalf("health score = %d, want 100", score)
		}
		for _, anomaly := range DetectAnomalies(reportData) {
			if anomaly.Metric == "cpu_throttling" {
				t.Fatalf("unexpected throttling anomaly: %+v", anomaly)
			}
		}
	})

	t.Run("deep NVMe queue is not a percentage", func(t *testing.T) {
		reportData := &report.Report{Categories: map[string][]report.Result{
			"disk": {{Data: &report.DiskData{SampleIntervalMs: 1000, Devices: []report.DiskDevice{{
				IOInProgress: 64, WeightedIOMs: 1000, QueueDepth: 256,
			}}}}},
		}}
		resources := ComputeUSEMetrics(reportData)
		if got := resources["disk"].Saturation; got >= 1 {
			t.Fatalf("disk saturation = %v, want below 1%%", got)
		}
		if score := ComputeHealthScore(resources, nil); score != 100 {
			t.Fatalf("health score = %d, want 100", score)
		}
	})

	t.Run("low traffic single queue NIC", func(t *testing.T) {
		reportData := &report.Report{Categories: map[string][]report.Result{
			"network": {{Data: &report.NetworkData{
				Interfaces: []report.NetworkInterface{{Name: "eth0", RxQueues: 1}},
				Softnet:    &report.SoftnetData{IRQDistribution: []report.IRQDistribution{{CPU: 0, NetRxDelta: 0}, {CPU: 1, NetRxDelta: 173}}},
			}}},
		}}
		if anomalies := DetectAnomalies(reportData); len(anomalies) != 0 {
			t.Fatalf("unexpected anomalies: %+v", anomalies)
		}
		if score := ComputeHealthScore(ComputeUSEMetrics(reportData), nil); score != 100 {
			t.Fatalf("health score = %d, want 100", score)
		}
	})
}

func TestSaturationTruePositives(t *testing.T) {
	t.Run("network rates", func(t *testing.T) {
		net := &report.NetworkData{
			TCP:        &report.TCPStats{RetransRate: 12},
			TCPExt:     &report.TCPExtendedStats{ListenOverflowRate: 1},
			Softnet:    &report.SoftnetData{DropRate: 3, SqueezeRate: 2},
			Interfaces: []report.NetworkInterface{{ErrorsPerSec: 4}},
		}
		if got := computeNetSaturation(net); got != 22 {
			t.Fatalf("network saturation = %v, want 22", got)
		}
	})

	t.Run("container throttling window", func(t *testing.T) {
		container := &report.ContainerData{
			CPUQuota: 1, CPUPeriod: 2, CPUWindowSeconds: 2,
			CPUPeriodsDelta: 100, CPUThrottledPeriodsDelta: 25, CPUThrottledTimeDelta: 500000,
		}
		reportData := &report.Report{Categories: map[string][]report.Result{"container": {{Data: container}}}}
		resource := ComputeUSEMetrics(reportData)["container_cpu"]
		if resource.Utilization != 50 || resource.Saturation != 25 {
			t.Fatalf("container metrics = %+v, want utilization 50 saturation 25", resource)
		}
		found := false
		for _, anomaly := range DetectAnomalies(reportData) {
			if anomaly.Metric == "cpu_throttling" {
				found = true
			}
		}
		if !found {
			t.Fatal("expected cpu_throttling anomaly")
		}
	})

	t.Run("disk average queue ratio", func(t *testing.T) {
		disk := &report.DiskData{SampleIntervalMs: 1000, Devices: []report.DiskDevice{{WeightedIOMs: 20000, QueueDepth: 10}}}
		if got := computeDiskSaturation(disk); got != 200 {
			t.Fatalf("disk saturation = %v, want 200", got)
		}
	})

	t.Run("multi queue IRQ ratio", func(t *testing.T) {
		reportData := &report.Report{Categories: map[string][]report.Result{
			"network": {{Data: &report.NetworkData{
				Interfaces: []report.NetworkInterface{{Name: "eth0", RxQueues: 4}},
				Softnet:    &report.SoftnetData{IRQDistribution: []report.IRQDistribution{{CPU: 0, NetRxDelta: 100}, {CPU: 1, NetRxDelta: 1000}}},
			}}},
		}}
		found := false
		for _, anomaly := range DetectAnomalies(reportData) {
			if anomaly.Metric == "irq_imbalance" {
				found = true
			}
		}
		if !found {
			t.Fatal("expected irq_imbalance anomaly")
		}
	})
}
