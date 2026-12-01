package analysis

import "github.com/snmp161/melisa/internal/report"

func recommendCPUSaturation(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachData(reportData, categoryCPU, func(cpu *report.CPUData) {
		if cpu.LoadAvg1/float64(max(cpu.NumCPUs, 1)) > 2.0 {
			recs = append(recs, report.Recommendation{
				Category: categoryCPU, Type: recommendationFix,
				Title:          "CPU saturation detected — investigate high-CPU processes",
				Commands:       []string{"melisa collect --profile deep --focus stacks"},
				Persistent:     []string{},
				ExpectedImpact: "Identify CPU-bound bottleneck",
				Evidence:       formatEvidence("load_avg_1=%.2f, num_cpus=%d", cpu.LoadAvg1, cpu.NumCPUs),
				Source:         "Brendan Gregg, Systems Performance ch.6",
			})
		}
	})
	return recs
}

func recommendCFSLatency(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachData(reportData, categoryCPU, func(cpu *report.CPUData) {
		if cpu.SchedLatencyNS > 24000000 {
			recs = append(recs, report.Recommendation{
				Category: categoryCPU, Type: recommendationOptimization,
				Title: "Reduce CFS scheduling latency for interactive workloads",
				Commands: []string{
					"sysctl -w kernel.sched_latency_ns=6000000",
					"sysctl -w kernel.sched_min_granularity_ns=750000",
				},
				Persistent: []string{
					"echo 'kernel.sched_latency_ns=6000000' >> /etc/sysctl.d/99-melisa.conf",
					"echo 'kernel.sched_min_granularity_ns=750000' >> /etc/sysctl.d/99-melisa.conf",
				},
				ExpectedImpact: "Lower tail latency for latency-sensitive workloads",
				Evidence:       formatEvidence("sched_latency_ns=%d", cpu.SchedLatencyNS),
				Source:         "Linux kernel CFS documentation",
			})
		}
	})
	return recs
}
