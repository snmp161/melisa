package collector

import (
	"context"
	"testing"

	"github.com/cilium/ebpf/perf"
	internalebpf "github.com/snmp161/melisa/internal/ebpf"
)

func TestNormalizeMaxEvents(t *testing.T) {
	for _, tt := range []struct {
		value   int
		want    int
		wantErr bool
	}{
		{value: 0, want: DefaultMaxEventsPerCollector},
		{value: 1, want: 1},
		{value: 5000, want: 5000},
		{value: MaxEventsPerCollectorHardLimit, want: MaxEventsPerCollectorHardLimit},
		{value: -1, wantErr: true},
		{value: MaxEventsPerCollectorHardLimit + 1, wantErr: true},
	} {
		got, err := NormalizeMaxEvents(tt.value)
		if tt.wantErr != (err != nil) {
			t.Errorf("NormalizeMaxEvents(%d) error = %v, wantErr=%v", tt.value, err, tt.wantErr)
		}
		if got != tt.want {
			t.Errorf("NormalizeMaxEvents(%d) = %d, want %d", tt.value, got, tt.want)
		}
	}
}

func TestNativeCollectorHonorsEventLimit(t *testing.T) {
	sample := make([]byte, 40)
	reader := &fakePerfReader{records: []perf.Record{{RawSample: sample}, {RawSample: sample}}}
	collector := NewNativeTcpretransCollector(&fakeNativeLoader{canLoad: true})
	collector.newReader = func(*internalebpf.LoadedProgram) (perfEventReader, error) {
		return reader, nil
	}
	cfg := DefaultConfig()
	cfg.MaxEventsPerCollector = 1
	result, err := collector.Collect(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(result.Events) != 1 || !result.Truncated {
		t.Fatalf("events = %v, truncated = %v", result.Events, result.Truncated)
	}
}
