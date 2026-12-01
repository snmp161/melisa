package analysis

import (
	"github.com/snmp161/melisa/internal/report"
	"testing"
	// BenchmarkDetectAnomalies measures the cost of running all 37 threshold rules.
)

func BenchmarkDetectAnomalies(b *testing.B) {
	reportData := &report.Report{
		Categories: map[string][]report.Result{
			"cpu": {
				{
					Collector: "cpu",
					Category:  "cpu",
					Data: &report.CPUData{
						UserPct:               45,
						SystemPct:             15,
						IOWaitPct:             5,
						IdlePct:               35,
						NumCPUs:               8,
						LoadAvg1:              12,
						ContextSwitchesPerSec: 50000,
						PSISome10:             8,
					},
				},
			},
			"memory": {
				{
					Collector: "memory",
					Category:  "memory",
					Data: &report.MemoryData{
						TotalBytes:     16e9,
						AvailableBytes: 2e9,
						SwapTotalBytes: 4e9,
						SwapUsedBytes:  1e9,
						PSISome10:      12,
						Reclaim: &report.ReclaimStats{
							DirectReclaimRate: 50,
							CompactStallRate:  5,
							THPSplitRate:      10,
						},
						NUMANodes: []report.NUMANode{
							{Node: 0, MissRatio: 8.0},
						},
					},
				},
			},
			"disk": {
				{
					Collector: "disk",
					Category:  "disk",
					Data: &report.DiskData{
						Devices: []report.DiskDevice{
							{Name: "sda", AvgLatencyMs: 15, Rotational: true},
							{Name: "nvme0n1", AvgLatencyMs: 0.5, Rotational: false},
						},
						PSISome10: 20,
					},
				},
				{
					Collector:  "biolatency",
					Category:   "disk",
					Histograms: []report.Histogram{{Name: "block_io_latency_sda", Unit: "us", P99: 50000}},
				},
			},
			"network": {
				{
					Collector: "network",
					Category:  "network",
					Data: &report.NetworkData{
						TCP: &report.TCPStats{
							RetransRate:    20,
							TimeWaitCount:  8000,
							CloseWaitCount: 5,
						},
						Interfaces: []report.NetworkInterface{
							{Name: "eth0", ErrorsPerSec: 15, RxDiscards: 500},
						},
						Conntrack: &report.ConntrackStats{Max: 65536, UsagePct: 75},
						Softnet:   &report.SoftnetData{DropRate: 5, SqueezeRate: 3},
						TCPExt: &report.TCPExtendedStats{
							ListenOverflowRate:    2,
							TCPAbortMemRate:       0.5,
							TCPRcvQDropRate:       3,
							TCPZeroWindowDropRate: 1,
						},
						UDP: &report.UDPStats{RcvbufErrRate: 10},
					},
				},
			},
			"container": {
				{
					Collector: "container",
					Category:  "container",
					Data: &report.ContainerData{
						CPUThrottledPeriods: 200,
						MemoryLimit:         4e9,
						MemoryUsage:         3.5e9,
					},
				},
			},
		},
		Summary: report.Summary{
			Resources: map[string]report.USEMetric{},
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = DetectAnomalies(reportData)
	}
}

// BenchmarkDefaultThresholds measures the cost of accessing the threshold list.
func BenchmarkDefaultThresholds(b *testing.B) {
	for i := 0; i < b.N; i++ {
		t := DefaultThresholds()
		_ = t
	}
}
