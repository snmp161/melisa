package collector

import (
	"context"
	"encoding/binary"
	"errors"
	"testing"

	ciliumebpf "github.com/cilium/ebpf"
	"github.com/cilium/ebpf/perf"
	internalebpf "github.com/snmp161/melisa/internal/ebpf"
	generated "github.com/snmp161/melisa/internal/ebpf/bpf"
)

type fakeNativeLoader struct {
	canLoad bool
	tryErr  error
}

func (l *fakeNativeLoader) CanLoad() bool { return l.canLoad }
func (l *fakeNativeLoader) TryLoad(context.Context, *internalebpf.ProgramSpec) (*internalebpf.LoadedProgram, error) {
	if l.tryErr != nil {
		return nil, l.tryErr
	}
	return &internalebpf.LoadedProgram{}, nil
}

type fakePerfReader struct {
	records []perf.Record
	index   int
	closed  bool
}

func (r *fakePerfReader) Read() (perf.Record, error) {
	if r.index < len(r.records) {
		record := r.records[r.index]
		r.index++
		return record, nil
	}
	return perf.Record{}, perf.ErrClosed
}

func (r *fakePerfReader) Close() error {
	r.closed = true
	return nil
}

func TestNativeTcpretransCollectWithFakeReader(t *testing.T) {
	sample := make([]byte, 40)
	if size := binary.Size(generated.TcpretransEvent{}); size != len(sample) {
		t.Fatalf("generated event size = %d, want %d", size, len(sample))
	}
	binary.LittleEndian.PutUint32(sample[0:4], 1234)
	copy(sample[4:8], []byte{192, 168, 1, 10})
	copy(sample[8:12], []byte{10, 0, 0, 2})
	binary.LittleEndian.PutUint16(sample[12:14], 443)
	binary.LittleEndian.PutUint16(sample[14:16], 8080)
	binary.LittleEndian.PutUint32(sample[16:20], 1)
	copy(sample[21:37], []byte("curl"))
	reader := &fakePerfReader{records: []perf.Record{
		{RawSample: []byte{1, 2}},
		{RawSample: sample},
	}}
	collector := NewNativeTcpretransCollector(&fakeNativeLoader{canLoad: true})
	collector.newReader = func(*internalebpf.LoadedProgram) (perfEventReader, error) {
		return reader, nil
	}

	result, err := collector.Collect(context.Background(), DefaultConfig())
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(result.Events) != 1 {
		t.Fatalf("events = %v", result.Events)
	}
	event := result.Events[0]
	if event.PID != 1234 || event.Comm != "curl" {
		t.Errorf("event identity = %+v", event)
	}
	if event.Details["laddr"] != "192.168.1.10" || event.Details["daddr"] != "10.0.0.2" {
		t.Errorf("addresses = %+v", event.Details)
	}
	if event.Details["lport"] != uint16(443) || event.Details["dport"] != uint16(8080) {
		t.Errorf("ports = %+v", event.Details)
	}
	if !reader.closed {
		t.Fatal("reader was not closed")
	}
}

func TestNativeTcpretransCollectLoaderError(t *testing.T) {
	want := errors.New("load failed")
	collector := NewNativeTcpretransCollector(&fakeNativeLoader{canLoad: true, tryErr: want})
	if _, err := collector.Collect(context.Background(), DefaultConfig()); !errors.Is(err, want) {
		t.Fatalf("Collect error = %v, want %v", err, want)
	}
}

func TestNativeTcpretransCollectCancelledContext(t *testing.T) {
	reader := &fakePerfReader{}
	collector := NewNativeTcpretransCollector(&fakeNativeLoader{canLoad: true})
	collector.newReader = func(*internalebpf.LoadedProgram) (perfEventReader, error) {
		return reader, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result, err := collector.Collect(ctx, DefaultConfig())
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(result.Events) != 0 {
		t.Fatalf("events = %v", result.Events)
	}
}

func TestNativeTcpretransAvailabilityAndIdentity(t *testing.T) {
	loader := &fakeNativeLoader{canLoad: false}
	collector := NewNativeTcpretransCollector(loader)
	collector.checkPrivileges = func() error { return nil }
	collector.objectAvailable = func(*internalebpf.ProgramSpec) bool { return true }
	if got := collector.Available(); got.Tier != 0 {
		t.Fatalf("availability without BTF = %+v", got)
	}

	loader.canLoad = true
	if got := collector.Available(); got.Tier != 3 {
		t.Fatalf("availability with object = %+v", got)
	}
	collector.objectAvailable = func(*internalebpf.ProgramSpec) bool { return false }
	if got := collector.Available(); got.Tier != 0 {
		t.Fatalf("availability without object = %+v", got)
	}
	if collector.Name() != "tcpretrans" || collector.Category() != "network" {
		t.Fatalf("identity = %s/%s", collector.Name(), collector.Category())
	}
}

func TestDefaultTCPRetransReaderRequiresEventsMap(t *testing.T) {
	program := &internalebpf.LoadedProgram{
		Collection: &ciliumebpf.Collection{Maps: map[string]*ciliumebpf.Map{}},
	}
	if _, err := defaultTCPRetransReader(program); err == nil {
		t.Fatal("missing events map was accepted")
	}
}
