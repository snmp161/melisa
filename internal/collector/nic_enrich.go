package collector

import (
	"context"
	"fmt"
	"github.com/snmp161/melisa/internal/report"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func enrichNICSysfs(iface *report.NetworkInterface, sysNetDir string) {
	if speedBytes, err := os.ReadFile(filepath.Join(sysNetDir, "speed")); err == nil {
		trimmed := strings.TrimSpace(string(speedBytes))
		if trimmed != "" && trimmed != "-1" {
			iface.Speed = trimmed + "Mbps"
		}
	}
	if mtuBytes, err := os.ReadFile(filepath.Join(sysNetDir, "mtu")); err == nil {
		iface.MTU, _ = strconv.Atoi(strings.TrimSpace(string(mtuBytes)))
	}

	iface.RxQueues = countDirs(filepath.Join(sysNetDir, "queues"), "rx-")
	iface.TxQueues = countDirs(filepath.Join(sysNetDir, "queues"), "tx-")
	if rpsCPUs, err := os.ReadFile(filepath.Join(sysNetDir, "queues", "rx-0", "rps_cpus")); err == nil {
		trimmed := strings.TrimSpace(string(rpsCPUs))
		trimmed = strings.ReplaceAll(trimmed, ",", "")
		trimmed = strings.TrimLeft(trimmed, "0")
		iface.RPSEnabled = trimmed != "" && trimmed != "0"
	}
	masterPath := filepath.Join(sysNetDir, "master")
	if info, err := os.Stat(masterPath); err == nil && info.IsDir() {
		iface.BondSlave = true
	}
	if xpsCPUs, err := os.ReadFile(filepath.Join(sysNetDir, "queues", "tx-0", "xps_cpus")); err == nil {
		trimmed := strings.TrimSpace(string(xpsCPUs))
		trimmed = strings.ReplaceAll(trimmed, ",", "")
		trimmed = strings.TrimLeft(trimmed, "0")
		iface.XPSEnabled = trimmed != "" && trimmed != "0"
	}
}

func (c *NetworkCollector) enrichNICCommands(ctx context.Context, iface *report.NetworkInterface, resultErrors *sourceErrors) {
	name := iface.Name
	driver := ""
	if out, err := c.cmdRun.Run(ctx, "ethtool", "-i", name); err == nil {
		for line := range strings.SplitSeq(string(out), "\n") {
			if value, ok := strings.CutPrefix(line, "driver:"); ok {
				driver = strings.TrimSpace(value)
				iface.Driver = driver
			}
		}
	}
	if out, err := c.cmdRun.Run(ctx, "ethtool", "-g", name); err == nil {
		c.parseRingBuffer(string(out), iface)
	}
	if out, err := c.cmdRun.Run(ctx, "ethtool", "-k", name); err == nil {
		parseNICOffloads(string(out), iface)
	}
	if out, err := c.cmdRun.Run(ctx, "ethtool", "-c", name); err == nil {
		parseNICCoalescing(string(out), iface)
	}
	if out, err := c.cmdRun.Run(ctx, "ethtool", "-S", name); err == nil {
		resultErrors.add(parseNICDiscards(string(out), driver, iface))
	} else {
		resultErrors.add(fmt.Errorf("unavailable ethtool -S %s: %w", name, err))
	}
}

func parseNICOffloads(output string, iface *report.NetworkInterface) {
	for line := range strings.SplitSeq(output, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "tcp-segmentation-offload:") {
			iface.TSOEnabled = strings.Contains(line, " on")
		}
		if strings.HasPrefix(line, "generic-receive-offload:") {
			iface.GROEnabled = strings.Contains(line, " on")
		}
		if strings.HasPrefix(line, "generic-segmentation-offload:") {
			iface.GSOEnabled = strings.Contains(line, " on")
		}
	}
}

func parseNICCoalescing(output string, iface *report.NetworkInterface) {
	for line := range strings.SplitSeq(output, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "rx-usecs:") {
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				iface.CoalesceRxUsecs, _ = strconv.Atoi(parts[1])
			}
		}
		if strings.HasPrefix(line, "Adaptive RX:") {
			iface.CoalesceAdaptRx = strings.Contains(line, " on")
		}
	}
}
