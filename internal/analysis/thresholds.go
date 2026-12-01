package analysis

import (
	"fmt"

	"github.com/snmp161/melisa/internal/report"
)

// DefaultThresholds returns an independent copy of the built-in anomaly rules.
// Based on Brendan Gregg's recommended thresholds.
func DefaultThresholds() []Threshold {
	factories := []func() []Threshold{
		cpuUtilizationRules,
		MemoryUtilizationRules,
		DirectReclaimRateRules,
		NumaMissRatioRules,
		DiskUtilizationRules,
		BiolatencyP99SsdRules,
		dnsLatencyP99Rules,
		IoPsiPressureRules,
		ConntrackUsagePctRules,
		NicRxDiscardsRules,
		tcpAbortOnMemoryRules,
		tcpRcvqDropRules,
		GpuNicCrossNumaRules,
	}
	rules := make([]Threshold, 0, 37)
	for _, factory := range factories {
		rules = append(rules, factory()...)
	}
	return rules
}

func cpuUtilizationRules() []Threshold {
	return []Threshold{
		// CPU
		{
			Metric: "cpu_utilization", Category: categoryCPU,
			Warning: 80, Critical: 95,
			Evaluator: func(r *report.Report) (float64, bool) {
				if cpu, ok := dataOf[report.CPUData](r, "cpu"); ok {
					return 100 - cpu.IdlePct, true
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("CPU utilization at %.1f%%", v)
			},
		},
		{
			Metric: "cpu_iowait", Category: categoryCPU,
			Warning: 10, Critical: 30,
			Evaluator: func(r *report.Report) (float64, bool) {
				if cpu, ok := dataOf[report.CPUData](r, "cpu"); ok {
					return cpu.IOWaitPct, true
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("High CPU iowait: %.1f%% (CPUs blocked on I/O)", v)
			},
		},
		{
			Metric: "load_average", Category: categoryCPU,
			Warning: 2.0, Critical: 4.0, // multiplied by NumCPU
			Evaluator: func(r *report.Report) (float64, bool) {
				if cpu, ok := dataOf[report.CPUData](r, "cpu"); ok {
					if cpu.NumCPUs > 0 {
						return cpu.LoadAvg1 / float64(cpu.NumCPUs), true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("Load average per CPU: %.2f (saturation threshold: 1.0)", v)
			},
		},
	}
}

func MemoryUtilizationRules() []Threshold {
	return []Threshold{
		// Memory
		{
			Metric: "memory_utilization", Category: categoryMemory,
			Warning: 85, Critical: 95,
			Evaluator: func(r *report.Report) (float64, bool) {
				if mem, ok := dataOf[report.MemoryData](r, "memory"); ok {
					if mem.TotalBytes > 0 {
						return float64(mem.TotalBytes-mem.AvailableBytes) / float64(mem.TotalBytes) * 100, true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("Memory utilization at %.1f%%", v)
			},
		},
		{
			Metric: "swap_usage", Category: categoryMemory,
			Warning: 10, Critical: 50,
			Evaluator: func(r *report.Report) (float64, bool) {
				if mem, ok := dataOf[report.MemoryData](r, "memory"); ok {
					if mem.SwapTotalBytes > 0 {
						return float64(mem.SwapUsedBytes) / float64(mem.SwapTotalBytes) * 100, true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("Swap usage at %.1f%%", v)
			},
		},
		{
			Metric: "memory_psi_pressure", Category: categoryMemory,
			Warning: 5.0, Critical: 25.0,
			Evaluator: func(r *report.Report) (float64, bool) {
				if mem, ok := dataOf[report.MemoryData](r, "memory"); ok {
					if psiMeasured(mem.PSIAvailable, mem.PSISome10, mem.PSISome60) && mem.PSISome10 > 0 {
						return mem.PSISome10, true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("Memory PSI pressure: %.1f%% (some tasks stalling)", v)
			},
		},
	}
}

func DirectReclaimRateRules() []Threshold {
	return []Threshold{
		// Direct reclaim rate (application-blocking page reclaim)
		{
			Metric: "direct_reclaim_rate", Category: categoryMemory,
			Warning: 10, Critical: 1000,
			Evaluator: func(r *report.Report) (float64, bool) {
				if mem, ok := dataOf[report.MemoryData](r, "memory"); ok && mem.Reclaim != nil {
					if mem.Reclaim.DirectReclaimRate > 0 {
						return mem.Reclaim.DirectReclaimRate, true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("Direct reclaim: %.0f pages/s (applications blocked waiting for memory)", v)
			},
		},
		// Compaction stall rate (allocation blocked on defragmentation)
		{
			Metric: "compaction_stall_rate", Category: categoryMemory,
			Warning: 1, Critical: 100,
			Evaluator: func(r *report.Report) (float64, bool) {
				if mem, ok := dataOf[report.MemoryData](r, "memory"); ok && mem.Reclaim != nil {
					if mem.Reclaim.CompactStallRate > 0 {
						return mem.Reclaim.CompactStallRate, true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("Compaction stalls: %.1f/s (memory fragmented, allocation latency)", v)
			},
		},
		// THP split rate (huge pages being broken apart — performance-killing)
		{
			Metric: "thp_split_rate", Category: categoryMemory,
			Warning: 1, Critical: 100,
			Evaluator: func(r *report.Report) (float64, bool) {
				if mem, ok := dataOf[report.MemoryData](r, "memory"); ok && mem.Reclaim != nil {
					if mem.Reclaim.THPSplitRate > 0 {
						return mem.Reclaim.THPSplitRate, true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("THP splits: %.1f/s (huge pages breaking apart — TLB thrashing)", v)
			},
		},
	}
}

func NumaMissRatioRules() []Threshold {
	return []Threshold{
		// NUMA miss ratio (memory accessed from wrong node)
		{
			Metric: "numa_miss_ratio", Category: categoryMemory,
			Warning: 5, Critical: 20,
			Evaluator: func(r *report.Report) (float64, bool) {
				if mem, ok := dataOf[report.MemoryData](r, "memory"); ok {
					var maxMiss float64
					for _, node := range mem.NUMANodes {
						maxMiss = max(maxMiss, node.MissRatio)
					}
					if maxMiss > 0 {
						return maxMiss, true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("NUMA miss ratio: %.1f%% (cross-node memory access — 30-50%% latency penalty)", v)
			},
		},
		// Network
		{
			Metric: "tcp_retransmits", Category: categoryNetwork,
			Warning: 10, Critical: 50, // rate per second
			Evaluator: func(r *report.Report) (float64, bool) {
				if net, ok := dataOf[report.NetworkData](r, "network"); ok {
					if net.TCP != nil {
						return net.TCP.RetransRate, true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("TCP retransmit rate: %.1f/sec", v)
			},
		},
		{
			Metric: "tcp_timewait", Category: categoryNetwork,
			Warning: 5000, Critical: 20000,
			Evaluator: func(r *report.Report) (float64, bool) {
				if net, ok := dataOf[report.NetworkData](r, "network"); ok {
					if net.TCP != nil {
						return float64(net.TCP.TimeWaitCount), true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("TIME_WAIT connections: %.0f", v)
			},
		},
	}
}

func DiskUtilizationRules() []Threshold {
	return []Threshold{
		// Disk
		{
			Metric: "disk_utilization", Category: categoryDisk,
			Warning: 70, Critical: 90,
			Evaluator: func(r *report.Report) (float64, bool) {
				if disk, ok := dataOf[report.DiskData](r, "disk"); ok {
					return computeDiskUtilization(disk), true
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("Disk utilization: %.1f%%", v)
			},
		},
		// Container-specific
		{
			Metric: "cpu_throttling", Category: "container",
			Warning: 10, Critical: 50,
			Evaluator: func(r *report.Report) (float64, bool) {
				if c, ok := dataOf[report.ContainerData](r, "container"); ok {
					return containerThrottlingPct(c)
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("CPU throttling: %.1f%% of periods during the collection window", v)
			},
		},
		{
			Metric: "container_memory_usage", Category: "container",
			Warning: 80, Critical: 95,
			Evaluator: func(r *report.Report) (float64, bool) {
				if c, ok := dataOf[report.ContainerData](r, "container"); ok {
					if c.MemoryLimit > 0 {
						return float64(c.MemoryUsage) / float64(c.MemoryLimit) * 100, true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("Container memory: %.1f%% of limit (OOM risk)", v)
			},
		},
	}
}

func BiolatencyP99SsdRules() []Threshold {
	return []Threshold{
		// Tier 2 histogram-based thresholds (biolatency, runqlat, gethostlatency, cachestat)
		{
			Metric: "biolatency_p99_ssd", Category: categoryDisk,
			Warning: 5, Critical: 25, // milliseconds
			Evaluator: histogramP99Evaluator(report.CollectorBiolatency, false),
			Message: func(v float64) string {
				return fmt.Sprintf("Block I/O p99 latency (SSD): %.1fms", v)
			},
		},
		{
			Metric: "biolatency_p99_hdd", Category: categoryDisk,
			Warning: 50, Critical: 200, // milliseconds
			Evaluator: histogramP99Evaluator(report.CollectorBiolatency, true),
			Message: func(v float64) string {
				return fmt.Sprintf("Block I/O p99 latency (HDD): %.1fms", v)
			},
		},
		{
			Metric: "runqlat_p99", Category: categoryCPU,
			Warning: 10, Critical: 50, // milliseconds
			Evaluator: histogramP99Evaluator("runqlat", false),
			Message: func(v float64) string {
				return fmt.Sprintf("Run queue latency p99: %.1fms (scheduler delay)", v)
			},
		},
	}
}

func dnsLatencyP99Rules() []Threshold {
	return []Threshold{
		{
			Metric: "dns_latency_p99", Category: categoryNetwork,
			Warning: 50, Critical: 200, // milliseconds
			Evaluator: histogramP99Evaluator("gethostlatency", false),
			Message: func(v float64) string {
				return fmt.Sprintf("DNS lookup latency p99: %.1fms", v)
			},
		},
		{
			Metric: "cache_miss_ratio", Category: categoryMemory,
			Warning: 5, Critical: 15, // percentage
			Evaluator: func(r *report.Report) (float64, bool) {
				for _, results := range r.Categories {
					for _, res := range results {
						if res.Collector == "cachestat" {
							for _, h := range res.Histograms {
								if h.Name == "cache_miss_ratio" {
									return h.Mean, true
								}
							}
						}
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("Page cache miss ratio: %.1f%%", v)
			},
		},
		// PSI thresholds (CPU and I/O)
		{
			Metric: "cpu_psi_pressure", Category: categoryCPU,
			Warning: 5.0, Critical: 25.0,
			Evaluator: func(r *report.Report) (float64, bool) {
				// CPU PSI is read from /proc/pressure/cpu
				if cpu, ok := dataOf[report.CPUData](r, "cpu"); ok {
					if psiMeasured(cpu.PSIAvailable, cpu.PSISome10, cpu.PSISome60) && cpu.PSISome10 > 0 {
						return cpu.PSISome10, true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("CPU PSI pressure: %.1f%% (some tasks stalling on CPU)", v)
			},
		},
	}
}

func IoPsiPressureRules() []Threshold {
	return []Threshold{
		{
			Metric: "io_psi_pressure", Category: categoryDisk,
			Warning: 10.0, Critical: 50.0,
			Evaluator: func(r *report.Report) (float64, bool) {
				if disk, ok := dataOf[report.DiskData](r, "disk"); ok {
					if psiMeasured(disk.PSIAvailable, disk.PSISome10, disk.PSISome60) && disk.PSISome10 > 0 {
						return disk.PSISome10, true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("I/O PSI pressure: %.1f%% (tasks stalling on I/O)", v)
			},
		},
		// Disk average latency
		{
			Metric: "disk_avg_latency", Category: categoryDisk,
			Warning: 5, Critical: 50, // ms; conservative for mixed SSD/HDD
			Evaluator: func(r *report.Report) (float64, bool) {
				if disk, ok := dataOf[report.DiskData](r, "disk"); ok {
					var maxLat float64
					for _, dev := range disk.Devices {
						maxLat = max(maxLat, dev.AvgLatencyMs)
					}
					if maxLat > 0 {
						return maxLat, true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("Disk average I/O latency: %.1fms", v)
			},
		},
		// Network errors per second
		{
			Metric: "network_errors_per_sec", Category: categoryNetwork,
			Warning: 10, Critical: 100,
			Evaluator: func(r *report.Report) (float64, bool) {
				if net, ok := dataOf[report.NetworkData](r, "network"); ok {
					var maxRate float64
					for _, iface := range net.Interfaces {
						maxRate = max(maxRate, iface.ErrorsPerSec)
					}
					if maxRate > 0 {
						return maxRate, true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("Network errors: %.1f/sec", v)
			},
		},
	}
}

func ConntrackUsagePctRules() []Threshold {
	return []Threshold{
		// Conntrack table usage
		{
			Metric: "conntrack_usage_pct", Category: categoryNetwork,
			Warning: 70, Critical: 90,
			Evaluator: func(r *report.Report) (float64, bool) {
				if net, ok := dataOf[report.NetworkData](r, "network"); ok {
					if net.Conntrack != nil && net.Conntrack.Max > 0 {
						return net.Conntrack.UsagePct, true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("Conntrack table usage: %.1f%%", v)
			},
		},
		// Softnet drops rate (packets dropped by kernel network stack per second)
		{
			Metric: "softnet_dropped", Category: categoryNetwork,
			Warning: 1, Critical: 100,
			Evaluator: func(r *report.Report) (float64, bool) {
				if net, ok := dataOf[report.NetworkData](r, "network"); ok && net.Softnet != nil {
					if net.Softnet.DropRate > 0 {
						return net.Softnet.DropRate, true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("Softnet packets dropped: %.1f/s (kernel can't keep up with NIC)", v)
			},
		},
		// Listen overflows rate (accept queue full per second)
		{
			Metric: "listen_overflows", Category: categoryNetwork,
			Warning: 1, Critical: 100,
			Evaluator: func(r *report.Report) (float64, bool) {
				if net, ok := dataOf[report.NetworkData](r, "network"); ok && net.TCPExt != nil {
					if net.TCPExt.ListenOverflowRate > 0 {
						return net.TCPExt.ListenOverflowRate, true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("Listen queue overflows: %.1f/s (backlog too small or missing reuseport)", v)
			},
		},
	}
}

func NicRxDiscardsRules() []Threshold {
	return []Threshold{
		// NIC RX discards (ring buffer overflow)
		{
			Metric: "nic_rx_discards", Category: categoryNetwork,
			Warning: 100, Critical: 10000,
			Evaluator: func(r *report.Report) (float64, bool) {
				if net, ok := dataOf[report.NetworkData](r, "network"); ok {
					var maxDiscards int64
					for _, iface := range net.Interfaces {
						maxDiscards = max(maxDiscards, iface.RxDiscards)
					}
					if maxDiscards > 0 {
						return float64(maxDiscards), true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("NIC RX discards: %.0f (ring buffer overflow — increase with ethtool -G)", v)
			},
		},
		// CLOSE_WAIT sockets (application not closing connections)
		{
			Metric: "tcp_close_wait", Category: categoryNetwork,
			Warning: 1, Critical: 100,
			Evaluator: func(r *report.Report) (float64, bool) {
				if net, ok := dataOf[report.NetworkData](r, "network"); ok && net.TCP != nil {
					if net.TCP.CloseWaitCount > 0 {
						return float64(net.TCP.CloseWaitCount), true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("CLOSE_WAIT sockets: %.0f (application not closing connections after remote FIN)", v)
			},
		},
		// Softnet time squeeze rate (NAPI budget exhausted per second)
		{
			Metric: "softnet_time_squeeze", Category: categoryNetwork,
			Warning: 1, Critical: 100,
			Evaluator: func(r *report.Report) (float64, bool) {
				if net, ok := dataOf[report.NetworkData](r, "network"); ok && net.Softnet != nil {
					if net.Softnet.SqueezeRate > 0 {
						return net.Softnet.SqueezeRate, true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("Softnet time_squeeze: %.1f/s (NAPI budget exhausted — increase netdev_budget)", v)
			},
		},
	}
}

func tcpAbortOnMemoryRules() []Threshold {
	return []Threshold{
		// TCPAbortOnMemory rate (connections aborted per second due to memory pressure)
		{
			Metric: "tcp_abort_on_memory", Category: categoryNetwork,
			Warning: 0.1, Critical: 1,
			Evaluator: func(r *report.Report) (float64, bool) {
				if net, ok := dataOf[report.NetworkData](r, "network"); ok && net.TCPExt != nil {
					if net.TCPExt.TCPAbortMemRate > 0 {
						return net.TCPExt.TCPAbortMemRate, true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("TCPAbortOnMemory: %.2f/s (connections killed by kernel due to TCP memory pressure)", v)
			},
		},
		// IRQ imbalance (uneven NET_RX distribution across CPUs)
		{
			Metric: "irq_imbalance", Category: categoryNetwork,
			Warning: 5, Critical: 20,
			Evaluator: func(r *report.Report) (float64, bool) {
				if net, ok := dataOf[report.NetworkData](r, "network"); ok && net.Softnet != nil && len(net.Softnet.IRQDistribution) > 1 && multiQueueNetwork(net) {
					minDelta := net.Softnet.IRQDistribution[0].NetRxDelta
					maxDelta := minDelta
					for _, d := range net.Softnet.IRQDistribution[1:] {
						maxDelta = max(maxDelta, d.NetRxDelta)
						minDelta = min(minDelta, d.NetRxDelta)
					}
					if minDelta < 100 {
						return 0, false
					}
					return float64(maxDelta) / float64(minDelta), true
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("IRQ imbalance: max/min ratio %.1fx (enable RPS or configure IRQ affinity)", v)
			},
		},
		// UDP receive buffer error rate (drops per second)
		{
			Metric: "udp_rcvbuf_errors", Category: categoryNetwork,
			Warning: 1, Critical: 100,
			Evaluator: func(r *report.Report) (float64, bool) {
				if net, ok := dataOf[report.NetworkData](r, "network"); ok && net.UDP != nil {
					if net.UDP.RcvbufErrRate > 0 {
						return net.UDP.RcvbufErrRate, true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("UDP receive buffer errors: %.1f/s (increase rmem_max and application SO_RCVBUF)", v)
			},
		},
	}
}

func tcpRcvqDropRules() []Threshold {
	return []Threshold{
		// TCP Recv-Q drops (application not reading ESTABLISHED sockets fast enough)
		{
			Metric: "tcp_rcvq_drop", Category: categoryNetwork,
			Warning: 1, Critical: 100,
			Evaluator: func(r *report.Report) (float64, bool) {
				if net, ok := dataOf[report.NetworkData](r, "network"); ok && net.TCPExt != nil {
					if net.TCPExt.TCPRcvQDropRate > 0 {
						return net.TCPExt.TCPRcvQDropRate, true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("TCP Recv-Q drops: %.1f/s (application not reading from sockets fast enough)", v)
			},
		},
		// TCP Zero Window drops
		{
			Metric: "tcp_zero_window_drop", Category: categoryNetwork,
			Warning: 1, Critical: 50,
			Evaluator: func(r *report.Report) (float64, bool) {
				if net, ok := dataOf[report.NetworkData](r, "network"); ok && net.TCPExt != nil {
					if net.TCPExt.TCPZeroWindowDropRate > 0 {
						return net.TCPExt.TCPZeroWindowDropRate, true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("TCP zero-window drops: %.1f/s (receiver advertised window=0, app not consuming data)", v)
			},
		},
		// Listen queue saturation (accept queue filling up)
		{
			Metric: "listen_queue_saturation", Category: categoryNetwork,
			Warning: 70, Critical: 90,
			Evaluator: func(r *report.Report) (float64, bool) {
				if net, ok := dataOf[report.NetworkData](r, "network"); ok {
					var maxFill float64
					for _, ls := range net.ListenSockets {
						maxFill = max(maxFill, ls.FillPct)
					}
					if maxFill > 0 {
						return maxFill, true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("Listen queue fill: %.0f%% (accept queue near capacity — add SO_REUSEPORT or more worker threads)", v)
			},
		},
	}
}

func GpuNicCrossNumaRules() []Threshold {
	return []Threshold{
		// GPU-NIC cross-NUMA (PCIe topology mismatch)
		{
			Metric: "gpu_nic_cross_numa", Category: "system",
			Warning: 1, Critical: 1,
			Evaluator: func(r *report.Report) (float64, bool) {
				if topo, ok := dataOf[report.PCIeTopology](r, "system"); ok {
					if len(topo.CrossNUMAPairs) > 0 {
						return float64(len(topo.CrossNUMAPairs)), true
					}
				}
				return 0, false
			},
			Message: func(v float64) string {
				return fmt.Sprintf("GPU-NIC cross-NUMA: %.0f pair(s) on different NUMA nodes (PCIe DMA penalty)", v)
			},
		},
	}
}
