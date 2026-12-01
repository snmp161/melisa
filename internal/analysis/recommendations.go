package analysis

import (
	"cmp"
	"fmt"
	"github.com/snmp161/melisa/internal/report"
	"slices"
	"strconv"
	"strings"
)

const (
	categoryCPU     = report.CategoryCPU
	categoryDisk    = report.CategoryDisk
	categoryMemory  = report.CategoryMemory
	categoryNetwork = report.CategoryNetwork

	recommendationFix          = report.RecommendationFix
	recommendationOptimization = report.RecommendationOptimization
	sourceNetworkPerformance   = "Brendan Gregg, Systems Performance ch.10"
)

type recommendationRule struct {
	ID       string
	Type     report.RecommendationType
	Evaluate func(*report.Report) []report.Recommendation
}

func recommendationRules() []recommendationRule {
	return []recommendationRule{
		{ID: "cpu_saturation", Type: recommendationFix, Evaluate: recommendCPUSaturation},
		{ID: "cfs_latency", Type: recommendationOptimization, Evaluate: recommendCFSLatency},
		{ID: "swappiness", Type: recommendationFix, Evaluate: recommendSwappiness},
		{ID: "dirty_ratio", Type: recommendationFix, Evaluate: recommendDirtyRatio},
		{ID: "overcommit", Type: recommendationOptimization, Evaluate: recommendOvercommit},
		{ID: "direct_reclaim", Type: recommendationFix, Evaluate: recommendDirectReclaim},
		{ID: "thp_splits", Type: recommendationFix, Evaluate: recommendTHPSplits},
		{ID: "numa_miss", Type: recommendationFix, Evaluate: recommendNUMAMiss},
		{ID: "compaction_stalls", Type: recommendationFix, Evaluate: recommendCompactionStalls},
		{ID: "bbr", Type: recommendationOptimization, Evaluate: recommendBBR},
		{ID: "tcp_retransmissions", Type: recommendationFix, Evaluate: recommendTCPRetransmissions},
		{ID: "somaxconn", Type: recommendationOptimization, Evaluate: recommendSomaxconn},
		{ID: "tcp_rmem", Type: recommendationOptimization, Evaluate: recommendTCPRmem},
		{ID: "tcp_wmem", Type: recommendationOptimization, Evaluate: recommendTCPWmem},
		{ID: "time_wait_reuse", Type: recommendationFix, Evaluate: recommendTimeWaitReuse},
		{ID: "syn_backlog", Type: recommendationOptimization, Evaluate: recommendSYNBacklog},
		{ID: "conntrack", Type: recommendationFix, Evaluate: recommendConntrack},
		{ID: "nic_ring", Type: recommendationFix, Evaluate: recommendNICRing},
		{ID: "listen_overflows", Type: recommendationFix, Evaluate: recommendListenOverflows},
		{ID: "netdev_backlog", Type: recommendationFix, Evaluate: recommendNetdevBacklog},
		{ID: "buffer_maximums", Type: recommendationOptimization, Evaluate: recommendBufferMaximums},
		{ID: "ephemeral_ports", Type: recommendationOptimization, Evaluate: recommendEphemeralPorts},
		{ID: "slow_start_idle", Type: recommendationOptimization, Evaluate: recommendSlowStartIdle},
		{ID: "tcp_fast_open", Type: recommendationOptimization, Evaluate: recommendTCPFastOpen},
		{ID: "netdev_budget", Type: recommendationFix, Evaluate: recommendNetdevBudget},
		{ID: "udp_rmem", Type: recommendationFix, Evaluate: recommendUDPRmem},
		{ID: "recvq_saturation", Type: recommendationFix, Evaluate: recommendRecvQSaturation},
		{ID: "listen_queue", Type: recommendationFix, Evaluate: recommendListenQueue},
		{ID: "zero_window", Type: recommendationFix, Evaluate: recommendZeroWindow},
		{ID: "arp_thresholds", Type: recommendationOptimization, Evaluate: recommendARPThresholds},
		{ID: "prune_called", Type: recommendationFix, Evaluate: recommendPruneCalled},
		{ID: "ssd_scheduler", Type: recommendationOptimization, Evaluate: recommendSSDScheduler},
		{ID: "hdd_scheduler", Type: recommendationOptimization, Evaluate: recommendHDDScheduler},
		{ID: "thp_always", Type: recommendationOptimization, Evaluate: recommendTHPAlways},
		{ID: "min_free_kbytes", Type: recommendationOptimization, Evaluate: recommendMinFreeKbytes},
	}
}

// GenerateRecommendations evaluates the stable rule catalog and assigns deterministic priorities.
func GenerateRecommendations(reportData *report.Report) []report.Recommendation {
	rules := recommendationRules()
	slices.SortStableFunc(rules, func(a, b recommendationRule) int {
		return cmp.Or(cmp.Compare(a.Type, b.Type), cmp.Compare(a.ID, b.ID))
	})

	var recs []report.Recommendation
	for _, rule := range rules {
		recs = append(recs, rule.Evaluate(reportData)...)
	}
	for i := range recs {
		recs[i].Priority = i + 1
	}
	return recs
}

func forEachNetworkData(reportData *report.Report, fn func(*report.NetworkData)) {
	forEachData(reportData, categoryNetwork, func(data *report.NetworkData) {
		if data.Sysctls != nil {
			fn(data)
		}
	})
}

func formatEvidence(format string, args ...any) string {
	return fmt.Sprintf(format, args...)
}

// isLowTCPBuffer checks if a tcp_rmem/wmem string has a max value below 4MB.
// Format: "min default max" (e.g., "4096 87380 6291456").
func isLowTCPBuffer(buf string) bool {
	if buf == "" {
		return false
	}
	fields := strings.Fields(buf)
	if len(fields) < 3 {
		return false
	}
	maxVal, err := strconv.Atoi(fields[2])
	if err != nil {
		return false
	}
	return maxVal < 4194304
}
