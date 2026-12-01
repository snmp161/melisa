package output

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/snmp161/melisa/internal/report"
)

func TestPlanTextAndJSON(t *testing.T) {
	plan := &CollectionPlan{
		Profile: "quick", ExpectedDuration: "2s", MaxParallel: 2,
		Collectors: []PlannedCollector{
			{Name: "opensnoop", Category: report.CategoryProcess, Tier: 2, Run: true, Args: []string{"-d", "2"}, CostClass: "normal"},
			{Name: "memleak", Category: report.CategoryMemory, Tier: 2, CostClass: "expensive", Reason: "host pressure"},
		},
	}
	want := "Profile quick | expected 2s | max_parallel 2\nRUN  opensnoop (tier 2, normal) args=-d 2\nSKIP memleak (tier 2, expensive) reason=host pressure\n"
	if got := FormatPlan(plan); got != want {
		t.Fatalf("FormatPlan = %q, want %q", got, want)
	}
	path := filepath.Join(t.TempDir(), "plan.json")
	if err := WritePlanFile(plan, path, "json"); err != nil {
		t.Fatalf("WritePlanFile: %v", err)
	}
	// #nosec G304 -- the path is created by this test in t.TempDir.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var decoded CollectionPlan
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.ExpectedDuration != "2s" || len(decoded.Collectors) != 2 || !decoded.Collectors[0].Run || decoded.Collectors[1].Run {
		t.Fatalf("decoded plan = %+v", decoded)
	}
}

func TestPlanRejectsInvalidFormat(t *testing.T) {
	if err := WritePlanFile(&CollectionPlan{}, filepath.Join(t.TempDir(), "plan"), "yaml"); err == nil {
		t.Fatal("invalid plan format was accepted")
	}
}

func TestFormatPlanBoundsLines(t *testing.T) {
	plan := &CollectionPlan{Collectors: []PlannedCollector{{Name: strings.Repeat("x", 200), Reason: strings.Repeat("y", 200)}}}
	for line := range strings.SplitSeq(FormatPlan(plan), "\n") {
		if len([]rune(line)) > summaryWidth {
			t.Fatalf("line has %d columns", len([]rune(line)))
		}
	}
}
