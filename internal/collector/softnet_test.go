package collector

import (
	"strings"
	"testing"
)

func TestParseSoftnetStatUsesCPUColumn(t *testing.T) {
	procRoot := t.TempDir()
	lineCPU2 := "00000002 00000003 00000004 00000000 00000000 00000000 00000000 00000000 00000000 00000000 00000000 00000000 00000002 00000000 00000000\n"
	lineCPU7 := "00000005 00000000 00000001 00000000 00000000 00000000 00000000 00000000 00000000 00000000 00000000 00000000 00000007 00000000 00000000\n"
	writeCollectorFixture(t, procRoot, "net/softnet_stat", lineCPU2+lineCPU7)
	collector := NewNetworkCollector(procRoot, t.TempDir(), &mockCommandRunner{})
	stats, resultErrors := collector.parseSoftnetStat()
	if len(resultErrors) != 0 {
		t.Fatalf("unexpected errors: %v", resultErrors)
	}
	if len(stats) != 2 || stats[0].CPU != 2 || stats[1].CPU != 7 {
		t.Fatalf("stats = %+v", stats)
	}
	if stats[0].Processed != 2 || stats[0].Dropped != 3 || stats[0].TimeSqueeze != 4 {
		t.Fatalf("first CPU counters = %+v", stats[0])
	}
}

func TestParseSoftnetStatRejectsInvalidCPUColumn(t *testing.T) {
	for _, test := range []struct {
		name string
		cpu  string
		want string
	}{
		{name: "negative", cpu: "-0000001", want: "negative CPU ID"},
		{name: "signed 32-bit overflow", cpu: "80000000", want: "value out of range"},
		{name: "invalid", cpu: "not-a-cpu", want: "invalid syntax"},
	} {
		t.Run(test.name, func(t *testing.T) {
			fields := make([]string, 15)
			for i := range fields {
				fields[i] = "00000000"
			}
			fields[12] = test.cpu
			procRoot := t.TempDir()
			writeCollectorFixture(t, procRoot, "net/softnet_stat", strings.Join(fields, " ")+"\n")
			collector := NewNetworkCollector(procRoot, t.TempDir(), &mockCommandRunner{})
			stats, resultErrors := collector.parseSoftnetStat()
			if len(stats) != 0 {
				t.Fatalf("stats = %+v, want invalid row rejected", stats)
			}
			if len(resultErrors) != 1 || !strings.Contains(resultErrors[0], test.want) {
				t.Fatalf("errors = %v, want substring %q", resultErrors, test.want)
			}
		})
	}
}

func TestParseSoftnetStatRejectsLineOrderWithOfflineCPUs(t *testing.T) {
	procRoot := t.TempDir()
	sysRoot := t.TempDir()
	writeCollectorFixture(t, procRoot, "net/softnet_stat", "00000001 00000000 00000000 00000000 00000000 00000000 00000000 00000000 00000000 00000000 00000000 00000000 00000000\n")
	writeCollectorFixture(t, sysRoot, "devices/system/cpu/possible", "0-7\n")
	writeCollectorFixture(t, sysRoot, "devices/system/cpu/online", "0-1\n")
	collector := NewNetworkCollector(procRoot, sysRoot, &mockCommandRunner{})
	stats, resultErrors := collector.parseSoftnetStat()
	if stats != nil {
		t.Fatalf("stats = %+v, want unavailable", stats)
	}
	if len(resultErrors) != 1 || !strings.Contains(resultErrors[0], "not all CPUs are online") {
		t.Fatalf("errors = %v", resultErrors)
	}
}
