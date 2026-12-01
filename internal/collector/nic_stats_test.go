package collector

import (
	"github.com/snmp161/melisa/internal/report"
	"strings"
	"testing"
)

func TestParseNICDiscardsDriverSpecific(t *testing.T) {
	iface := &report.NetworkInterface{Name: "eth0"}
	output := "rx_total_ring_discards: 17\nrx_total_buf_errors: 4\n"
	if err := parseNICDiscards(output, "e1000e", iface); err != nil {
		t.Fatalf("parseNICDiscards: %v", err)
	}
	if iface.RxDiscards != 17 || iface.RxBufErrors != 4 {
		t.Fatalf("counters = %+v", iface)
	}
}

func TestParseNICDiscardsUnknownDriver(t *testing.T) {
	iface := &report.NetworkInterface{Name: "eth9"}
	err := parseNICDiscards("rx_discards: 1\n", "vendor_specific", iface)
	if err == nil || !strings.Contains(err.Error(), "unknown NIC driver") {
		t.Fatalf("error = %v", err)
	}
	if iface.RxDiscards != 0 {
		t.Fatalf("counters = %+v", iface)
	}
}

func TestParseNICDiscardsMissingCounters(t *testing.T) {
	iface := &report.NetworkInterface{Name: "eth0"}
	if err := parseNICDiscards("tx_errors: 1\n", "ixgbe", iface); err == nil || !strings.Contains(err.Error(), "no discard counters") {
		t.Fatalf("error = %v", err)
	}
}
