package analysis

import (
	"testing"

	"github.com/snmp161/melisa/internal/report"
)

func TestHealthScoreBoundaries(t *testing.T) {
	tests := []struct {
		name        string
		utilization float64
		saturation  float64
		errors      int
		want        int
	}{
		{name: "utilization critical boundary", utilization: 95, want: 78},
		{name: "utilization critical band", utilization: 94, want: 88},
		{name: "utilization warning boundary", utilization: 85, want: 88},
		{name: "utilization low band", utilization: 84, want: 96},
		{name: "utilization low boundary", utilization: 70, want: 96},
		{name: "utilization healthy", utilization: 69, want: 100},
		{name: "saturation critical", saturation: 51, want: 78},
		{name: "saturation critical boundary", saturation: 50, want: 88},
		{name: "saturation warning", saturation: 11, want: 88},
		{name: "saturation warning boundary", saturation: 10, want: 96},
		{name: "saturation low", saturation: 2, want: 96},
		{name: "saturation low boundary", saturation: 1, want: 100},
		{name: "errors critical", errors: 1001, want: 85},
		{name: "errors critical boundary", errors: 1000, want: 93},
		{name: "errors warning", errors: 101, want: 93},
		{name: "errors warning boundary", errors: 100, want: 97},
		{name: "errors low", errors: 1, want: 97},
		{name: "errors healthy", errors: 0, want: 100},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			resources := map[string]report.USEMetric{
				"cpu": {Utilization: test.utilization, Saturation: test.saturation, Errors: test.errors},
			}
			if got := ComputeHealthScore(resources, nil); got != test.want {
				t.Fatalf("ComputeHealthScore() = %d, want %d", got, test.want)
			}
		})
	}
}

func TestDetectAnomaliesUsesInclusiveThresholds(t *testing.T) {
	for _, test := range []struct {
		idle     float64
		severity report.Severity
		value    string
	}{
		{idle: 20, severity: "warning", value: "80.00"},
		{idle: 5, severity: "critical", value: "95.00"},
	} {
		reportData := availabilityReport("cpu", &report.CPUData{IdlePct: test.idle})
		assertAnomaly(t, reportData, "cpu_utilization", test.severity, test.value)
	}
}

func TestAnomalyEvaluatorGuardsAndCalculations(t *testing.T) {
	available := true
	tests := []struct {
		name      string
		metric    string
		data      any
		category  string
		want      float64
		wantFound bool
	}{
		{name: "load average rejects zero CPUs", metric: "load_average", category: "cpu", data: &report.CPUData{NumCPUs: 0, LoadAvg1: 4}},
		{name: "load average divides by CPUs", metric: "load_average", category: "cpu", data: &report.CPUData{NumCPUs: 4, LoadAvg1: 6}, want: 1.5, wantFound: true},
		{name: "memory rejects zero total", metric: "memory_utilization", category: "memory", data: &report.MemoryData{}},
		{name: "memory utilization", metric: "memory_utilization", category: "memory", data: &report.MemoryData{TotalBytes: 200, AvailableBytes: 50}, want: 75, wantFound: true},
		{name: "swap rejects zero total", metric: "swap_usage", category: "memory", data: &report.MemoryData{}},
		{name: "swap utilization", metric: "swap_usage", category: "memory", data: &report.MemoryData{SwapTotalBytes: 200, SwapUsedBytes: 50}, want: 25, wantFound: true},
		{name: "memory PSI rejects all zero values", metric: "memory_psi_pressure", category: "memory", data: &report.MemoryData{}},
		{name: "memory PSI requires some10", metric: "memory_psi_pressure", category: "memory", data: &report.MemoryData{PSISome60: 5}},
		{name: "memory PSI measured", metric: "memory_psi_pressure", category: "memory", data: &report.MemoryData{PSIAvailable: &available, PSISome10: 10}, want: 10, wantFound: true},
		{name: "direct reclaim zero", metric: "direct_reclaim_rate", category: "memory", data: &report.MemoryData{Reclaim: &report.ReclaimStats{}}},
		{name: "direct reclaim positive", metric: "direct_reclaim_rate", category: "memory", data: &report.MemoryData{Reclaim: &report.ReclaimStats{DirectReclaimRate: 5}}, want: 5, wantFound: true},
		{name: "compaction zero", metric: "compaction_stall_rate", category: "memory", data: &report.MemoryData{Reclaim: &report.ReclaimStats{}}},
		{name: "compaction positive", metric: "compaction_stall_rate", category: "memory", data: &report.MemoryData{Reclaim: &report.ReclaimStats{CompactStallRate: 5}}, want: 5, wantFound: true},
		{name: "THP split zero", metric: "thp_split_rate", category: "memory", data: &report.MemoryData{Reclaim: &report.ReclaimStats{}}},
		{name: "THP split positive", metric: "thp_split_rate", category: "memory", data: &report.MemoryData{Reclaim: &report.ReclaimStats{THPSplitRate: 5}}, want: 5, wantFound: true},
		{name: "NUMA zero", metric: "numa_miss_ratio", category: "memory", data: &report.MemoryData{NUMANodes: []report.NUMANode{{}}}},
		{name: "NUMA maximum", metric: "numa_miss_ratio", category: "memory", data: &report.MemoryData{NUMANodes: []report.NUMANode{{MissRatio: 2}, {MissRatio: 7}, {MissRatio: 3}}}, want: 7, wantFound: true},
		{name: "container rejects zero memory limit", metric: "container_memory_usage", category: "container", data: &report.ContainerData{MemoryUsage: 50}},
		{name: "container memory ratio", metric: "container_memory_usage", category: "container", data: &report.ContainerData{MemoryLimit: 200, MemoryUsage: 50}, want: 25, wantFound: true},
		{name: "cache miss rejects other histogram", metric: "cache_miss_ratio", category: "memory", data: nil},
		{name: "IO PSI zero", metric: "io_psi_pressure", category: "disk", data: &report.DiskData{PSIAvailable: &available}},
		{name: "IO PSI measured", metric: "io_psi_pressure", category: "disk", data: &report.DiskData{PSIAvailable: &available, PSISome10: 10}, want: 10, wantFound: true},
		{name: "disk latency zero", metric: "disk_avg_latency", category: "disk", data: &report.DiskData{Devices: []report.DiskDevice{{}}}},
		{name: "disk latency maximum", metric: "disk_avg_latency", category: "disk", data: &report.DiskData{Devices: []report.DiskDevice{{AvgLatencyMs: 2}, {AvgLatencyMs: 60}, {AvgLatencyMs: 30}}}, want: 60, wantFound: true},
		{name: "network errors zero", metric: "network_errors_per_sec", category: "network", data: &report.NetworkData{Interfaces: []report.NetworkInterface{{}}}},
		{name: "network errors maximum", metric: "network_errors_per_sec", category: "network", data: &report.NetworkData{Interfaces: []report.NetworkInterface{{ErrorsPerSec: 2}, {ErrorsPerSec: 15}, {ErrorsPerSec: 7}}}, want: 15, wantFound: true},
		{name: "conntrack rejects nil", metric: "conntrack_usage_pct", category: "network", data: &report.NetworkData{}},
		{name: "conntrack rejects zero max", metric: "conntrack_usage_pct", category: "network", data: &report.NetworkData{Conntrack: &report.ConntrackStats{}}},
		{name: "conntrack measured", metric: "conntrack_usage_pct", category: "network", data: &report.NetworkData{Conntrack: &report.ConntrackStats{Max: 100, UsagePct: 70}}, want: 70, wantFound: true},
		{name: "softnet drops zero", metric: "softnet_dropped", category: "network", data: &report.NetworkData{Softnet: &report.SoftnetData{}}},
		{name: "softnet drops positive", metric: "softnet_dropped", category: "network", data: &report.NetworkData{Softnet: &report.SoftnetData{DropRate: 2}}, want: 2, wantFound: true},
		{name: "listen overflows zero", metric: "listen_overflows", category: "network", data: &report.NetworkData{TCPExt: &report.TCPExtendedStats{}}},
		{name: "listen overflows positive", metric: "listen_overflows", category: "network", data: &report.NetworkData{TCPExt: &report.TCPExtendedStats{ListenOverflowRate: 2}}, want: 2, wantFound: true},
		{name: "NIC discards zero", metric: "nic_rx_discards", category: "network", data: &report.NetworkData{Interfaces: []report.NetworkInterface{{}}}},
		{name: "NIC discards maximum", metric: "nic_rx_discards", category: "network", data: &report.NetworkData{Interfaces: []report.NetworkInterface{{RxDiscards: 2}, {RxDiscards: 15}, {RxDiscards: 7}}}, want: 15, wantFound: true},
		{name: "close wait zero", metric: "tcp_close_wait", category: "network", data: &report.NetworkData{TCP: &report.TCPStats{}}},
		{name: "close wait positive", metric: "tcp_close_wait", category: "network", data: &report.NetworkData{TCP: &report.TCPStats{CloseWaitCount: 2}}, want: 2, wantFound: true},
		{name: "time squeeze zero", metric: "softnet_time_squeeze", category: "network", data: &report.NetworkData{Softnet: &report.SoftnetData{}}},
		{name: "time squeeze positive", metric: "softnet_time_squeeze", category: "network", data: &report.NetworkData{Softnet: &report.SoftnetData{SqueezeRate: 2}}, want: 2, wantFound: true},
		{name: "TCP abort zero", metric: "tcp_abort_on_memory", category: "network", data: &report.NetworkData{TCPExt: &report.TCPExtendedStats{}}},
		{name: "TCP abort positive", metric: "tcp_abort_on_memory", category: "network", data: &report.NetworkData{TCPExt: &report.TCPExtendedStats{TCPAbortMemRate: 0.5}}, want: 0.5, wantFound: true},
		{name: "UDP errors zero", metric: "udp_rcvbuf_errors", category: "network", data: &report.NetworkData{UDP: &report.UDPStats{}}},
		{name: "UDP errors positive", metric: "udp_rcvbuf_errors", category: "network", data: &report.NetworkData{UDP: &report.UDPStats{RcvbufErrRate: 2}}, want: 2, wantFound: true},
		{name: "receive queue drops zero", metric: "tcp_rcvq_drop", category: "network", data: &report.NetworkData{TCPExt: &report.TCPExtendedStats{}}},
		{name: "receive queue drops positive", metric: "tcp_rcvq_drop", category: "network", data: &report.NetworkData{TCPExt: &report.TCPExtendedStats{TCPRcvQDropRate: 2}}, want: 2, wantFound: true},
		{name: "zero window drops zero", metric: "tcp_zero_window_drop", category: "network", data: &report.NetworkData{TCPExt: &report.TCPExtendedStats{}}},
		{name: "zero window drops positive", metric: "tcp_zero_window_drop", category: "network", data: &report.NetworkData{TCPExt: &report.TCPExtendedStats{TCPZeroWindowDropRate: 2}}, want: 2, wantFound: true},
		{name: "listen queue zero", metric: "listen_queue_saturation", category: "network", data: &report.NetworkData{ListenSockets: []report.ListenSocket{{}}}},
		{name: "listen queue maximum", metric: "listen_queue_saturation", category: "network", data: &report.NetworkData{ListenSockets: []report.ListenSocket{{FillPct: 2}, {FillPct: 75}, {FillPct: 50}}}, want: 75, wantFound: true},
		{name: "GPU NUMA empty", metric: "gpu_nic_cross_numa", category: "system", data: &report.PCIeTopology{}},
		{name: "GPU NUMA pairs", metric: "gpu_nic_cross_numa", category: "system", data: &report.PCIeTopology{CrossNUMAPairs: []report.CrossNUMAPair{{GPU: "gpu0", NIC: "eth0"}, {GPU: "gpu1", NIC: "eth1"}}}, want: 2, wantFound: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			threshold := thresholdByMetric(t, test.metric)
			value, found := threshold.Evaluator(availabilityReport(test.category, test.data))
			if found != test.wantFound || value != test.want {
				t.Fatalf("Evaluator() = %v, %v; want %v, %v", value, found, test.want, test.wantFound)
			}
		})
	}
}

func TestIRQImbalanceBoundaries(t *testing.T) {
	threshold := thresholdByMetric(t, "irq_imbalance")
	for _, test := range []struct {
		name      string
		queues    int
		deltas    []int64
		want      float64
		wantFound bool
	}{
		{name: "single CPU", queues: 2, deltas: []int64{1000}},
		{name: "single queue", queues: 1, deltas: []int64{100, 1000}},
		{name: "low traffic", queues: 2, deltas: []int64{99, 1000}},
		{name: "measured ratio", queues: 2, deltas: []int64{500, 1000, 100}, want: 10, wantFound: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			distribution := make([]report.IRQDistribution, 0, len(test.deltas))
			for cpu, delta := range test.deltas {
				distribution = append(distribution, report.IRQDistribution{CPU: cpu, NetRxDelta: delta})
			}
			data := &report.NetworkData{
				Interfaces: []report.NetworkInterface{{RxQueues: test.queues}},
				Softnet:    &report.SoftnetData{IRQDistribution: distribution},
			}
			value, found := threshold.Evaluator(availabilityReport("network", data))
			if found != test.wantFound || value != test.want {
				t.Fatalf("Evaluator() = %v, %v; want %v, %v", value, found, test.want, test.wantFound)
			}
		})
	}
}

func TestCacheMissRatioSelectsMatchingHistogram(t *testing.T) {
	reportData := &report.Report{Categories: map[string][]report.Result{
		"memory": {
			{Collector: "other", Histograms: []report.Histogram{{Name: "cache_miss_ratio", Mean: 99}}},
			{Collector: "cachestat", Histograms: []report.Histogram{{Name: "other", Mean: 99}, {Name: "cache_miss_ratio", Mean: 12.5}}},
		},
	}}
	threshold := thresholdByMetric(t, "cache_miss_ratio")
	value, found := threshold.Evaluator(reportData)
	if !found || value != 12.5 {
		t.Fatalf("Evaluator() = %v, %v; want 12.5, true", value, found)
	}
}

func TestHistogramAnomalyHelpers(t *testing.T) {
	devices := map[string]bool{"sda": true, "nvme0n1": false}
	results := []report.Result{
		{Collector: "other", Histograms: []report.Histogram{{Name: "block_io_latency_nvme0n1", Unit: "ms", P99: 1000}}},
		{Collector: "biolatency", Histograms: []report.Histogram{
			{Name: "block_io_latency_sda", Unit: "ms", P99: 1000},
			{Name: "block_io_latency_nvme0n1", Unit: "us", P99: 1000},
			{Name: "block_io_latency_nvme0n1", Unit: "us", P99: 5000},
			{Name: "block_io_latency_nvme0n1", Unit: "ms", P99: 0},
			{Name: "block_io_latency_nvme0n1", Unit: "ms", P99: -1},
		}},
	}
	value, found := histogramResultsP99(results, "biolatency", false, devices)
	if !found || value != 5 {
		t.Fatalf("histogramResultsP99() = %v, %v; want 5, true", value, found)
	}
	for _, p99 := range []float64{0, -1} {
		results := []report.Result{{Collector: "biolatency", Histograms: []report.Histogram{{
			Name: "block_io_latency_nvme0n1", Unit: "ms", P99: p99,
		}}}}
		if value, found := histogramResultsP99(results, "biolatency", false, devices); found || value != 0 {
			t.Errorf("histogramResultsP99(P99=%v) = %v, %v; want 0, false", p99, value, found)
		}
	}

	for _, test := range []struct {
		name       string
		histogram  string
		collector  report.CollectorName
		rotational bool
		devices    map[string]bool
		want       bool
	}{
		{name: "other collector ignores device map", histogram: "block_io_latency_sda", collector: "runqlat", rotational: false, devices: devices, want: true},
		{name: "empty device map", histogram: "block_io_latency_sda", collector: "biolatency", devices: nil, want: true},
		{name: "matching HDD", histogram: "block_io_latency_sda", collector: "biolatency", rotational: true, devices: devices, want: true},
		{name: "mismatched SSD", histogram: "block_io_latency_nvme0n1", collector: "biolatency", rotational: true, devices: devices},
		{name: "unknown device", histogram: "block_io_latency_unknown", collector: "biolatency", rotational: true, devices: devices, want: true},
		{name: "unnamed histogram", histogram: "biolatency", collector: "biolatency", rotational: true, devices: devices, want: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := matchesDeviceType(test.histogram, test.collector, test.rotational, test.devices); got != test.want {
				t.Fatalf("matchesDeviceType() = %v, want %v", got, test.want)
			}
		})
	}

	for histogram, want := range map[string]string{
		"block_io_latency_nvme0n1": "nvme0n1",
		"block_io_latency_":        "",
		"block":                    "",
		"run_queue_latency":        "",
	} {
		if got := extractDeviceName(histogram); got != want {
			t.Errorf("extractDeviceName(%q) = %q, want %q", histogram, got, want)
		}
	}
}

func TestMultiQueueNetwork(t *testing.T) {
	for _, test := range []struct {
		name   string
		queues []int
		want   bool
	}{
		{name: "unknown queues", queues: nil, want: true},
		{name: "single queue", queues: []int{1}},
		{name: "unknown queue count", queues: []int{0}, want: true},
		{name: "multiple queues", queues: []int{2}, want: true},
		{name: "mixed queues", queues: []int{1, 2}, want: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			data := &report.NetworkData{}
			for _, queues := range test.queues {
				data.Interfaces = append(data.Interfaces, report.NetworkInterface{RxQueues: queues})
			}
			if got := multiQueueNetwork(data); got != test.want {
				t.Fatalf("multiQueueNetwork() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestPSIMeasuredFallback(t *testing.T) {
	if psiMeasured(nil, 0, 0) {
		t.Fatal("all-zero legacy PSI values were treated as measured")
	}
	if !psiMeasured(nil, 0, 1) {
		t.Fatal("nonzero legacy PSI value was not treated as measured")
	}
}

func thresholdByMetric(t *testing.T, metric string) Threshold {
	t.Helper()
	for _, threshold := range DefaultThresholds() {
		if threshold.Metric == metric {
			return threshold
		}
	}
	t.Fatalf("threshold %q not found", metric)
	return Threshold{}
}
