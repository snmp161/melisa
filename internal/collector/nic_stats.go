package collector

import (
	"fmt"
	"github.com/snmp161/melisa/internal/report"
	"slices"
	"strconv"
	"strings"
)

func parseNICDiscards(output, driver string, iface *report.NetworkInterface) error {
	discardFields, bufferFields, known := nicCounterFields(driver)
	if !known {
		return fmt.Errorf("unavailable ethtool -S %s: unknown NIC driver %q; discard counters not measured", iface.Name, driver)
	}

	foundDiscard := false
	foundBuffer := false
	for line := range strings.SplitSeq(output, "\n") {
		key, rawValue, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value, err := strconv.ParseInt(strings.TrimSpace(rawValue), 10, 64)
		if err != nil {
			continue
		}
		if slices.Contains(discardFields, key) {
			iface.RxDiscards += value
			foundDiscard = true
		}
		if slices.Contains(bufferFields, key) {
			iface.RxBufErrors += value
			foundBuffer = true
		}
	}
	if !foundDiscard && !foundBuffer {
		return fmt.Errorf("unavailable ethtool -S %s: no discard counters for NIC driver %q", iface.Name, driver)
	}
	return nil
}

func nicCounterFields(driver string) ([]string, []string, bool) {
	switch driver {
	case "e1000e", "mlx4_en":
		return []string{"rx_total_ring_discards"}, []string{"rx_total_buf_errors"}, true
	case "ixgbe", "i40e", "ice", "bnxt_en":
		return []string{"rx_discards"}, []string{"rx_buf_errors"}, true
	case "tg3":
		return []string{"rx_discards"}, []string{"rx_total_buf_errors"}, true
	default:
		return nil, nil, false
	}
}
