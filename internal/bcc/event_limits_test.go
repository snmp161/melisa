package bcc

import (
	"context"
	"strings"
	"testing"

	basecollector "github.com/snmp161/melisa/internal/collector"
	"github.com/snmp161/melisa/internal/executor"
)

func TestBCCCollectorRaisesAndLowersEventLimit(t *testing.T) {
	var output strings.Builder
	output.WriteString("PID COMM FD ERR PATH\n")
	for range 1001 {
		output.WriteString("1234 curl 6 0 /tmp/file\n")
	}
	for _, test := range []struct {
		name          string
		limit         int
		wantEvents    int
		wantTruncated bool
	}{
		{name: "raised limit", limit: 1001, wantEvents: 1001},
		{name: "lower limit", limit: 1000, wantEvents: 1000, wantTruncated: true},
		{name: "single event", limit: 1, wantEvents: 1, wantTruncated: true},
		{name: "zero uses default", limit: 0, wantEvents: 1000, wantTruncated: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			fake := &fakeBCCExecutor{raw: &executor.RawOutput{Stdout: output.String()}, available: true}
			collector := newFakeBCCCollector(t, "opensnoop", fake)
			cfg := basecollector.DefaultConfig()
			cfg.MaxEventsPerCollector = test.limit
			result, err := collector.Collect(context.Background(), cfg)
			if err != nil {
				t.Fatalf("Collect: %v", err)
			}
			if len(result.Events) != test.wantEvents || result.Truncated != test.wantTruncated {
				t.Fatalf("events = %d, truncated = %v; want %d, %v", len(result.Events), result.Truncated, test.wantEvents, test.wantTruncated)
			}
		})
	}
}
