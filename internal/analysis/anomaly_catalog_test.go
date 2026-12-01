package analysis

import (
	"io/fs"
	"reflect"
	"strings"
	"testing"
)

func TestAnomalyCatalogConsistency(t *testing.T) {
	entries := AnomalyCatalog()
	byID := make(map[string]AnomalyInfo, len(entries))
	for _, entry := range entries {
		if byID[entry.ID].ID != "" {
			t.Fatalf("duplicate catalog ID %q", entry.ID)
		}
		byID[entry.ID] = entry
		if entry.Brief == "" {
			t.Errorf("empty brief for %q", entry.ID)
		}
		if explanation, ok := AnomalyExplanation(entry.ID); !ok || explanation == "" {
			t.Errorf("missing explanation for %q", entry.ID)
		}
	}
	for _, rule := range DefaultThresholds() {
		entry, ok := byID[rule.Metric]
		if !ok {
			t.Errorf("rule %q has no catalog entry", rule.Metric)
			continue
		}
		if entry.Category != rule.Category || entry.Legacy {
			t.Errorf("active rule %q has category %q and legacy=%v", rule.Metric, entry.Category, entry.Legacy)
		}
	}
	if got, want := legacyAnomalyIDs(), []string{"cpu_saturation", "disk_latency", "memory_saturation"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("legacy IDs = %v, want %v", got, want)
	}
	for _, id := range legacyAnomalyIDs() {
		entry := byID[id]
		if !entry.Legacy || entry.Category != "general" {
			t.Errorf("legacy entry %q = %+v", id, entry)
		}
	}

	files, err := fs.ReadDir(explanationFiles, "explanations")
	if err != nil {
		t.Fatal(err)
	}
	markdownFiles := 0
	for _, file := range files {
		if strings.HasSuffix(file.Name(), ".md") {
			markdownFiles++
			id := strings.TrimSuffix(file.Name(), ".md")
			if _, ok := byID[id]; !ok {
				t.Errorf("explanation %q has neither an active rule nor a legacy marker", id)
			}
		}
	}
	if markdownFiles != len(entries) {
		t.Fatalf("explanations = %d, catalog entries = %d", markdownFiles, len(entries))
	}
}

func TestAnomalyExplanationRejectsUnknownIDs(t *testing.T) {
	for _, id := range []string{"", "unknown", "../handlers", "cpu_utilization/extra"} {
		if explanation, ok := AnomalyExplanation(id); ok || explanation != "" {
			t.Errorf("AnomalyExplanation(%q) = %q, %v", id, explanation, ok)
		}
	}
}
