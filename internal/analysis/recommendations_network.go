package analysis

import (
	"fmt"
	"github.com/snmp161/melisa/internal/report"
)

func recommendNetworkRule(reportData *report.Report, evaluate func(*report.NetworkData) *report.Recommendation) []report.Recommendation {
	var recommendations []report.Recommendation
	forEachNetworkData(reportData, func(network *report.NetworkData) {
		if recommendation := evaluate(network); recommendation != nil {
			recommendations = append(recommendations, *recommendation)
		}
	})
	return recommendations
}

func networkFixRecommendation(title string, commands, persistent []string, impact, evidence, source string) *report.Recommendation {
	return &report.Recommendation{
		Category: categoryNetwork, Type: recommendationFix, Title: title,
		Commands: commands, Persistent: persistent,
		ExpectedImpact: impact, Evidence: evidence, Source: source,
	}
}

func recommendBBR(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachNetworkData(reportData, func(net *report.NetworkData) {
		sc := net.Sysctls
		if sc.CongestionCtrl != "" && sc.CongestionCtrl != "bbr" {
			recs = append(recs, report.Recommendation{
				Category: categoryNetwork, Type: recommendationOptimization,
				Title: "Enable BBR congestion control",
				Commands: []string{
					"sysctl -w net.core.default_qdisc=fq",
					"sysctl -w net.ipv4.tcp_congestion_control=bbr",
				},
				Persistent: []string{
					"echo 'net.core.default_qdisc=fq' >> /etc/sysctl.d/99-melisa.conf",
					"echo 'net.ipv4.tcp_congestion_control=bbr' >> /etc/sysctl.d/99-melisa.conf",
				},
				ExpectedImpact: "2-3x throughput on high-BDP links, lower retransmits",
				Evidence:       formatEvidence("tcp_congestion_control=%s", sc.CongestionCtrl),
				Source:         "Google BBR paper, Brendan Gregg Systems Performance ch.10",
			})
		}
	})
	return recs
}

func recommendTCPRetransmissions(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachNetworkData(reportData, func(net *report.NetworkData) {
		if net.TCP != nil && net.TCP.RetransRate > 1.0 {
			recs = append(recs, report.Recommendation{
				Category: categoryNetwork, Type: recommendationFix,
				Title:          "Investigate TCP retransmissions",
				Commands:       []string{"melisa collect --profile deep --focus network"},
				ExpectedImpact: "Identify network path issues causing packet loss",
				Evidence:       formatEvidence("retrans_rate=%.1f/s", net.TCP.RetransRate),
				Source:         sourceNetworkPerformance,
			})
		}
	})
	return recs
}

func recommendSomaxconn(reportData *report.Report) []report.Recommendation {
	return recommendNetworkRule(reportData, func(net *report.NetworkData) *report.Recommendation {
		sc := net.Sysctls
		if sc.SomaxConn <= 0 || sc.SomaxConn >= 4096 {
			return nil
		}
		return &report.Recommendation{
			Category: categoryNetwork, Type: recommendationOptimization,
			Title:          "Increase listen backlog for high-traffic servers",
			Commands:       []string{"sysctl -w net.core.somaxconn=4096"},
			Persistent:     []string{"echo 'net.core.somaxconn=4096' >> /etc/sysctl.d/99-melisa.conf"},
			ExpectedImpact: "Prevent connection drops under burst load",
			Evidence:       formatEvidence("somaxconn=%d", sc.SomaxConn),
			Source:         "Linux networking documentation",
		}
	})
}

func recommendTCPRmem(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachNetworkData(reportData, func(net *report.NetworkData) {
		sc := net.Sysctls
		if isLowTCPBuffer(sc.TCPRmem) {
			recs = append(recs, report.Recommendation{
				Category: categoryNetwork, Type: recommendationOptimization,
				Title:          "Increase TCP receive buffer sizes",
				Commands:       []string{"sysctl -w net.ipv4.tcp_rmem='4096 87380 6291456'"},
				Persistent:     []string{"echo 'net.ipv4.tcp_rmem=4096 87380 6291456' >> /etc/sysctl.d/99-melisa.conf"},
				ExpectedImpact: "Better throughput on high-BDP paths",
				Evidence:       formatEvidence("tcp_rmem=%s", sc.TCPRmem),
				Source:         sourceNetworkPerformance,
			})
		}
	})
	return recs
}

func recommendTCPWmem(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachNetworkData(reportData, func(net *report.NetworkData) {
		sc := net.Sysctls
		if isLowTCPBuffer(sc.TCPWmem) {
			recs = append(recs, report.Recommendation{
				Category: categoryNetwork, Type: recommendationOptimization,
				Title:          "Increase TCP send buffer sizes",
				Commands:       []string{"sysctl -w net.ipv4.tcp_wmem='4096 65536 6291456'"},
				Persistent:     []string{"echo 'net.ipv4.tcp_wmem=4096 65536 6291456' >> /etc/sysctl.d/99-melisa.conf"},
				ExpectedImpact: "Better throughput on high-BDP paths",
				Evidence:       formatEvidence("tcp_wmem=%s", sc.TCPWmem),
				Source:         sourceNetworkPerformance,
			})
		}
	})
	return recs
}

func recommendTimeWaitReuse(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachNetworkData(reportData, func(net *report.NetworkData) {
		sc := net.Sysctls
		if sc.TCPTWReuse == 0 && net.TCP != nil && net.TCP.TimeWaitCount > 1000 {
			recs = append(recs, report.Recommendation{
				Category: categoryNetwork, Type: recommendationFix,
				Title:          "Enable TIME_WAIT socket reuse",
				Commands:       []string{"sysctl -w net.ipv4.tcp_tw_reuse=1"},
				Persistent:     []string{"echo 'net.ipv4.tcp_tw_reuse=1' >> /etc/sysctl.d/99-melisa.conf"},
				ExpectedImpact: "Reduce TIME_WAIT socket accumulation on busy servers",
				Evidence:       formatEvidence("tcp_tw_reuse=%d, timewait_count=%d", sc.TCPTWReuse, net.TCP.TimeWaitCount),
				Source:         sourceNetworkPerformance,
			})
		}
	})
	return recs
}

func recommendSYNBacklog(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachNetworkData(reportData, func(net *report.NetworkData) {
		sc := net.Sysctls
		if sc.TCPMaxSynBacklog > 0 && sc.TCPMaxSynBacklog < 4096 {
			recs = append(recs, report.Recommendation{
				Category: categoryNetwork, Type: recommendationOptimization,
				Title:          "Increase SYN backlog for high-connection-rate servers",
				Commands:       []string{"sysctl -w net.ipv4.tcp_max_syn_backlog=8192"},
				Persistent:     []string{"echo 'net.ipv4.tcp_max_syn_backlog=8192' >> /etc/sysctl.d/99-melisa.conf"},
				ExpectedImpact: "Handle connection bursts without SYN drops",
				Evidence:       formatEvidence("tcp_max_syn_backlog=%d", sc.TCPMaxSynBacklog),
				Source:         sourceNetworkPerformance,
			})
		}
	})
	return recs
}

func recommendConntrack(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachNetworkData(reportData, func(net *report.NetworkData) {
		if net.Conntrack != nil && net.Conntrack.UsagePct > 70 {
			recs = append(recs, report.Recommendation{
				Category: categoryNetwork, Type: recommendationFix,
				Title: "Conntrack table approaching capacity",
				Commands: []string{
					fmt.Sprintf("sysctl -w net.netfilter.nf_conntrack_max=%d", net.Conntrack.Max*2),
				},
				Persistent: []string{
					fmt.Sprintf("echo 'net.netfilter.nf_conntrack_max=%d' >> /etc/sysctl.d/99-melisa.conf", net.Conntrack.Max*2),
				},
				ExpectedImpact: "Prevent conntrack table full drops",
				Evidence:       formatEvidence("conntrack count=%d, max=%d, usage=%.1f%%", net.Conntrack.Count, net.Conntrack.Max, net.Conntrack.UsagePct),
				Source:         "Linux conntrack documentation",
			})
		}
	})
	return recs
}

func recommendNICRing(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachNetworkData(reportData, func(net *report.NetworkData) {
		for _, iface := range net.Interfaces {
			if iface.RingRxCur > 0 && iface.RingRxMax > 0 && iface.RingRxCur < iface.RingRxMax/2 && iface.RxDiscards > 0 {
				recs = append(recs, report.Recommendation{
					Category: categoryNetwork, Type: recommendationFix,
					Title:          fmt.Sprintf("Increase ring buffer on %s (rx_discards detected)", iface.Name),
					Commands:       []string{fmt.Sprintf("ethtool -G %s rx %d", iface.Name, iface.RingRxMax)},
					ExpectedImpact: "Reduce NIC-level packet drops during traffic bursts",
					Evidence:       formatEvidence("%s: ring_rx=%d/%d, rx_discards=%d, driver=%s", iface.Name, iface.RingRxCur, iface.RingRxMax, iface.RxDiscards, iface.Driver),
					Source:         sourceNetworkPerformance,
				})
			}
		}
	})
	return recs
}

func recommendListenOverflows(reportData *report.Report) []report.Recommendation {
	return recommendNetworkRule(reportData, func(net *report.NetworkData) *report.Recommendation {
		if net.TCPExt == nil || net.TCPExt.ListenOverflows <= 0 {
			return nil
		}
		return networkFixRecommendation(
			"Listen queue overflows detected — increase backlog and enable SO_REUSEPORT",
			[]string{"sysctl -w net.core.somaxconn=65535", "# For nginx: listen 80 reuseport backlog=8192;"},
			[]string{"echo 'net.core.somaxconn=65535' >> /etc/sysctl.d/99-melisa.conf"},
			"Eliminate accept queue overflow drops under burst load",
			formatEvidence("ListenOverflows=%d, ListenDrops=%d", net.TCPExt.ListenOverflows, net.TCPExt.ListenDrops),
			"Linux networking, SO_REUSEPORT documentation",
		)
	})
}

func recommendNetdevBacklog(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachNetworkData(reportData, func(net *report.NetworkData) {
		sc := net.Sysctls
		if sc.NetdevMaxBacklog > 0 && sc.NetdevMaxBacklog < 5000 && net.Softnet != nil {
			hasSoftnetDrops := false
			for _, s := range net.Softnet.Stats {
				if s.Dropped > 0 {
					hasSoftnetDrops = true
					break
				}
			}
			if hasSoftnetDrops {
				recs = append(recs, report.Recommendation{
					Category: categoryNetwork, Type: recommendationFix,
					Title: "Increase netdev_max_backlog (softnet drops detected)",
					Commands: []string{
						"sysctl -w net.core.netdev_max_backlog=10000",
					},
					Persistent:     []string{"echo 'net.core.netdev_max_backlog=10000' >> /etc/sysctl.d/99-melisa.conf"},
					ExpectedImpact: "Reduce packet drops between NIC and kernel processing",
					Evidence:       formatEvidence("netdev_max_backlog=%d", sc.NetdevMaxBacklog),
					Source:         "RHEL Network Performance Tuning, Brendan Gregg Systems Performance ch.10",
				})
			}
		}
	})
	return recs
}

func recommendBufferMaximums(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachNetworkData(reportData, func(net *report.NetworkData) {
		sc := net.Sysctls
		if sc.RmemMax > 0 && sc.RmemMax < 16777216 {
			recs = append(recs, report.Recommendation{
				Category: categoryNetwork, Type: recommendationOptimization,
				Title: "Increase socket buffer maximums (rmem_max/wmem_max)",
				Commands: []string{
					"sysctl -w net.core.rmem_max=16777216",
					"sysctl -w net.core.wmem_max=16777216",
				},
				Persistent: []string{
					"echo 'net.core.rmem_max=16777216' >> /etc/sysctl.d/99-melisa.conf",
					"echo 'net.core.wmem_max=16777216' >> /etc/sysctl.d/99-melisa.conf",
				},
				ExpectedImpact: "Allow applications to request larger socket buffers (required for high-BDP and UDP workloads)",
				Evidence:       formatEvidence("rmem_max=%d, wmem_max=%d", sc.RmemMax, sc.WmemMax),
				Source:         "ESnet Fasterdata, RHEL Network Tuning Guide",
			})
		}
	})
	return recs
}
