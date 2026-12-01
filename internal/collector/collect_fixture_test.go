package collector

import (
	"context"
	"errors"
	"github.com/snmp161/melisa/internal/report"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeCollectorFixture(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("mkdir fixture: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
}

func TestDiskCollectorCollectFixtures(t *testing.T) {
	collector := NewDiskCollector("../../testdata/proc", "../../testdata/sys")
	cfg := DefaultConfig()
	cfg.SampleInterval = time.Millisecond
	result, err := collector.Collect(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	data, ok := result.Data.(*report.DiskData)
	if !ok || len(data.Devices) == 0 {
		t.Fatalf("disk data = %#v", result.Data)
	}
	if data.Devices[0].Scheduler == "" || data.Devices[0].QueueDepth == 0 {
		t.Errorf("sysfs enrichment missing: %+v", data.Devices[0])
	}
}

func TestDiskCollectorCollectCancellationAndMissingSource(t *testing.T) {
	collector := NewDiskCollector("../../testdata/proc", "../../testdata/sys")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cfg := DefaultConfig()
	cfg.SampleInterval = time.Hour
	if _, err := collector.Collect(ctx, cfg); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation error = %v", err)
	}

	collector = NewDiskCollector(t.TempDir(), t.TempDir())
	if _, err := collector.Collect(context.Background(), DefaultConfig()); err == nil {
		t.Fatal("missing diskstats was accepted")
	}
}

func TestNetworkCollectorCollectFixturesAndConfiguredSysRoot(t *testing.T) {
	sysRoot := t.TempDir()
	writeCollectorFixture(t, sysRoot, "class/net/eth0/speed", "1000\n")
	writeCollectorFixture(t, sysRoot, "class/net/eth0/mtu", "1500\n")
	writeCollectorFixture(t, sysRoot, "class/net/eth0/queues/rx-0/rps_cpus", "1\n")
	writeCollectorFixture(t, sysRoot, "class/net/eth0/queues/tx-0/xps_cpus", "1\n")

	runner := &mockCommandRunner{outputs: map[string][]byte{
		"ethtool -i eth0":          []byte("driver: fixture-nic\n"),
		"ss -s":                    []byte("Total: 10\nTCP: 5 (estab 3)\n"),
		"ss -tnl":                  []byte("State Recv-Q Send-Q Local Address:Port Peer Address:Port\nLISTEN 5 10 0.0.0.0:80 0.0.0.0:*\n"),
		"ss -tn state established": []byte("Recv-Q Send-Q Local Address:Port Peer Address:Port\n1 0 127.0.0.1:80 127.0.0.1:50000\n"),
	}, errors: map[string]error{}}
	collector := NewNetworkCollector("../../testdata/proc", sysRoot, runner)
	cfg := DefaultConfig()
	cfg.SampleInterval = time.Millisecond
	result, err := collector.Collect(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	data, ok := result.Data.(*report.NetworkData)
	if !ok {
		t.Fatalf("network data type = %T", result.Data)
	}
	var eth0 *report.NetworkInterface
	for i := range data.Interfaces {
		if data.Interfaces[i].Name == "eth0" {
			eth0 = &data.Interfaces[i]
		}
	}
	if eth0 == nil {
		t.Fatal("eth0 is missing")
	}
	if eth0.Speed != "1000Mbps" || eth0.MTU != 1500 || eth0.Driver != "fixture-nic" {
		t.Errorf("configured sysroot/driver enrichment = %+v", eth0)
	}
	if !eth0.RPSEnabled || !eth0.XPSEnabled {
		t.Errorf("queue enrichment = %+v", eth0)
	}
	if data.TCPExt == nil || data.Softnet == nil || data.Sysctls == nil {
		t.Fatalf("network sub-structures missing: %+v", data)
	}
}

func TestNetworkCollectorCollectCancellation(t *testing.T) {
	collector := NewNetworkCollector("../../testdata/proc", t.TempDir(), &mockCommandRunner{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cfg := DefaultConfig()
	cfg.SampleInterval = time.Hour
	if _, err := collector.Collect(ctx, cfg); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation error = %v", err)
	}
}

func TestSystemCollectorCollectFixtures(t *testing.T) {
	procRoot := t.TempDir()
	sysRoot := t.TempDir()
	writeCollectorFixture(t, procRoot, "version", "Linux version 6.1.0-fixture\n")
	writeCollectorFixture(t, procRoot, "cmdline", "root=/dev/sda1 quiet\n")
	writeCollectorFixture(t, procRoot, "uptime", "123.45 0.00\n")
	writeCollectorFixture(t, sysRoot, "block/sda/size", "2097152\n")
	writeCollectorFixture(t, sysRoot, "block/sda/queue/rotational", "1\n")
	writeCollectorFixture(t, sysRoot, "block/sda/device/model", "Fixture Disk\n")

	runner := &mockCommandRunner{outputs: map[string][]byte{
		"df -P -T":                            []byte("Filesystem Type 1024-blocks Used Available Capacity Mounted on\n/dev/sda1 ext4 1000000 250000 750000 25% /\n"),
		"dmesg --level=err,warn -T --nopager": []byte("[Mon Jan 1] error: fixture failure\n[Mon Jan 1] warning: fixture warning\n"),
	}, errors: map[string]error{}}
	collector := newSystemCollectorWithRunner(procRoot, sysRoot, runner)
	collector.osReleasePath = filepath.Join(procRoot, "os-release")
	writeCollectorFixture(t, procRoot, "os-release", "PRETTY_NAME=\"Fixture Linux\"\n")

	result, err := collector.Collect(context.Background(), DefaultConfig())
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	info, ok := result.Data.(*report.SystemInfo)
	if !ok {
		t.Fatalf("system data type = %T", result.Data)
	}
	if info.OS != "Fixture Linux" || info.Kernel == "" || info.BootParams == "" || info.UptimeSeconds != 123 {
		t.Errorf("system identity = %+v", info)
	}
	if len(info.Filesystems) != 1 || info.Filesystems[0].UsedPct != 25 {
		t.Errorf("filesystems = %+v", info.Filesystems)
	}
	if len(info.BlockDevices) != 1 || info.BlockDevices[0].Type != "hdd" || info.BlockDevices[0].SizeGB != 1 {
		t.Errorf("block devices = %+v", info.BlockDevices)
	}
	if len(info.DmesgErrors) != 2 || info.DmesgErrors[0].Level != "err" {
		t.Errorf("dmesg = %+v", info.DmesgErrors)
	}
}

func TestCPUCollectorCollectCancellation(t *testing.T) {
	collector := newCPUCollector("../../testdata/proc")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cfg := DefaultConfig()
	cfg.SampleInterval = time.Hour
	if _, err := collector.Collect(ctx, cfg); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation error = %v", err)
	}
}

func TestExecCommandRunner(t *testing.T) {
	output, err := (&ExecCommandRunner{}).Run(context.Background(), "printf", "fixture")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if string(output) != "fixture" {
		t.Fatalf("output = %q", output)
	}
}
