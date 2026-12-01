package collector

import (
	"context"
	"encoding/json"
	"github.com/snmp161/melisa/internal/report"
	"strings"
	"testing"
)

const collectorFuzzInputLimit = 8 * 1024

func marshalCollectorFuzzResult(t *testing.T, value any, err error) {
	t.Helper()
	if err != nil {
		return
	}
	if _, err := json.Marshal(value); err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
}

func FuzzPSIParsers(f *testing.F) {
	f.Add([]byte("some avg10=0.00 avg60=1.00\nfull avg10=0.00 avg60=0.00\n"))
	f.Add([]byte("some avg10=nan\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > collectorFuzzInputLimit {
			t.Skip()
		}
		root := t.TempDir()
		writeCollectorFixture(t, root, "pressure/cpu", string(data))
		writeCollectorFixture(t, root, "pressure/io", string(data))
		writeCollectorFixture(t, root, "pressure/memory", string(data))

		cpu := &report.CPUData{}
		marshalCollectorFuzzResult(t, cpu, newCPUCollector(root).parseCPUPSI(cpu))
		disk := &report.DiskData{}
		marshalCollectorFuzzResult(t, disk, NewDiskCollector(root, root).parseIOPSI(disk))
		memory := &report.MemoryData{}
		marshalCollectorFuzzResult(t, memory, NewMemoryCollector(root, root).parsePSI(memory))
	})
}

func FuzzProcfsParsers(f *testing.F) {
	f.Add([]byte("cpu 1 2 3 4 5 6 7 8 0 0\nctxt 100\n"))
	f.Add([]byte("MemTotal: 1000 kB\nMemAvailable: 500 kB\n"))
	f.Add([]byte("some invalid data\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > collectorFuzzInputLimit {
			t.Skip()
		}
		raw := string(data)
		procRoot := t.TempDir()
		sysRoot := t.TempDir()
		writeCollectorFixture(t, sysRoot, "devices/system/cpu/possible", "0-2\n")
		writeCollectorFixture(t, sysRoot, "devices/system/cpu/online", "0-2\n")

		variant := 0
		if len(data) > 0 {
			variant = int(data[0]) % 6
		}
		switch variant {
		case 0:
			writeCollectorFixture(t, procRoot, "stat", raw)
			collector := newCPUCollector(procRoot)
			aggregate, perCPU, switches, err := collector.readProcStat()
			marshalCollectorFuzzResult(t, []any{aggregate, perCPU, switches}, err)
		case 1:
			writeCollectorFixture(t, procRoot, "meminfo", raw)
			writeCollectorFixture(t, procRoot, "vmstat", raw)
			collector := NewMemoryCollector(procRoot, sysRoot)
			data := &report.MemoryData{}
			marshalCollectorFuzzResult(t, data, collector.parseMeminfo(data))
			marshalCollectorFuzzResult(t, collector.parseVmstatFull(data), nil)
			marshalCollectorFuzzResult(t, collector.parseVmstatRaw(), nil)
		case 2:
			writeCollectorFixture(t, procRoot, "diskstats", raw)
			collector := NewDiskCollector(procRoot, sysRoot)
			stats, err := collector.readDiskStats()
			marshalCollectorFuzzResult(t, stats, err)
		case 3:
			writeCollectorFixture(t, procRoot, "net/dev", raw)
			writeCollectorFixture(t, procRoot, "net/snmp", raw)
			writeCollectorFixture(t, procRoot, "net/netstat", raw)
			writeCollectorFixture(t, procRoot, "net/softnet_stat", raw)
			collector := NewNetworkCollector(procRoot, sysRoot, &mockCommandRunner{})
			interfaces, err := collector.parseNetDev()
			marshalCollectorFuzzResult(t, interfaces, err)
			data := &report.NetworkData{}
			collector.parseSNMP(data)
			collector.parseNetstat(data)
			stats, sourceErrors := collector.parseSoftnetStat()
			marshalCollectorFuzzResult(t, []any{data, stats, sourceErrors}, nil)
		case 4:
			writeCollectorFixture(t, procRoot, "buddyinfo", raw)
			collector := NewMemoryCollector(procRoot, sysRoot)
			marshalCollectorFuzzResult(t, collector.parseBuddyinfo(), nil)
		case 5:
			writeCollectorFixture(t, sysRoot, "devices/system/node/node0/meminfo", raw)
			writeCollectorFixture(t, sysRoot, "devices/system/node/node0/numastat", raw)
			writeCollectorFixture(t, sysRoot, "devices/system/node/node0/distance", raw)
			writeCollectorFixture(t, sysRoot, "devices/system/node/node0/cpulist", raw)
			collector := NewMemoryCollector(procRoot, sysRoot)
			marshalCollectorFuzzResult(t, collector.parseNUMAStats(), nil)
		}
	})
}

func FuzzScalarParsers(f *testing.F) {
	f.Add([]byte("8 0 sda 1 0 1 1 1 0 1 1 1 1 1 1\n"))
	f.Add([]byte("nan\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > collectorFuzzInputLimit {
			t.Skip()
		}
		raw := string(data)
		stats, err := parseDiskStatsFields(strings.Fields(raw))
		marshalCollectorFuzzResult(t, stats, err)

		procRoot := t.TempDir()
		writeCollectorFixture(t, procRoot, "loadavg", raw)
		la1, la5, la15 := newCPUCollector(procRoot).readLoadAvg()
		marshalCollectorFuzzResult(t, []float64{la1, la5, la15}, nil)

		iface := &report.NetworkInterface{Name: "eth0"}
		marshalCollectorFuzzResult(t, iface, parseNICDiscards(raw, "ixgbe", iface))

		runner := &mockCommandRunner{outputs: map[string][]byte{
			"df -P -T":                            []byte(raw),
			"dmesg --level=err,warn -T --nopager": []byte(raw),
		}, errors: map[string]error{}}
		collector := newSystemCollectorWithRunner(procRoot, procRoot, runner)
		marshalCollectorFuzzResult(t, collector.collectFilesystems(context.Background()), nil)
		marshalCollectorFuzzResult(t, collector.collectDmesg(context.Background()), nil)
	})
}

func FuzzSystemBlockParser(f *testing.F) {
	f.Add([]byte("100\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > collectorFuzzInputLimit {
			t.Skip()
		}
		sysRoot := t.TempDir()
		writeCollectorFixture(t, sysRoot, "block/sda/size", string(data))
		writeCollectorFixture(t, sysRoot, "block/sda/queue/rotational", string(data))
		writeCollectorFixture(t, sysRoot, "block/sda/device/model", string(data))
		collector := NewSystemCollector(sysRoot, sysRoot)
		marshalCollectorFuzzResult(t, collector.collectBlockDevices(), nil)
	})
}
