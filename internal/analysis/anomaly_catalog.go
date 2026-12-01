package analysis

import (
	"cmp"
	"embed"
	"io/fs"
	"slices"
	"strings"

	"github.com/snmp161/melisa/internal/report"
)

//go:embed explanations
var explanationFiles embed.FS

type AnomalyInfo struct {
	ID       string
	Category report.Category
	Brief    string
	Legacy   bool
}

func AnomalyExplanation(id string) (string, bool) {
	path := "explanations/" + id + ".md"
	if !fs.ValidPath(path) {
		return "", false
	}
	content, err := explanationFiles.ReadFile(path)
	if err != nil {
		return "", false
	}
	return string(content), true
}

func AnomalyCatalog() []AnomalyInfo {
	entries := make([]AnomalyInfo, 0, 40)
	seen := make(map[string]bool, 40)
	for _, rule := range DefaultThresholds() {
		entries = append(entries, AnomalyInfo{
			ID: rule.Metric, Category: rule.Category, Brief: anomalyBrief(rule.Metric),
		})
		seen[rule.Metric] = true
	}
	for _, id := range legacyAnomalyIDs() {
		if seen[id] {
			continue
		}
		entries = append(entries, AnomalyInfo{ID: id, Category: "general", Brief: anomalyBrief(id), Legacy: true})
	}
	slices.SortFunc(entries, func(a, b AnomalyInfo) int {
		return cmp.Or(cmp.Compare(a.Category, b.Category), cmp.Compare(a.ID, b.ID))
	})
	return entries
}

func anomalyBrief(id string) string {
	explanation, ok := AnomalyExplanation(id)
	if !ok {
		return id
	}
	for line := range strings.SplitSeq(explanation, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return strings.ReplaceAll(line, "**", "")
		}
	}
	return id
}

func legacyAnomalyIDs() []string {
	content, err := explanationFiles.ReadFile("explanations/legacy.txt")
	if err != nil {
		return nil
	}
	return strings.Fields(string(content))
}
