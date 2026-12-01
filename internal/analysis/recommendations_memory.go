package analysis

import (
	"fmt"
	"github.com/snmp161/melisa/internal/report"
)

func recommendSwappiness(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachData(reportData, categoryMemory, func(mem *report.MemoryData) {
		if mem.Swappiness > 30 && mem.SwapUsedBytes > 0 {
			recs = append(recs, report.Recommendation{
				Category: categoryMemory, Type: recommendationFix,
				Title:          "Reduce swappiness for database/latency-sensitive workloads",
				Commands:       []string{"sysctl -w vm.swappiness=10"},
				Persistent:     []string{"echo 'vm.swappiness=10' >> /etc/sysctl.d/99-melisa.conf"},
				ExpectedImpact: "Reduce swap-induced latency spikes",
				Evidence:       formatEvidence("swappiness=%d, swap_used=%d", mem.Swappiness, mem.SwapUsedBytes),
				Source:         "Brendan Gregg, Systems Performance ch.7",
			})
		}
	})
	return recs
}

func recommendDirtyRatio(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachData(reportData, categoryMemory, func(mem *report.MemoryData) {
		if mem.DirtyRatio > 20 {
			recs = append(recs, report.Recommendation{
				Category: categoryMemory, Type: recommendationFix,
				Title: "Lower dirty_ratio to prevent write stalls",
				Commands: []string{
					"sysctl -w vm.dirty_ratio=10",
					"sysctl -w vm.dirty_background_ratio=5",
				},
				Persistent: []string{
					"echo 'vm.dirty_ratio=10' >> /etc/sysctl.d/99-melisa.conf",
					"echo 'vm.dirty_background_ratio=5' >> /etc/sysctl.d/99-melisa.conf",
				},
				ExpectedImpact: "Reduce periodic write stalls on heavy I/O workloads",
				Evidence:       formatEvidence("dirty_ratio=%d", mem.DirtyRatio),
				Source:         "Linux kernel documentation (vm.dirty_ratio)",
			})
		}
	})
	return recs
}

func recommendOvercommit(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachData(reportData, categoryMemory, func(mem *report.MemoryData) {
		if mem.OvercommitMemory == 0 {
			recs = append(recs, report.Recommendation{
				Category: categoryMemory, Type: recommendationOptimization,
				Title:          "Consider disabling memory overcommit for production",
				Commands:       []string{"sysctl -w vm.overcommit_memory=2"},
				Persistent:     []string{"echo 'vm.overcommit_memory=2' >> /etc/sysctl.d/99-melisa.conf"},
				ExpectedImpact: "Prevent OOM kills by enforcing commit limit",
				Evidence:       formatEvidence("overcommit_memory=%d", mem.OvercommitMemory),
				Source:         "Linux kernel documentation",
			})
		}
	})
	return recs
}

func recommendDirectReclaim(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachData(reportData, categoryMemory, func(mem *report.MemoryData) {
		if mem.Reclaim != nil && mem.Reclaim.DirectReclaimRate > 0 {
			recs = append(recs, report.Recommendation{
				Category: categoryMemory, Type: recommendationFix,
				Title: "Direct reclaim active — increase watermark reserves",
				Commands: []string{
					"sysctl -w vm.watermark_scale_factor=200",
					"sysctl -w vm.min_free_kbytes=131072",
				},
				Persistent: []string{
					"echo 'vm.watermark_scale_factor=200' >> /etc/sysctl.d/99-melisa.conf",
					"echo 'vm.min_free_kbytes=131072' >> /etc/sysctl.d/99-melisa.conf",
				},
				ExpectedImpact: "Trigger kswapd earlier, prevent applications from blocking on page reclaim",
				Evidence:       formatEvidence("direct_reclaim_rate=%.0f/s, pgscan_direct=%d, allocstall=%d", mem.Reclaim.DirectReclaimRate, mem.Reclaim.PgscanDirect, mem.Reclaim.AllocstallTotal),
				Source:         "Linux VM subsystem, Brendan Gregg Systems Performance ch.7",
			})
		}
	})
	return recs
}

func recommendTHPSplits(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachData(reportData, categoryMemory, func(mem *report.MemoryData) {
		if mem.Reclaim != nil && mem.Reclaim.THPSplitRate > 1 && mem.THPEnabled == "always" {
			recs = append(recs, report.Recommendation{
				Category: categoryMemory, Type: recommendationFix,
				Title: "THP splits detected with THP=always — switch to madvise",
				Commands: []string{
					"echo madvise > /sys/kernel/mm/transparent_hugepage/enabled",
					"echo defer+madvise > /sys/kernel/mm/transparent_hugepage/defrag",
				},
				ExpectedImpact: "Eliminate THP compaction stalls and TLB thrashing from forced splits",
				Evidence:       formatEvidence("thp_split_rate=%.1f/s, thp_enabled=%s, thp_defrag=%s", mem.Reclaim.THPSplitRate, mem.THPEnabled, mem.THPDefrag),
				Source:         "Linux THP documentation, PostgreSQL/MySQL best practices",
			})
		}
	})
	return recs
}

func recommendNUMAMiss(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachData(reportData, categoryMemory, func(mem *report.MemoryData) {
		for _, node := range mem.NUMANodes {
			if node.MissRatio > 5 {
				recs = append(recs, report.Recommendation{
					Category: categoryMemory, Type: recommendationFix,
					Title: fmt.Sprintf("NUMA node %d has %.1f%% miss ratio — cross-node memory access", node.Node, node.MissRatio),
					Commands: []string{
						"# Pin critical processes to correct NUMA node:",
						fmt.Sprintf("# numactl --cpunodebind=%d --membind=%d <command>", node.Node, node.Node),
						"# Or enable automatic NUMA balancing:",
						"sysctl -w kernel.sched_numa_balancing=1",
					},
					Persistent:     []string{"echo 'kernel.sched_numa_balancing=1' >> /etc/sysctl.d/99-melisa.conf"},
					ExpectedImpact: "Reduce cross-NUMA memory access (30-50% latency penalty per hop)",
					Evidence:       formatEvidence("node%d: miss_ratio=%.1f%%, hit=%d, miss=%d, cpus=%s", node.Node, node.MissRatio, node.NumaHit, node.NumaMiss, node.CPUs),
					Source:         "Linux NUMA, Brendan Gregg Systems Performance ch.7",
				})
				break
			}
		}
	})
	return recs
}

func recommendCompactionStalls(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachData(reportData, categoryMemory, func(mem *report.MemoryData) {
		if mem.Reclaim != nil && mem.Reclaim.CompactStallRate > 1 {
			recs = append(recs, report.Recommendation{
				Category: categoryMemory, Type: recommendationFix,
				Title: "Compaction stalls detected — memory fragmented",
				Commands: []string{
					"echo 1 > /proc/sys/vm/compact_memory",
					"sysctl -w vm.extfrag_threshold=500",
				},
				ExpectedImpact: "Reduce allocation latency from memory fragmentation",
				Evidence:       formatEvidence("compact_stall_rate=%.1f/s, compact_stall=%d, compact_fail=%d", mem.Reclaim.CompactStallRate, mem.Reclaim.CompactStall, mem.Reclaim.CompactFail),
				Source:         "Linux VM compaction, kernel mm documentation",
			})
		}
	})
	return recs
}

func recommendTHPAlways(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachData(reportData, categoryMemory, func(mem *report.MemoryData) {
		if mem.THPEnabled == "always" {
			recs = append(recs, report.Recommendation{
				Category: categoryMemory, Type: recommendationOptimization,
				Title: "Consider disabling THP for latency-sensitive workloads",
				Commands: []string{
					"echo madvise > /sys/kernel/mm/transparent_hugepage/enabled",
				},
				Persistent:     []string{"echo 'echo madvise > /sys/kernel/mm/transparent_hugepage/enabled' >> /etc/rc.local"},
				ExpectedImpact: "Eliminate THP compaction stalls and latency spikes",
				Evidence:       formatEvidence("transparent_hugepage=%s", mem.THPEnabled),
				Source:         "Brendan Gregg, Systems Performance ch.7",
			})
		}
	})
	return recs
}

func recommendMinFreeKbytes(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachData(reportData, categoryMemory, func(mem *report.MemoryData) {
		if mem.TotalBytes > 16*1024*1024*1024 && mem.MinFreeKbytes > 0 && mem.MinFreeKbytes < 65536 {
			recs = append(recs, report.Recommendation{
				Category: categoryMemory, Type: recommendationOptimization,
				Title:          "Increase vm.min_free_kbytes for large memory system",
				Commands:       []string{"sysctl -w vm.min_free_kbytes=131072"},
				Persistent:     []string{"echo 'vm.min_free_kbytes=131072' >> /etc/sysctl.d/99-melisa.conf"},
				ExpectedImpact: "Reduce direct reclaim stalls under memory pressure",
				Evidence:       formatEvidence("min_free_kbytes=%d, total_bytes=%d", mem.MinFreeKbytes, mem.TotalBytes),
				Source:         "Brendan Gregg, Systems Performance ch.7",
			})
		}
	})
	return recs
}
