package collector

import "github.com/snmp161/melisa/internal/report"

func (c *NetworkCollector) readNetworkSysctls(sc *report.NetworkSysctls, resultErrors *sourceErrors) {
	setSysctlString(c.procRoot, "sys/net/ipv4/tcp_congestion_control", &sc.CongestionCtrl, resultErrors)
	setSysctlString(c.procRoot, "sys/net/ipv4/tcp_rmem", &sc.TCPRmem, resultErrors)
	setSysctlString(c.procRoot, "sys/net/ipv4/tcp_wmem", &sc.TCPWmem, resultErrors)
	setSysctlInt(c.procRoot, "sys/net/core/somaxconn", &sc.SomaxConn, resultErrors)
	setSysctlInt(c.procRoot, "sys/net/ipv4/tcp_max_syn_backlog", &sc.TCPMaxSynBacklog, resultErrors)
	setSysctlInt(c.procRoot, "sys/net/ipv4/tcp_tw_reuse", &sc.TCPTWReuse, resultErrors)
	setSysctlString(c.procRoot, "sys/net/ipv4/tcp_mem", &sc.TCPMem, resultErrors)
	setSysctlInt(c.procRoot, "sys/net/ipv4/tcp_max_tw_buckets", &sc.TCPMaxTwBuckets, resultErrors)
	setSysctlInt(c.procRoot, "sys/net/ipv4/tcp_keepalive_time", &sc.TCPKeepaliveTime, resultErrors)
	setSysctlInt(c.procRoot, "sys/net/ipv4/tcp_keepalive_intvl", &sc.TCPKeepaliveIntvl, resultErrors)
	setSysctlInt(c.procRoot, "sys/net/ipv4/tcp_keepalive_probes", &sc.TCPKeepaliveProbes, resultErrors)
	setSysctlInt(c.procRoot, "sys/net/core/netdev_budget", &sc.NetdevBudget, resultErrors)
	setSysctlInt(c.procRoot, "sys/net/core/netdev_budget_usecs", &sc.NetdevBudgetUsecs, resultErrors)
	setSysctlInt(c.procRoot, "sys/net/core/netdev_max_backlog", &sc.NetdevMaxBacklog, resultErrors)
	setSysctlInt(c.procRoot, "sys/net/core/rmem_max", &sc.RmemMax, resultErrors)
	setSysctlInt(c.procRoot, "sys/net/core/wmem_max", &sc.WmemMax, resultErrors)
	setSysctlString(c.procRoot, "sys/net/ipv4/ip_local_port_range", &sc.IPLocalPortRange, resultErrors)
	setSysctlInt(c.procRoot, "sys/net/ipv4/tcp_fin_timeout", &sc.TCPFinTimeout, resultErrors)
	setSysctlInt(c.procRoot, "sys/net/ipv4/tcp_slow_start_after_idle", &sc.TCPSlowStartAfterIdle, resultErrors)
	setSysctlInt(c.procRoot, "sys/net/ipv4/tcp_fastopen", &sc.TCPFastOpen, resultErrors)
	setSysctlInt(c.procRoot, "sys/net/ipv4/tcp_syncookies", &sc.TCPSyncookies, resultErrors)
	setSysctlInt(c.procRoot, "sys/net/ipv4/tcp_notsent_lowat", &sc.TCPNotsentLowat, resultErrors)
	setSysctlString(c.procRoot, "sys/net/core/default_qdisc", &sc.DefaultQdisc, resultErrors)
	setSysctlInt(c.procRoot, "sys/net/ipv4/tcp_mtu_probing", &sc.TCPMtuProbing, resultErrors)
	setSysctlInt(c.procRoot, "sys/net/ipv4/neigh/default/gc_thresh1", &sc.ARPGcThresh1, resultErrors)
	setSysctlInt(c.procRoot, "sys/net/ipv4/neigh/default/gc_thresh2", &sc.ARPGcThresh2, resultErrors)
	setSysctlInt(c.procRoot, "sys/net/ipv4/neigh/default/gc_thresh3", &sc.ARPGcThresh3, resultErrors)
}
