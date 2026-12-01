package analysis

import (
	"fmt"
	"github.com/snmp161/melisa/internal/report"
	"strconv"
	"strings"
)

func recommendEphemeralPorts(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachNetworkData(reportData, func(net *report.NetworkData) {
		sc := net.Sysctls
		if sc.IPLocalPortRange != "" {
			fields := strings.Fields(sc.IPLocalPortRange)
			if len(fields) == 2 {
				lo, _ := strconv.Atoi(fields[0])
				hi, _ := strconv.Atoi(fields[1])
				if hi-lo < 40000 {
					recs = append(recs, report.Recommendation{
						Category: categoryNetwork, Type: recommendationOptimization,
						Title: "Expand ephemeral port range",
						Commands: []string{
							"sysctl -w net.ipv4.ip_local_port_range='1024 65535'",
						},
						Persistent:     []string{"echo 'net.ipv4.ip_local_port_range=1024 65535' >> /etc/sysctl.d/99-melisa.conf"},
						ExpectedImpact: "More ports for outbound connections (prevents EADDRNOTAVAIL under load)",
						Evidence:       formatEvidence("ip_local_port_range=%s (%d ports)", sc.IPLocalPortRange, hi-lo),
						Source:         "RHEL 9 Network Performance Tuning",
					})
				}
			}
		}
	})
	return recs
}

func recommendSlowStartIdle(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachNetworkData(reportData, func(net *report.NetworkData) {
		sc := net.Sysctls
		if sc.TCPSlowStartAfterIdle == 1 {
			recs = append(recs, report.Recommendation{
				Category: categoryNetwork, Type: recommendationOptimization,
				Title: "Disable TCP slow start after idle for persistent connections",
				Commands: []string{
					"sysctl -w net.ipv4.tcp_slow_start_after_idle=0",
				},
				Persistent:     []string{"echo 'net.ipv4.tcp_slow_start_after_idle=0' >> /etc/sysctl.d/99-melisa.conf"},
				ExpectedImpact: "Prevent congestion window reset on idle keepalive connections",
				Evidence:       formatEvidence("tcp_slow_start_after_idle=%d", sc.TCPSlowStartAfterIdle),
				Source:         "Cloudflare TCP optimization, RFC 7661",
			})
		}
	})
	return recs
}

func recommendTCPFastOpen(reportData *report.Report) []report.Recommendation {
	return recommendNetworkRule(reportData, func(net *report.NetworkData) *report.Recommendation {
		sc := net.Sysctls
		if sc.TCPFastOpen < 0 || sc.TCPFastOpen >= 3 {
			return nil
		}
		return &report.Recommendation{
			Category: categoryNetwork, Type: recommendationOptimization,
			Title: "Enable TCP Fast Open (client + server)",
			Commands: []string{
				"sysctl -w net.ipv4.tcp_fastopen=3",
			},
			Persistent:     []string{"echo 'net.ipv4.tcp_fastopen=3' >> /etc/sysctl.d/99-melisa.conf"},
			ExpectedImpact: "Save 1 RTT on reconnections (especially for web servers)",
			Evidence:       formatEvidence("tcp_fastopen=%d", sc.TCPFastOpen),
			Source:         "RHEL 9 Network Tuning, Linux tcp(7)",
		}
	})
}

func recommendNetdevBudget(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachNetworkData(reportData, func(net *report.NetworkData) {
		sc := net.Sysctls
		hasSqueeze := false
		if net.Softnet != nil {
			for _, s := range net.Softnet.Stats {
				if s.TimeSqueeze > 0 {
					hasSqueeze = true
					break
				}
			}
		}
		if hasSqueeze && sc.NetdevBudget > 0 && sc.NetdevBudget < 600 {
			recs = append(recs, report.Recommendation{
				Category: categoryNetwork, Type: recommendationFix,
				Title: "Increase netdev_budget (time_squeeze detected)",
				Commands: []string{
					"sysctl -w net.core.netdev_budget=600",
					"sysctl -w net.core.netdev_budget_usecs=8000",
				},
				Persistent: []string{
					"echo 'net.core.netdev_budget=600' >> /etc/sysctl.d/99-melisa.conf",
					"echo 'net.core.netdev_budget_usecs=8000' >> /etc/sysctl.d/99-melisa.conf",
				},
				ExpectedImpact: "Allow kernel more time/packets per NAPI poll cycle",
				Evidence:       formatEvidence("netdev_budget=%d, netdev_budget_usecs=%d", sc.NetdevBudget, sc.NetdevBudgetUsecs),
				Source:         "Brendan Gregg USE Method, Packagecloud Linux Networking Stack",
			})
		}
	})
	return recs
}

func recommendUDPRmem(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachNetworkData(reportData, func(net *report.NetworkData) {
		sc := net.Sysctls
		if net.UDP != nil && net.UDP.RcvbufErrors > 0 && sc.RmemMax > 0 && sc.RmemMax < 26214400 {
			recs = append(recs, report.Recommendation{
				Category: categoryNetwork, Type: recommendationFix,
				Title: "Increase rmem_max for UDP workloads (RcvbufErrors detected)",
				Commands: []string{
					"sysctl -w net.core.rmem_max=26214400",
				},
				Persistent:     []string{"echo 'net.core.rmem_max=26214400' >> /etc/sysctl.d/99-melisa.conf"},
				ExpectedImpact: "Allow UDP sockets to use larger receive buffers, prevent drops",
				Evidence:       formatEvidence("udp_rcvbuf_errors=%d, rmem_max=%d", net.UDP.RcvbufErrors, sc.RmemMax),
				Source:         "Packagecloud Linux Networking Stack Monitoring",
			})
		}
	})
	return recs
}

func recommendRecvQSaturation(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachNetworkData(reportData, func(net *report.NetworkData) {
		if net.RecvQSaturated > 0 {
			recs = append(recs, report.Recommendation{
				Category: categoryNetwork, Type: recommendationFix,
				Title: "Application not consuming TCP data fast enough (Recv-Q saturation)",
				Commands: []string{
					"ss -tnp | awk '$2 > 65536 {print}'",
					"# Identify the process and optimize its read loop or add worker threads",
				},
				ExpectedImpact: "Prevent TCP zero-window stalls and improve application throughput",
				Evidence:       formatEvidence("established_sockets_with_recvq>64KB=%d", net.RecvQSaturated),
				Source:         "Linux TCP socket buffers, Brendan Gregg Systems Performance ch.10",
			})
		}
	})
	return recs
}

func recommendListenQueue(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachNetworkData(reportData, func(net *report.NetworkData) {
		for _, ls := range net.ListenSockets {
			if ls.FillPct >= 70 {
				recs = append(recs, report.Recommendation{
					Category: categoryNetwork, Type: recommendationFix,
					Title: fmt.Sprintf("Accept queue %s is %.0f%% full — enable SO_REUSEPORT", ls.LocalAddr, ls.FillPct),
					Commands: []string{
						"# Enable SO_REUSEPORT so each worker thread gets its own accept queue:",
						"# nginx: listen <port> reuseport;",
						"# Go:    net.ListenConfig{Control: func(...) { unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_REUSEPORT, 1) }}",
						fmt.Sprintf("sysctl -w net.core.somaxconn=%d", max(ls.SendQ*2, 65535)),
					},
					ExpectedImpact: "Distribute accept() across threads, prevent SYN drops",
					Evidence:       formatEvidence("%s: recv_q=%d, backlog=%d, fill=%.1f%%", ls.LocalAddr, ls.RecvQ, ls.SendQ, ls.FillPct),
					Source:         "Linux SO_REUSEPORT, Cloudflare SYN packet handling",
				})
				break
			}
		}
	})
	return recs
}

func recommendZeroWindow(reportData *report.Report) []report.Recommendation {
	return recommendNetworkRule(reportData, func(net *report.NetworkData) *report.Recommendation {
		if net.TCPExt == nil || net.TCPExt.TCPZeroWindowDropRate <= 0 {
			return nil
		}
		return networkFixRecommendation(
			"TCP zero-window drops detected — application not consuming data fast enough",
			[]string{"sysctl -w net.ipv4.tcp_rmem='4096 131072 16777216'", "# Profile the application: is read() blocking on disk, locks, or compute?"},
			[]string{"echo 'net.ipv4.tcp_rmem=4096 131072 16777216' >> /etc/sysctl.d/99-melisa.conf"},
			"Larger receive buffers give the application more headroom before window closes",
			formatEvidence("tcp_zero_window_drop_rate=%.1f/s, tcp_to_zero_window=%d", net.TCPExt.TCPZeroWindowDropRate, net.TCPExt.TCPToZeroWindowAdv),
			"Linux TCP flow control, Brendan Gregg Systems Performance ch.10",
		)
	})
}

func recommendARPThresholds(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachNetworkData(reportData, func(net *report.NetworkData) {
		sc := net.Sysctls
		if sc.ARPGcThresh3 > 0 && sc.ARPGcThresh3 <= 1024 {
			recs = append(recs, report.Recommendation{
				Category: categoryNetwork, Type: recommendationOptimization,
				Title: "Increase ARP neighbor table for container/K8s environments",
				Commands: []string{
					"sysctl -w net.ipv4.neigh.default.gc_thresh1=2048",
					"sysctl -w net.ipv4.neigh.default.gc_thresh2=4096",
					"sysctl -w net.ipv4.neigh.default.gc_thresh3=8192",
				},
				Persistent: []string{
					"echo 'net.ipv4.neigh.default.gc_thresh1=2048' >> /etc/sysctl.d/99-melisa.conf",
					"echo 'net.ipv4.neigh.default.gc_thresh2=4096' >> /etc/sysctl.d/99-melisa.conf",
					"echo 'net.ipv4.neigh.default.gc_thresh3=8192' >> /etc/sysctl.d/99-melisa.conf",
				},
				ExpectedImpact: "Prevent 'neighbour table overflow' errors in large subnets or container environments",
				Evidence:       formatEvidence("arp_gc_thresh3=%d", sc.ARPGcThresh3),
				Source:         "Kubernetes networking, Linux neigh(7)",
			})
		}
	})
	return recs
}

func recommendPruneCalled(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachNetworkData(reportData, func(net *report.NetworkData) {
		sc := net.Sysctls
		if net.TCPExt != nil && net.TCPExt.PruneCalled > 0 {
			recs = append(recs, report.Recommendation{
				Category: categoryNetwork, Type: recommendationFix,
				Title: "TCP memory pressure detected (PruneCalled) — increase tcp_mem",
				Commands: []string{
					"sysctl -w net.ipv4.tcp_mem='1048576 2097152 4194304'",
				},
				Persistent:     []string{"echo 'net.ipv4.tcp_mem=1048576 2097152 4194304' >> /etc/sysctl.d/99-melisa.conf"},
				ExpectedImpact: "Prevent kernel from pruning TCP receive buffers under high connection count",
				Evidence:       formatEvidence("PruneCalled=%d, tcp_mem=%s", net.TCPExt.PruneCalled, sc.TCPMem),
				Source:         "Linux TCP memory management, Brendan Gregg Systems Performance ch.10",
			})
		}
	})
	return recs
}
