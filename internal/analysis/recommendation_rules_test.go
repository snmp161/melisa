package analysis

import (
	"github.com/snmp161/melisa/internal/report"
	"reflect"
	"testing"
)

//nolint:gosec // Synthetic TCP memory settings are not credentials.
func richRecommendationReport() *report.Report {
	tcpMemory := "1 2 3"
	cpu := &report.CPUData{NumCPUs: 1, LoadAvg1: 4, SchedLatencyNS: 25000000}
	memory := &report.MemoryData{
		Swappiness: 60, SwapUsedBytes: 100, DirtyRatio: 30, OvercommitMemory: 0,
		THPEnabled: "always", THPDefrag: "always", TotalBytes: 32 * 1024 * 1024 * 1024, MinFreeKbytes: 32768,
		NUMANodes: []report.NUMANode{{Node: 1, MissRatio: 10, NumaHit: 100, NumaMiss: 20, CPUs: "0-3"}},
		Reclaim: &report.ReclaimStats{
			DirectReclaimRate: 2, THPSplitRate: 2, CompactStallRate: 2,
			PgscanDirect: 10, AllocstallTotal: 20, CompactStall: 5, CompactFail: 1,
		},
	}
	network := &report.NetworkData{
		Sysctls: &report.NetworkSysctls{
			CongestionCtrl: "cubic", SomaxConn: 128,
			TCPRmem: "4096 87380 2097152", TCPWmem: "4096 65536 2097152",
			TCPTWReuse: 0, TCPMaxSynBacklog: 100, NetdevMaxBacklog: 100,
			RmemMax: 100, WmemMax: 100, IPLocalPortRange: "1024 20000",
			TCPSlowStartAfterIdle: 1, TCPFastOpen: 0, NetdevBudget: 100,
			NetdevBudgetUsecs: 100, ARPGcThresh3: 1024, TCPMem: tcpMemory,
		},
		TCP:       &report.TCPStats{RetransRate: 2, TimeWaitCount: 5000},
		Conntrack: &report.ConntrackStats{Count: 80, Max: 100, UsagePct: 80},
		TCPExt: &report.TCPExtendedStats{
			ListenOverflows: 1, ListenDrops: 1, PruneCalled: 1,
			TCPZeroWindowDropRate: 1, TCPToZeroWindowAdv: 1,
		},
		Interfaces: []report.NetworkInterface{{Name: "eth0", RingRxCur: 100, RingRxMax: 1000, RxDiscards: 1, Driver: "ixgbe"}},
		Softnet:    &report.SoftnetData{Stats: []report.SoftnetStats{{CPU: 0, Dropped: 1, TimeSqueeze: 1}}},
		UDP:        &report.UDPStats{RcvbufErrors: 1}, RecvQSaturated: 1,
		ListenSockets: []report.ListenSocket{{LocalAddr: "0.0.0.0:80", RecvQ: 80, SendQ: 100, FillPct: 80}},
	}
	disk := &report.DiskData{Devices: []report.DiskDevice{
		{Name: "sda", Scheduler: "cfq", Rotational: false},
		{Name: "sdb", Scheduler: "deadline", Rotational: true},
	}}
	return &report.Report{Categories: map[string][]report.Result{
		"cpu":     {{Data: cpu}},
		"memory":  {{Data: memory}},
		"network": {{Data: network}},
		"disk":    {{Data: disk}},
	}}
}

func TestEveryRecommendationRuleIndependently(t *testing.T) {
	rules := recommendationRules()
	if len(rules) != 35 {
		t.Fatalf("rule count = %d, want 35", len(rules))
	}
	seen := make(map[string]bool, len(rules))
	for _, rule := range rules {
		if seen[rule.ID] {
			t.Fatalf("duplicate rule ID %q", rule.ID)
		}
		seen[rule.ID] = true
		t.Run(rule.ID, func(t *testing.T) {
			recs := rule.Evaluate(richRecommendationReport())
			if len(recs) == 0 {
				t.Fatal("rule did not produce a recommendation on its rich fixture")
			}
			for _, rec := range recs {
				if rec.Type != rule.Type {
					t.Errorf("type = %q, want %q", rec.Type, rule.Type)
				}
				if rec.Title == "" || rec.Evidence == "" {
					t.Errorf("incomplete recommendation: %+v", rec)
				}
			}
		})
	}
}

func TestRecommendationRulesIgnoreEmptyReport(t *testing.T) {
	for _, rule := range recommendationRules() {
		t.Run(rule.ID, func(t *testing.T) {
			if recs := rule.Evaluate(&report.Report{}); len(recs) != 0 {
				t.Fatalf("empty report produced recommendations: %+v", recs)
			}
		})
	}
}

func TestRecommendationPrioritiesAreDeterministic(t *testing.T) {
	first := GenerateRecommendations(richRecommendationReport())
	second := GenerateRecommendations(richRecommendationReport())
	if len(first) != len(second) || len(first) != 35 {
		t.Fatalf("recommendation count = %d/%d, want 35", len(first), len(second))
	}
	seenOptimization := false
	for i, rec := range first {
		if rec.Priority != i+1 {
			t.Errorf("priority[%d] = %d, want %d", i, rec.Priority, i+1)
		}
		if rec.Type == "optimization" {
			seenOptimization = true
		}
		if seenOptimization && rec.Type == "fix" {
			t.Errorf("fix follows optimization at index %d", i)
			break
		}
	}
	for i := range first {
		if !reflect.DeepEqual(first[i], second[i]) {
			t.Fatalf("recommendations differ at %d: %+v vs %+v", i, first[i], second[i])
		}
	}
}
