package collector

import (
	"errors"
	"strings"
	"testing"
)

func TestNativeCollectorChecksPrivilegesBeforeLoader(t *testing.T) {
	collector := NewNativeTcpretransCollector(nil)
	collector.checkPrivileges = func() error { return errors.New("capabilities missing") }
	if got := collector.Available(); got.Tier != 0 || !strings.Contains(got.Reason, "capabilities missing") {
		t.Fatalf("availability = %+v", got)
	}
}
