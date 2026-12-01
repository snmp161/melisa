package analysis

import (
	"cmp"
	"embed"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"text/template"

	"github.com/snmp161/melisa/internal/bcc"
	"github.com/snmp161/melisa/internal/report"
)

//go:embed templates
var aiPromptFiles embed.FS

type aiPromptResource struct {
	Name        string
	Utilization float64
	Saturation  float64
	Errors      int
}

type aiPromptData struct {
	Report           *report.Report
	ShowContainer    bool
	Targeted         bool
	HasPIDs          bool
	HasCgroups       bool
	PIDScope         string
	CgroupScope      string
	PIDFiltered      string
	HostWide         string
	FocusAreas       string
	Resources        []aiPromptResource
	HasStacks        bool
	HasHistograms    bool
	Tier2Total       int
	Tier2Empty       int
	Tier2Failed      int
	MostlyEmpty      bool
	ObserverMemoryMB int64
}

// GenerateAIPromptWithScope includes explicit process and cgroup collection scope.
func GenerateAIPromptWithScope(reportData *report.Report, targetPIDs []int, targetCgroups []string) *report.AIContext {
	context := &report.AIContext{
		Methodology:   "USE Method (Utilization, Saturation, Errors) by Brendan Gregg",
		KnownPatterns: knownAntiPatterns(),
	}
	prompt, err := renderAIPrompt(newAIPromptData(reportData, targetPIDs, targetCgroups))
	if err != nil {
		context.Prompt = "AI prompt template error: " + err.Error()
		return context
	}
	context.Prompt = prompt
	return context
}

func renderAIPrompt(data aiPromptData) (string, error) {
	promptTemplate, err := template.New("ai_prompt.tmpl").Funcs(template.FuncMap{
		"upper": func(value report.Severity) string { return strings.ToUpper(string(value)) },
	}).ParseFS(aiPromptFiles, "templates/ai_prompt.tmpl")
	if err != nil {
		return "", fmt.Errorf("parse AI prompt template: %w", err)
	}
	var output strings.Builder
	if err := promptTemplate.Execute(&output, data); err != nil {
		return "", fmt.Errorf("render AI prompt: %w", err)
	}
	return output.String(), nil
}

func newAIPromptData(reportData *report.Report, targetPIDs []int, targetCgroups []string) aiPromptData {
	data := aiPromptData{
		Report:        reportData,
		Targeted:      len(targetPIDs) > 0 || len(targetCgroups) > 0,
		HasPIDs:       len(targetPIDs) > 0,
		HasCgroups:    len(targetCgroups) > 0,
		PIDScope:      joinPIDs(targetPIDs),
		CgroupScope:   strings.Join(targetCgroups, ", "),
		FocusAreas:    strings.Join(reportData.Metadata.FocusAreas, ", "),
		ShowContainer: reportData.Metadata.ContainerEnv != "" && reportData.Metadata.ContainerEnv != "none",
	}
	if len(targetPIDs) > 0 {
		filtered, hostWide := bccPIDScope(reportData)
		data.PIDFiltered = strings.Join(filtered, ", ")
		data.HostWide = strings.Join(hostWide, ", ")
	}
	for name, use := range reportData.Summary.Resources {
		data.Resources = append(data.Resources, aiPromptResource{
			Name: name, Utilization: use.Utilization, Saturation: use.Saturation, Errors: use.Errors,
		})
	}
	slices.SortFunc(data.Resources, func(a, b aiPromptResource) int { return cmp.Compare(a.Name, b.Name) })
	for _, results := range reportData.Categories {
		for _, result := range results {
			data.HasStacks = data.HasStacks || len(result.Stacks) > 0
			data.HasHistograms = data.HasHistograms || len(result.Histograms) > 0
			if result.Tier != 2 {
				continue
			}
			data.Tier2Total++
			if len(result.Errors) > 0 {
				data.Tier2Failed++
			} else if len(result.Histograms) == 0 && len(result.Events) == 0 && len(result.Stacks) == 0 {
				data.Tier2Empty++
			}
		}
	}
	data.MostlyEmpty = data.Tier2Total > 0 && data.Tier2Empty*2 > data.Tier2Total
	if overhead := reportData.Metadata.ObserverOverhead; overhead != nil {
		data.ObserverMemoryMB = overhead.MemoryRSSBytes / (1024 * 1024)
	}
	return data
}

func bccPIDScope(reportData *report.Report) ([]string, []string) {
	filteredSet := make(map[string]bool)
	hostWideSet := make(map[string]bool)
	for _, results := range reportData.Categories {
		for _, result := range results {
			spec, ok := bcc.Registry()[result.Collector]
			if !ok {
				continue
			}
			switch {
			case result.Tier >= 3:
				hostWideSet[result.Collector] = true
			case spec.PIDFlag != "":
				filteredSet[result.Collector] = true
			default:
				hostWideSet[result.Collector] = true
			}
		}
	}
	return sortedToolNames(filteredSet), sortedToolNames(hostWideSet)
}

func sortedToolNames(set map[string]bool) []string {
	names := make([]string, 0, len(set))
	for name := range set {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func joinPIDs(pids []int) string {
	values := make([]string, len(pids))
	for i, pid := range pids {
		values[i] = strconv.Itoa(pid)
	}
	return strings.Join(values, ",")
}

func knownAntiPatterns() []string {
	content, err := aiPromptFiles.ReadFile("templates/anti_patterns.txt")
	if err != nil {
		return nil
	}
	return slices.Collect(strings.SplitSeq(strings.TrimSpace(string(content)), "\n"))
}
