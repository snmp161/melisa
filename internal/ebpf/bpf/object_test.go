package bpf_test

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/snmp161/melisa/internal/ebpf"
	generated "github.com/snmp161/melisa/internal/ebpf/bpf"
)

func TestGeneratedObjectAndEvent(t *testing.T) {
	spec, err := generated.LoadTcpretrans()
	if err != nil {
		t.Fatalf("LoadTcpretrans: %v", err)
	}
	if spec.Programs[generated.TcpretransProgTcpRetransmitSkb] == nil {
		t.Fatal("generated kprobe program is missing")
	}
	if spec.Maps[generated.TcpretransMapEvents] == nil {
		t.Fatal("generated events map is missing")
	}
	if size := binary.Size(generated.TcpretransEvent{}); size != 40 {
		t.Fatalf("event size = %d, want 40", size)
	}
	path := generated.ObjectFile()
	if path == "" {
		t.Fatal("no object fallback for this architecture")
	}
	if _, err := os.Stat(filepath.Join("..", "..", "..", path)); err != nil {
		t.Fatalf("object fallback: %v", err)
	}
	if data := ebpf.LoadEmbeddedObject(filepath.Base(path)); len(data) == 0 {
		t.Fatal("object is not embedded")
	}
}
