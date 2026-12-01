package analysis

import "github.com/snmp161/melisa/internal/report"

// ComputeUSEMetrics calculates USE methodology metrics from collected data.
// Maps to: CPU, Memory, Disk, Network × {Utilization, Saturation, Errors}

func ComputeUSEMetrics(reportData *report.Report) map[string]report.USEMetric {
	resources := make(map[string]report.USEMetric)

	if cpu, ok := dataOf[report.CPUData](reportData, categoryCPU); ok {
		resources[string(categoryCPU)] = report.USEMetric{
			Utilization: 100 - cpu.IdlePct,
			Saturation:  computeCPUSaturation(cpu),
			Errors:      0, // CPU errors are rare
		}
	}
	if mem, ok := dataOf[report.MemoryData](reportData, categoryMemory); ok {
		utilization := 0.0
		if mem.TotalBytes > 0 {
			utilization = float64(mem.TotalBytes-mem.AvailableBytes) / float64(mem.TotalBytes) * 100
		}
		resources[string(categoryMemory)] = report.USEMetric{
			Utilization: utilization,
			Saturation:  computeMemSaturation(mem),
			Errors:      0, // MajorFaults is cumulative since boot, not a current error count
		}
	}
	if disk, ok := dataOf[report.DiskData](reportData, categoryDisk); ok {
		resources[string(categoryDisk)] = report.USEMetric{
			Utilization: computeDiskUtilization(disk),
			Saturation:  computeDiskSaturation(disk),
			Errors:      0,
		}
	}
	if net, ok := dataOf[report.NetworkData](reportData, categoryNetwork); ok {
		resources[string(categoryNetwork)] = report.USEMetric{
			Utilization: 0, // Requires link speed, which we may not have
			Saturation:  computeNetSaturation(net),
			Errors:      computeNetErrors(net),
		}
	}

	forEachData(reportData, "container", func(container *report.ContainerData) {
		if container.Runtime == "none" {
			return
		}
		if container.CPUQuota > 0 && container.CPUPeriod > 0 {
			if throttlingPct, ok := containerThrottlingPct(container); ok {
				allowedCPURatio := float64(container.CPUQuota) / float64(container.CPUPeriod)
				throttledSec := float64(container.CPUThrottledTimeDelta) / 1e6
				utilization := throttledSec / (allowedCPURatio * container.CPUWindowSeconds) * 100
				if utilization > 100 {
					utilization = 100
				}
				resources["container_cpu"] = report.USEMetric{Utilization: utilization, Saturation: throttlingPct}
			}
		}
		if container.MemoryLimit > 0 {
			resources["container_memory"] = report.USEMetric{
				Utilization: float64(container.MemoryUsage) / float64(container.MemoryLimit) * 100,
			}
		}
	})
	return resources
}

func computeCPUSaturation(cpu *report.CPUData) float64 {
	// Run queue saturation: load avg / num CPUs
	if cpu.NumCPUs > 0 {
		ratio := cpu.LoadAvg1 / float64(cpu.NumCPUs)
		if ratio > 1.0 {
			return (ratio - 1.0) * 100 // percentage over capacity
		}
	}
	return 0
}

func computeMemSaturation(mem *report.MemoryData) float64 {
	// Swap usage as saturation indicator
	if mem.SwapTotalBytes > 0 {
		return float64(mem.SwapUsedBytes) / float64(mem.SwapTotalBytes) * 100
	}
	return 0
}

func computeDiskUtilization(disk *report.DiskData) float64 {
	// Maximum IOTimeMs across devices
	var maxUtil float64
	for _, dev := range disk.Devices {
		// IOTimeMs is in ms per second of sampling; 1000 = 100% utilization
		util := float64(dev.IOTimeMs) / 10.0 // rough percentage
		if util > maxUtil {
			maxUtil = util
		}
	}
	if maxUtil > 100 {
		maxUtil = 100
	}
	return maxUtil
}

func computeDiskSaturation(disk *report.DiskData) float64 {
	if disk.SampleIntervalMs <= 0 {
		return 0
	}
	maxSaturation := 0.0
	for _, dev := range disk.Devices {
		if dev.QueueDepth <= 0 {
			continue
		}
		averageQueue := float64(dev.WeightedIOMs) / float64(disk.SampleIntervalMs)
		saturation := averageQueue / float64(dev.QueueDepth) * 100
		if saturation > maxSaturation {
			maxSaturation = saturation
		}
	}
	return maxSaturation
}

func computeNetSaturation(net *report.NetworkData) float64 {
	saturation := 0.0
	if net.TCP != nil {
		saturation += net.TCP.RetransRate
	}
	if net.TCPExt != nil {
		saturation += net.TCPExt.ListenOverflowRate
	}
	if net.Softnet != nil {
		saturation += net.Softnet.DropRate + net.Softnet.SqueezeRate
	}
	for _, iface := range net.Interfaces {
		saturation += iface.ErrorsPerSec
	}
	return saturation
}

func computeNetErrors(net *report.NetworkData) int {
	// Use delta-based error rates (per second), not cumulative counters.
	// ErrorsPerSec is computed from two-point sampling in the network collector.
	totalRate := 0.0
	for _, iface := range net.Interfaces {
		totalRate += iface.ErrorsPerSec
	}
	if net.TCP != nil {
		totalRate += net.TCP.RetransRate
	}
	return int(totalRate)
}

func containerThrottlingPct(container *report.ContainerData) (float64, bool) {
	if container.CPUWindowSeconds <= 0 || container.CPUPeriodsDelta <= 0 {
		return 0, false
	}
	return float64(container.CPUThrottledPeriodsDelta) / float64(container.CPUPeriodsDelta) * 100, true
}
