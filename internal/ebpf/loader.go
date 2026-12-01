package ebpf

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/link"
	generated "github.com/snmp161/melisa/internal/ebpf/bpf"
	"github.com/snmp161/melisa/internal/logging"
)

// ProgramSpec describes a native eBPF program to load.
type ProgramSpec struct {
	Name       string
	Category   string
	ObjectFile string // path to compiled .o
	MapNames   []string
	AttachTo   string // kprobe function name
	Section    string // section name in .o executable (e.g. kprobe/tcp_retransmit_skb)
}

// LoadedProgram represents a running BPF program.
type LoadedProgram struct {
	Spec         *ProgramSpec
	Collection   *ebpf.Collection
	Program      *ebpf.Program
	EventsMap    *ebpf.Map
	Link         link.Link
	closeObjects func() error
}

// Close cleans up resources.
func (p *LoadedProgram) Close() error {
	var err error
	if p.Link != nil {
		err = p.Link.Close()
	}
	if p.closeObjects != nil {
		if closeErr := p.closeObjects(); err == nil {
			err = closeErr
		}
	}
	if p.Collection != nil {
		p.Collection.Close()
	}
	return err
}

// Loader handles loading and unloading native eBPF programs.
type Loader struct {
	btfInfo *BTFInfo
	verbose bool
	logger  *logging.Logger
}

// NewLoaderWithLogger creates a loader with a shared diagnostic logger.
func NewLoaderWithLogger(verbose bool, logger *logging.Logger) *Loader {
	if logger == nil {
		logger = logging.New(os.Stderr, false, verbose)
	}
	return &Loader{
		btfInfo: DetectBTF(),
		verbose: verbose,
		logger:  logger,
	}
}

// CanLoad returns whether the system supports native eBPF loading.
func (l *Loader) CanLoad() bool {
	return l.btfInfo.Available && l.btfInfo.CORESupport
}

// LoadError represents a BPF program load failure.
type LoadError struct {
	Program string
	Err     error
}

func (e *LoadError) Error() string {
	return fmt.Sprintf("BPF program %q: %v", e.Program, e.Err)
}

// TryLoad attempts to load a BPF program.
func (l *Loader) TryLoad(ctx context.Context, spec *ProgramSpec) (*LoadedProgram, error) {
	if !l.CanLoad() {
		return nil, &LoadError{
			Program: spec.Name,
			Err:     fmt.Errorf("BTF/CO-RE not available (kernel %s)", l.btfInfo.KernelVersion),
		}
	}

	if spec.Name == "tcpretrans" {
		var objects generated.TcpretransObjects
		if err := generated.LoadTcpretransObjects(&objects, nil); err != nil {
			return nil, &LoadError{Program: spec.Name, Err: fmt.Errorf("load generated objects: %w", err)}
		}
		if objects.TcpRetransmitSkb == nil {
			_ = objects.Close()
			return nil, &LoadError{Program: spec.Name, Err: fmt.Errorf("generated program is missing")}
		}
		kp, err := link.Kprobe(spec.AttachTo, objects.TcpRetransmitSkb, nil)
		if err != nil {
			_ = objects.Close()
			return nil, &LoadError{Program: spec.Name, Err: fmt.Errorf("attach kprobe %s: %w", spec.AttachTo, err)}
		}
		return &LoadedProgram{
			Spec: spec, Program: objects.TcpRetransmitSkb, EventsMap: objects.Events,
			Link: kp, closeObjects: objects.Close,
		}, nil
	}

	// 1. Load the compiled BPF object.
	// Prefer the object embedded at build time (via //go:embed in embed.go):
	// this makes release binaries self-contained and independent of the
	// working directory. When no embedded object is available (e.g. a
	// local `go build` without `make generate`), fall back to the disk
	// path encoded in ProgramSpec.ObjectFile.
	var collSpec *ebpf.CollectionSpec
	var err error
	if data := LoadEmbeddedObject(filepath.Base(spec.ObjectFile)); len(data) > 0 {
		collSpec, err = ebpf.LoadCollectionSpecFromReader(bytes.NewReader(data))
	} else {
		collSpec, err = ebpf.LoadCollectionSpec(spec.ObjectFile)
	}
	if err != nil {
		return nil, &LoadError{Program: spec.Name, Err: fmt.Errorf("load spec: %w", err)}
	}

	// 2. Instantiate the collection (load into kernel)
	coll, err := ebpf.NewCollection(collSpec)
	if err != nil {
		return nil, &LoadError{Program: spec.Name, Err: fmt.Errorf("load collection: %w", err)}
	}

	// 3. Attach kprobe
	// Find the program by section name, then by program name, then by attach target
	prog := coll.Programs[spec.Section]
	if prog == nil {
		prog = coll.Programs[spec.Name]
	}
	if prog == nil {
		// Try kprobe/ prefixed section (libbpf convention)
		prog = coll.Programs["kprobe/"+spec.AttachTo]
	}

	if prog == nil {
		coll.Close()
		return nil, &LoadError{Program: spec.Name, Err: fmt.Errorf("program not found in collection")}
	}

	kp, err := link.Kprobe(spec.AttachTo, prog, nil)
	if err != nil {
		coll.Close()
		return nil, &LoadError{Program: spec.Name, Err: fmt.Errorf("attach kprobe %s: %w", spec.AttachTo, err)}
	}

	if l.verbose {
		l.logger.Debugf("[ebpf] loaded %s (kprobe: %s)", spec.Name, spec.AttachTo)
	}

	return &LoadedProgram{
		Spec:       spec,
		Collection: coll,
		Link:       kp,
	}, nil
}

// NativePrograms returns independent specifications for the known programs.
func NativePrograms() []ProgramSpec {
	return []ProgramSpec{
		{
			Name:       "tcpretrans",
			Category:   "network",
			ObjectFile: generated.ObjectFile(),
			MapNames:   []string{"events"},
			AttachTo:   "tcp_retransmit_skb",
			Section:    "tcp_retransmit_skb",
		},
	}
}
