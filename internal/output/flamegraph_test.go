package output

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/snmp161/melisa/internal/report"
)

func TestGenerateFlameGraphSVG(t *testing.T) {
	stacks := []report.StackTrace{
		{Stack: "main;do_work;<compute>", Count: 100, Type: "on-cpu"},
		{Stack: "main;do_work;io_wait", Count: 50, Type: "on-cpu"},
		{Stack: "idle;cpu_idle", Count: 200, Type: "on-cpu"},
	}
	original := stacks[0].Stack
	svg := GenerateFlameGraphSVG(stacks, "CPU <Profile>")
	for _, expected := range []string{"<svg", "CPU &lt;Profile&gt;", "350 samples", "<rect", "&lt;compute&gt;"} {
		if !strings.Contains(svg, expected) {
			t.Errorf("SVG does not contain %q", expected)
		}
	}
	if strings.Contains(svg, "CPU <Profile>") {
		t.Error("title was not escaped")
	}
	if stacks[0].Stack != original {
		t.Error("generation changed the input order")
	}
}

func TestGenerateFlameGraphSVGRejectsEmptyStacks(t *testing.T) {
	for _, stacks := range [][]report.StackTrace{
		nil,
		{{Stack: "main", Count: 0}},
		{{Stack: "main", Count: -1}},
		{{Stack: " ", Count: 1}},
	} {
		if svg := GenerateFlameGraphSVG(stacks, "Empty"); svg != "" {
			t.Errorf("expected empty SVG for %+v", stacks)
		}
	}
}

func TestWriteFlameGraph(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stacks.svg")
	reportData := &report.Report{Categories: map[string][]report.Result{
		"stacktrace": {{Stacks: []report.StackTrace{{Stack: "main;работа", Count: 2}}}},
	}}
	if err := WriteFlameGraph(reportData, path); err != nil {
		t.Fatalf("WriteFlameGraph: %v", err)
	}
	// #nosec G304 -- the path is created by this test in t.TempDir.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "работа") {
		t.Fatalf("SVG lost Unicode frame: %s", data)
	}
	if err := WriteFlameGraph(&report.Report{}, path); err == nil {
		t.Fatal("empty report did not return an error")
	}
}

func TestTruncateFlameGraphLabel(t *testing.T) {
	if got := truncateFlameGraphLabel("работа", 4); got != "ра.." {
		t.Fatalf("label = %q, want Unicode-safe truncation", got)
	}
	if got := truncateFlameGraphLabel("main", 3); got != "" {
		t.Fatalf("short label = %q, want empty", got)
	}
}
