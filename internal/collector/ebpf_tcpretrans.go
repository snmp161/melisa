package collector

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/cilium/ebpf/perf"
	"github.com/snmp161/melisa/internal/ebpf"
	generated "github.com/snmp161/melisa/internal/ebpf/bpf"
	"github.com/snmp161/melisa/internal/report"
)

type nativeLoader interface {
	CanLoad() bool
	TryLoad(context.Context, *ebpf.ProgramSpec) (*ebpf.LoadedProgram, error)
}

type perfEventReader interface {
	Read() (perf.Record, error)
	Close() error
}

type nativeReaderFactory func(*ebpf.LoadedProgram) (perfEventReader, error)

type NativeTcpretransCollector struct {
	loader          nativeLoader
	checkPrivileges func() error
	newReader       nativeReaderFactory
	objectAvailable func(*ebpf.ProgramSpec) bool
}

func NewNativeTcpretransCollector(loader nativeLoader) *NativeTcpretransCollector {
	return &NativeTcpretransCollector{
		loader: loader, checkPrivileges: checkBPFAccess,
		newReader: defaultTCPRetransReader, objectAvailable: nativeObjectAvailable,
	}
}

func (*NativeTcpretransCollector) Name() string {
	return string(report.CollectorTCPRetrans)
}

func (*NativeTcpretransCollector) Category() report.Category {
	return report.CategoryNetwork
}

func (c *NativeTcpretransCollector) Available() Availability {
	if err := c.checkPrivileges(); err != nil {
		return Availability{Tier: 0, Reason: "eBPF privileges unavailable: " + err.Error()}
	}
	if !c.loader.CanLoad() {
		return Availability{Tier: 0, Reason: "BTF/CO-RE unavailable"}
	}
	for _, s := range ebpf.NativePrograms() {
		if s.Name == "tcpretrans" {
			if c.objectAvailable(&s) {
				return Availability{Tier: 3}
			}
			return Availability{Tier: 0, Reason: "BPF object not embedded and not found on disk: " + s.ObjectFile}
		}
	}
	return Availability{Tier: 0, Reason: "tcpretrans program spec not found"}
}

func nativeObjectAvailable(spec *ebpf.ProgramSpec) bool {
	if len(ebpf.LoadEmbeddedObject(filepath.Base(spec.ObjectFile))) > 0 {
		return true
	}
	_, err := os.Stat(spec.ObjectFile)
	return err == nil
}

func defaultTCPRetransReader(prog *ebpf.LoadedProgram) (perfEventReader, error) {
	eventsMap := prog.EventsMap
	if eventsMap == nil && prog.Collection != nil {
		eventsMap = prog.Collection.Maps["events"]
	}
	if eventsMap == nil {
		return nil, fmt.Errorf("map 'events' not found")
	}
	return perf.NewReader(eventsMap, 4096)
}

func littleEndianIPv4(value uint32) netip.Addr {
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], value)
	return netip.AddrFrom4(raw)
}

func (c *NativeTcpretransCollector) Collect(ctx context.Context, cfg CollectConfig) (*report.Result, error) {
	maxEvents, err := NormalizeMaxEvents(cfg.MaxEventsPerCollector)
	if err != nil {
		return nil, err
	}

	// Find spec
	var spec *ebpf.ProgramSpec
	for _, s := range ebpf.NativePrograms() {
		if s.Name == "tcpretrans" {
			spec = &s
			break
		}
	}
	if spec == nil {
		return nil, fmt.Errorf("program spec not found")
	}

	// Load the program for this collection and release it on return.
	prog, err := c.loader.TryLoad(ctx, spec)
	if err != nil {
		return nil, err
	}
	defer func() { _ = prog.Close() }()

	rd, err := c.newReader(prog)
	if err != nil {
		return nil, fmt.Errorf("creating perf reader: %w", err)
	}
	var closeOnce sync.Once
	closeReader := func() { closeOnce.Do(func() { _ = rd.Close() }) }

	// Collect events
	var events []report.Event
	capped := false
	start := time.Now()

	readCtx, stopReader := context.WithCancel(ctx)
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		<-readCtx.Done()
		closeReader()
	}()
	defer func() {
		stopReader()
		closeReader()
		<-readerDone
	}()

	for {
		record, err := rd.Read()
		if err != nil {
			if errors.Is(err, perf.ErrClosed) {
				break
			}
			continue
		}

		if len(record.RawSample) < binary.Size(generated.TcpretransEvent{}) {
			continue
		}
		var event generated.TcpretransEvent
		if err := binary.Read(bytes.NewReader(record.RawSample), binary.LittleEndian, &event); err != nil {
			continue
		}
		commBytes := make([]byte, len(event.Comm))
		for i, char := range event.Comm {
			commBytes[i] = byte(char) // #nosec G115 -- Preserve the raw bits of a C signed char, including negative values.
		}
		evt := report.Event{
			Time: time.Now().Format("15:04:05"),
			Comm: string(bytes.TrimRight(commBytes, "\x00")),
			PID:  int(event.Pid),
			Details: map[string]any{
				"laddr": littleEndianIPv4(event.Saddr).String(),
				"daddr": littleEndianIPv4(event.Daddr).String(),
				"lport": event.Lport,
				"dport": event.Dport,
				"state": event.State,
			},
		}
		events = append(events, evt)

		if len(events) >= maxEvents {
			capped = true
			break
		}
	}

	return &report.Result{
		Collector: "tcpretrans",
		Category:  "network",
		Tier:      3,
		Events:    events,
		Truncated: capped,
		StartTime: start,
		EndTime:   time.Now(),
	}, nil
}
