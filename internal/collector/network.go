// Network collector (Tier 1): /proc/net/dev, /proc/net/snmp,
// ss connection stats, TCP sysctl parameters, congestion control.
package collector

import (
	"bufio"
	"context"
	"fmt"
	"github.com/snmp161/melisa/internal/report"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// NetworkCollector gathers network metrics from procfs (Tier 1).
type NetworkCollector struct {
	procRoot string
	sysRoot  string // /sys root for sysfs access (testable)
	cmdRun   CommandRunner
}

func NewNetworkCollector(procRoot, sysRoot string, runner CommandRunner) *NetworkCollector {
	return &NetworkCollector{procRoot: procRoot, sysRoot: sysRoot, cmdRun: runner}
}

func (*NetworkCollector) Name() string              { return string(report.CollectorNetworkStats) }
func (*NetworkCollector) Category() report.Category { return report.CategoryNetwork }
func (c *NetworkCollector) Available() Availability {
	return Availability{Tier: 1}
}

func (c *NetworkCollector) Collect(ctx context.Context, cfg CollectConfig) (*report.Result, error) {
	start := time.Now()
	data := &report.NetworkData{}
	var resultErrors sourceErrors

	// Two-point sampling for rates: first sample before interval
	ifaces1, err := c.parseNetDev()
	if err != nil {
		return nil, err
	}
	snmp1 := &report.NetworkData{}
	c.parseSNMP(snmp1)
	irqSample1 := c.readNetRxSoftirqs()
	softnet1, softnetErrors := c.parseSoftnetStat()
	resultErrors = append(resultErrors, softnetErrors...)
	netstat1 := &report.NetworkData{}
	c.parseNetstat(netstat1)

	interval := cfg.SampleInterval
	if interval == 0 {
		interval = 1 * time.Second
	}
	select {
	case <-time.After(interval):
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	// /proc/net/dev — interface statistics (second sample)
	data.Interfaces, err = c.parseNetDev()
	if err != nil {
		return nil, err
	}

	// /proc/net/snmp — TCP + UDP protocol stats (second sample for rate)
	c.parseSNMP(data)

	setNetworkBaselineRates(data, snmp1, ifaces1, interval)

	// ss — connection state summary
	c.parseSSConnections(ctx, data)

	// Initialize sub-structs
	data.Sysctls = &report.NetworkSysctls{}
	data.TCPExt = &report.TCPExtendedStats{}
	data.UDP = &report.UDPStats{}
	data.Softnet = &report.SoftnetData{}
	data.SocketMem = &report.SocketMemStats{}

	c.readNetworkSysctls(data.Sysctls, &resultErrors)

	// Conntrack table stats
	conntrack, conntrackErrors := c.parseConntrack()
	data.Conntrack = conntrack
	resultErrors = append(resultErrors, conntrackErrors...)

	// Softnet stats (per-CPU packet processing)
	data.Softnet.Stats, softnetErrors = c.parseSoftnetStat()
	resultErrors = append(resultErrors, softnetErrors...)

	// IRQ distribution (two-point delta — reuse pre/post interval samples)
	data.Softnet.IRQDistribution = c.computeIRQDistribution(irqSample1)

	// Extended TCP stats from /proc/net/netstat
	c.parseNetstat(data)

	setExtendedNetworkRates(data, snmp1, softnet1, netstat1, interval)

	// Listen queue depths + ESTABLISHED Recv-Q saturation
	c.parseListenQueues(ctx, data)

	// Socket memory and orphan info from /proc/net/sockstat
	c.parseSockstat(data)

	// NIC hardware details (driver, queues, ring buffer, RPS, bond)
	c.enrichNICDetails(ctx, data, &resultErrors)

	return &report.Result{
		Collector: c.Name(),
		Category:  c.Category(),
		Tier:      1,
		StartTime: start,
		EndTime:   time.Now(),
		Data:      data,
		Errors:    resultErrors,
	}, nil
}

// parseNetDev reads interface counters from /proc/net/dev. It returns an
// error when the file cannot be read or lists no valid interface: every
// network namespace has at least the loopback interface. Malformed lines
// are skipped.
func (c *NetworkCollector) parseNetDev() ([]report.NetworkInterface, error) {
	path := filepath.Join(c.procRoot, "net", "dev")
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	var ifaces []report.NetworkInterface
	scanner := bufio.NewScanner(f)
	lineNum := 0

	for scanner.Scan() {
		lineNum++
		if lineNum <= 2 { // skip header lines
			continue
		}
		line := scanner.Text()
		// Format: "  iface: rx_bytes rx_packets rx_errs rx_drop ... tx_bytes tx_packets tx_errs tx_drop ..."
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		name := strings.TrimSpace(parts[0])
		fields := strings.Fields(parts[1])
		if len(fields) < 16 {
			continue
		}

		var v [12]int64
		valid := true
		for _, i := range []int{0, 1, 2, 3, 8, 9, 10, 11} {
			n, err := strconv.ParseInt(fields[i], 10, 64)
			if err != nil {
				valid = false
				break
			}
			v[i] = n
		}
		if !valid {
			continue
		}

		ifaces = append(ifaces, report.NetworkInterface{
			Name:      name,
			RxBytes:   v[0],
			RxPackets: v[1],
			RxErrors:  v[2],
			RxDropped: v[3],
			TxBytes:   v[8],
			TxPackets: v[9],
			TxErrors:  v[10],
			TxDropped: v[11],
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if len(ifaces) == 0 {
		return nil, fmt.Errorf("parse %s: no interfaces", path)
	}
	return ifaces, nil
}

// parseSNMP reads both TCP and UDP stats from /proc/net/snmp in a single pass.
func (c *NetworkCollector) parseSNMP(data *report.NetworkData) {
	file, err := os.Open(filepath.Join(c.procRoot, "net", "snmp"))
	if err != nil {
		return
	}
	defer func() { _ = file.Close() }()
	data.TCP = &report.TCPStats{}
	var tcpHeaders, udpHeaders []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		switch fields[0] {
		case "Tcp:":
			if tcpHeaders == nil {
				tcpHeaders = fields[1:]
			} else {
				applyTCPSNMPValues(data.TCP, tcpHeaders, fields[1:])
			}
		case "Udp:":
			if udpHeaders == nil {
				udpHeaders = fields[1:]
			} else {
				if data.UDP == nil {
					data.UDP = &report.UDPStats{}
				}
				applyUDPSNMPValues(data.UDP, udpHeaders, fields[1:])
			}
		}
	}
}

func applyTCPSNMPValues(tcp *report.TCPStats, headers, values []string) {
	for i, header := range headers {
		if i >= len(values) {
			break
		}
		value, _ := strconv.Atoi(values[i])
		switch header {
		case "CurrEstab":
			tcp.CurrEstab = value
		case "ActiveOpens":
			tcp.ActiveOpens = value
		case "PassiveOpens":
			tcp.PassiveOpens = value
		case "RetransSegs":
			tcp.RetransSegs = value
		case "InErrs":
			tcp.InErrs = value
		case "OutRsts":
			tcp.OutRsts = value
		}
	}
}

func applyUDPSNMPValues(udp *report.UDPStats, headers, values []string) {
	for i, header := range headers {
		if i >= len(values) {
			break
		}
		value, _ := strconv.ParseInt(values[i], 10, 64)
		switch header {
		case "RcvbufErrors":
			udp.RcvbufErrors = value
		case "SndbufErrors":
			udp.SndbufErrors = value
		case "InErrors":
			udp.InErrors = value
		}
	}
}

func (c *NetworkCollector) parseSSConnections(ctx context.Context, data *report.NetworkData) {
	// `ss -s` for summary
	out, err := c.cmdRun.Run(ctx, "ss", "-s")
	if err != nil {
		return
	}

	for line := range strings.SplitSeq(string(out), "\n") {
		line = strings.TrimSpace(line)
		// "TCP:   1234 (estab 56, closed 78, orphaned 0, timewait 90)"
		if strings.HasPrefix(line, "TCP:") {
			// Extract timewait and closewait from parenthetical
			if idx := strings.Index(line, "timewait "); idx >= 0 {
				rest := line[idx+len("timewait "):]
				end := strings.IndexAny(rest, ",)")
				if end > 0 {
					data.TCP.TimeWaitCount, _ = strconv.Atoi(rest[:end])
				}
			}
		}
	}

	// `ss -tn state close-wait` for close-wait count
	out2, err := c.cmdRun.Run(ctx, "ss", "-tn", "state", "close-wait")
	if err == nil {
		lines := strings.Split(strings.TrimSpace(string(out2)), "\n")
		if len(lines) > 1 {
			data.TCP.CloseWaitCount = len(lines) - 1 // subtract header
		}
	}
}

// parseConntrack reads conntrack table usage from procfs.
func (c *NetworkCollector) parseConntrack() (*report.ConntrackStats, sourceErrors) {
	var resultErrors sourceErrors
	var count, maxCount int64
	setSysctlInt64(c.procRoot, "sys/net/netfilter/nf_conntrack_count", &count, &resultErrors)
	setSysctlInt64(c.procRoot, "sys/net/netfilter/nf_conntrack_max", &maxCount, &resultErrors)
	if maxCount == 0 {
		return nil, resultErrors
	}
	stats := &report.ConntrackStats{
		Count:    count,
		Max:      maxCount,
		UsagePct: float64(count) / float64(maxCount) * 100,
	}
	setSysctlInt64(c.procRoot, "sys/net/netfilter/nf_conntrack_drop", &stats.Drops, &resultErrors)
	setSysctlInt64(c.procRoot, "sys/net/netfilter/nf_conntrack_insert_failed", &stats.InsertFailed, &resultErrors)
	setSysctlInt64(c.procRoot, "sys/net/netfilter/nf_conntrack_early_drop", &stats.EarlyDrop, &resultErrors)
	return stats, resultErrors
}

// computeIRQDistribution computes per-CPU NET_RX softirq delta from pre/post interval samples.
// The first sample is taken before the interval sleep in Collect(), the second after.
func (c *NetworkCollector) computeIRQDistribution(sample1 []int64) []report.IRQDistribution {
	if sample1 == nil {
		return nil
	}
	sample2 := c.readNetRxSoftirqs()
	if sample2 == nil || len(sample2) != len(sample1) {
		return nil
	}

	var dist []report.IRQDistribution
	for i := range sample1 {
		delta := sample2[i] - sample1[i]
		if delta <= 0 {
			continue
		}
		dist = append(dist, report.IRQDistribution{
			CPU:        i,
			NetRxDelta: delta,
		})
	}
	return dist
}

// readNetRxSoftirqs parses /proc/softirqs and returns NET_RX counts per CPU.
func (c *NetworkCollector) readNetRxSoftirqs() []int64 {
	f, err := os.Open(filepath.Join(c.procRoot, "softirqs"))
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(strings.TrimSpace(line), "NET_RX:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return nil
		}
		var counts []int64
		for _, f := range fields[1:] {
			v, _ := strconv.ParseInt(f, 10, 64)
			counts = append(counts, v)
		}
		return counts
	}
	return nil
}

// parseNetstat reads /proc/net/netstat for TcpExt counters.
func (c *NetworkCollector) parseNetstat(data *report.NetworkData) {
	f, err := os.Open(filepath.Join(c.procRoot, "net", "netstat"))
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()

	scanner := bufio.NewScanner(f)
	buf := make([]byte, 0, 64*1024) // netstat lines can be very long
	scanner.Buffer(buf, 256*1024)

	var tcpExtHeaders []string
	for scanner.Scan() {
		line := scanner.Text()
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		if fields[0] == "TcpExt:" {
			if tcpExtHeaders == nil {
				tcpExtHeaders = fields[1:]
			} else {
				vals := fields[1:]
				for i, header := range tcpExtHeaders {
					if i >= len(vals) {
						break
					}
					v, _ := strconv.ParseInt(vals[i], 10, 64)
					if data.TCPExt == nil {
						data.TCPExt = &report.TCPExtendedStats{}
					}
					ext := data.TCPExt
					switch header {
					case "ListenOverflows":
						ext.ListenOverflows = v
					case "ListenDrops":
						ext.ListenDrops = v
					case "TCPAbortOnMemory":
						ext.TCPAbortOnMemory = v
					case "TCPOFOQueue":
						ext.TCPOFOQueue = v
					case "PruneCalled":
						ext.PruneCalled = v
					case "TCPRcvQDrop":
						ext.TCPRcvQDrop = v
					case "TCPZeroWindowDrop":
						ext.TCPZeroWindowDrop = v
					case "TCPToZeroWindowAdv":
						ext.TCPToZeroWindowAdv = v
					case "TCPFromZeroWindowAdv":
						ext.TCPFromZeroWindowAdv = v
					}
				}
				break
			}
		}
	}
}

// enrichNICDetails adds hardware-level info to each interface.
func (c *NetworkCollector) enrichNICDetails(ctx context.Context, data *report.NetworkData, resultErrors *sourceErrors) {
	for i := range data.Interfaces {
		iface := &data.Interfaces[i]
		name := iface.Name
		if name == "lo" || strings.HasPrefix(name, "veth") || strings.HasPrefix(name, "docker") || strings.HasPrefix(name, "br-") {
			continue
		}

		sysNetDir := filepath.Join(c.sysRoot, "class", "net", name)
		enrichNICSysfs(iface, sysNetDir)
		c.enrichNICCommands(ctx, iface, resultErrors)
	}
}

// parseRingBuffer extracts current/max RX ring buffer from ethtool -g output.
func (*NetworkCollector) parseRingBuffer(output string, iface *report.NetworkInterface) {
	lines := strings.Split(output, "\n")
	inPreset := false
	inCurrent := false
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.Contains(line, "Pre-set") {
			inPreset = true
			inCurrent = false
			continue
		}
		if strings.Contains(line, "Current") {
			inCurrent = true
			inPreset = false
			continue
		}
		if after, ok := strings.CutPrefix(line, "RX:"); ok {
			val, _ := strconv.Atoi(strings.TrimSpace(after))
			if inPreset {
				iface.RingRxMax = val
			} else if inCurrent {
				iface.RingRxCur = val
			}
		}
	}
}

// parseListenQueues collects accept queue depths and ESTABLISHED recv-Q saturation.
func (c *NetworkCollector) parseListenQueues(ctx context.Context, data *report.NetworkData) {
	// ss -tnl: LISTEN sockets with Recv-Q (current queue) and Send-Q (backlog)
	out, err := c.cmdRun.Run(ctx, "ss", "-tnl")
	if err == nil {
		for line := range strings.SplitSeq(string(out), "\n") {
			fields := strings.Fields(line)
			// State Recv-Q Send-Q Local-Address:Port Peer-Address:Port
			if len(fields) < 5 || fields[0] != "LISTEN" {
				continue
			}
			recvQ, _ := strconv.Atoi(fields[1])
			sendQ, _ := strconv.Atoi(fields[2])
			if sendQ > 0 {
				fillPct := float64(recvQ) / float64(sendQ) * 100
				if fillPct >= 50 { // only report sockets with >= 50% fill
					data.ListenSockets = append(data.ListenSockets, report.ListenSocket{
						LocalAddr: fields[3],
						RecvQ:     recvQ,
						SendQ:     sendQ,
						FillPct:   fillPct,
					})
				}
			}
		}
	}

	// ss -tn state established: count sockets with non-zero Recv-Q
	// Non-zero Recv-Q on ESTABLISHED = app not reading fast enough
	out2, err := c.cmdRun.Run(ctx, "ss", "-tn", "state", "established")
	if err == nil {
		for line := range strings.SplitSeq(string(out2), "\n") {
			fields := strings.Fields(line)
			// Recv-Q Send-Q Local-Address:Port Peer-Address:Port
			if len(fields) < 4 {
				continue
			}
			recvQ, _ := strconv.Atoi(fields[0])
			if recvQ > 65536 { // > 64KB queued = significant backpressure
				data.RecvQSaturated++
			}
		}
	}
}

// parseSockstat reads /proc/net/sockstat for socket memory and orphan counts.
func (c *NetworkCollector) parseSockstat(data *report.NetworkData) {
	f, err := os.Open(filepath.Join(c.procRoot, "net", "sockstat"))
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		// Format: "TCP: inuse 123 orphan 4 tw 567 alloc 890 mem 12"
		if fields[0] == "TCP:" {
			if data.SocketMem == nil {
				data.SocketMem = &report.SocketMemStats{}
			}
			for i := 1; i+1 < len(fields); i += 2 {
				v, _ := strconv.Atoi(fields[i+1])
				switch fields[i] {
				case "inuse":
					data.SocketMem.TCPInUse = v
				case "orphan":
					data.SocketMem.TCPOrphans = v
				case "mem":
					data.SocketMem.TCPMemPages = v
				}
			}
		}
		if fields[0] == "UDP:" {
			if data.SocketMem == nil {
				data.SocketMem = &report.SocketMemStats{}
			}
			for i := 1; i+1 < len(fields); i += 2 {
				v, _ := strconv.Atoi(fields[i+1])
				if fields[i] == "inuse" {
					data.SocketMem.UDPInUse = v
				}
			}
		}
	}
}

// countDirs counts subdirectories matching a prefix in a given path.
func countDirs(basePath, prefix string) int {
	entries, err := os.ReadDir(basePath)
	if err != nil {
		return 0
	}
	count := 0
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), prefix) {
			count++
		}
	}
	return count
}
