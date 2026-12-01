package collector

import (
	"time"

	"github.com/snmp161/melisa/internal/report"
)

func setNetworkBaselineRates(data, previous *report.NetworkData, interfaces []report.NetworkInterface, interval time.Duration) {
	seconds := interval.Seconds()
	if previous.TCP != nil && data.TCP != nil {
		delta := max(data.TCP.RetransSegs-previous.TCP.RetransSegs, 0)
		data.TCP.RetransRate = float64(delta) / seconds
	}
	if interfaces == nil {
		return
	}
	first := make(map[string]report.NetworkInterface, len(interfaces))
	for _, iface := range interfaces {
		first[iface.Name] = iface
	}
	for i, iface := range data.Interfaces {
		if before, ok := first[iface.Name]; ok {
			delta := (iface.RxErrors - before.RxErrors) + (iface.TxErrors - before.TxErrors) +
				(iface.RxDropped - before.RxDropped) + (iface.TxDropped - before.TxDropped)
			data.Interfaces[i].ErrorsPerSec = float64(delta) / seconds
		}
	}
}

func setExtendedNetworkRates(data, snmp *report.NetworkData, softnet []report.SoftnetStats, netstat *report.NetworkData, interval time.Duration) {
	seconds := interval.Seconds()
	if seconds <= 0 {
		return
	}
	setSoftnetRates(data.Softnet, softnet, seconds)
	setTCPExtendedRates(data.TCPExt, netstat.TCPExt, seconds)
	setUDPErrorRate(data.UDP, snmp.UDP, seconds)
}

func setSoftnetRates(current *report.SoftnetData, previous []report.SoftnetStats, seconds float64) {
	if previous == nil || len(current.Stats) != len(previous) {
		return
	}
	var drops, squeezes int64
	for i := range previous {
		dropDelta := current.Stats[i].Dropped - previous[i].Dropped
		squeezeDelta := current.Stats[i].TimeSqueeze - previous[i].TimeSqueeze
		if dropDelta > 0 {
			drops += dropDelta
		}
		if squeezeDelta > 0 {
			squeezes += squeezeDelta
		}
	}
	current.DropRate = float64(drops) / seconds
	current.SqueezeRate = float64(squeezes) / seconds
}

func setTCPExtendedRates(current, previous *report.TCPExtendedStats, seconds float64) {
	if previous == nil {
		return
	}
	if previous.ListenOverflows > 0 || current.ListenOverflows > 0 {
		if delta := current.ListenOverflows - previous.ListenOverflows; delta > 0 {
			current.ListenOverflowRate = float64(delta) / seconds
		}
	}
	if previous.TCPAbortOnMemory > 0 || current.TCPAbortOnMemory > 0 {
		if delta := current.TCPAbortOnMemory - previous.TCPAbortOnMemory; delta > 0 {
			current.TCPAbortMemRate = float64(delta) / seconds
		}
	}
	if current.TCPRcvQDrop > previous.TCPRcvQDrop {
		current.TCPRcvQDropRate = float64(current.TCPRcvQDrop-previous.TCPRcvQDrop) / seconds
	}
	if current.TCPZeroWindowDrop > previous.TCPZeroWindowDrop {
		current.TCPZeroWindowDropRate = float64(current.TCPZeroWindowDrop-previous.TCPZeroWindowDrop) / seconds
	}
}

func setUDPErrorRate(current, previous *report.UDPStats, seconds float64) {
	if current == nil || previous == nil {
		return
	}
	if previous.RcvbufErrors > 0 || current.RcvbufErrors > 0 {
		if delta := current.RcvbufErrors - previous.RcvbufErrors; delta > 0 {
			current.RcvbufErrRate = float64(delta) / seconds
		}
	}
}
