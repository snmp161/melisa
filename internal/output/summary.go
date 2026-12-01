package output

import (
	"cmp"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/snmp161/melisa/internal/report"
)

const summaryWidth = 100

// WriteTextFile writes a human-readable report to a file or stdout.
func WriteTextFile(reportData *report.Report, path string, color bool) error {
	if path == "" || path == "-" {
		return WriteText(os.Stdout, reportData, color)
	}
	// #nosec G304 -- path is the explicit CLI output destination.
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create output file: %w", err)
	}
	if err := WriteText(file, reportData, color); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close output file: %w", err)
	}
	return nil
}

// WriteText renders a bounded, human-readable report summary.
func WriteText(writer io.Writer, reportData *report.Report, color bool) error {
	if reportData == nil {
		return fmt.Errorf("report is nil")
	}
	var output strings.Builder
	metadata := reportData.Metadata
	environment := metadata.ContainerEnv
	if environment == "" || environment == "none" {
		environment = "host"
	}
	writeSummaryLine(&output, color, fmt.Sprintf("Host %s | kernel %s | %d CPUs | %d GB | %s",
		metadata.Hostname, metadata.KernelVersion, metadata.CPUs, metadata.MemoryGB, environment), "")
	writeSummaryLine(&output, color, fmt.Sprintf("Profile %s | duration %s | schema %s | health %d/100",
		metadata.Profile, metadata.Duration, metadata.SchemaVersion, reportData.Summary.HealthScore), "")

	writeResourceSummary(&output, color, reportData.Summary.Resources)
	anomalies := sortedAnomalies(reportData.Summary.Anomalies)
	writeAnomalySummary(&output, color, anomalies)

	issues := writeCollectorIssues(&output, color, reportData.Categories)

	writeProcessSummary(&output, color, processSummary(reportData))
	writeRecommendationSummary(&output, color, reportData.Summary.Recommendations)
	writeNextCommands(&output, color, anomalies, issues)
	_, err := io.WriteString(writer, output.String())
	return err
}

func writeResourceSummary(output *strings.Builder, color bool, resources map[string]report.USEMetric) {
	writeSummaryLine(output, color, "Resources:", "")
	for _, name := range []string{"cpu", "memory", "disk", "network", "container_cpu", "container_memory"} {
		metric, ok := resources[name]
		if !ok {
			continue
		}
		status := resourceStatus(metric)
		writeSummaryLine(output, color, fmt.Sprintf("  %-17s %-8s util=%5.1f%% sat=%5.1f%% errors=%d",
			name, status, metric.Utilization, metric.Saturation, metric.Errors), status)
	}
}

func sortedAnomalies(input []report.Anomaly) []report.Anomaly {
	anomalies := slices.Clone(input)
	slices.SortFunc(anomalies, func(a, b report.Anomaly) int {
		return cmp.Or(cmp.Compare(anomalySeverityRank(a.Severity), anomalySeverityRank(b.Severity)),
			cmp.Compare(a.Category, b.Category), cmp.Compare(a.Metric, b.Metric))
	})
	return anomalies
}

func writeAnomalySummary(output *strings.Builder, color bool, anomalies []report.Anomaly) {
	writeSummaryLine(output, color, fmt.Sprintf("Anomalies (%d):", len(anomalies)), "")
	for _, anomaly := range anomalies {
		writeSummaryLine(output, color, fmt.Sprintf("  [%-8s] %s/%s: %s (value=%s threshold=%s)",
			anomaly.Severity, anomaly.Category, anomaly.Metric, anomaly.Message, anomaly.Value, anomaly.Threshold), string(anomaly.Severity))
	}
}

func writeCollectorIssues(output *strings.Builder, color bool, categories map[string][]report.Result) int {
	writeSummaryLine(output, color, "Collector issues:", "")
	issues := 0
	for _, category := range sortedResultCategories(categories) {
		for _, result := range categories[category] {
			for _, message := range result.Errors {
				issues++
				writeSummaryLine(output, color, fmt.Sprintf("  PARTIAL %s (tier %d): %s", result.Collector, result.Tier, message), "warning")
			}
			if result.Truncated {
				issues++
				writeSummaryLine(output, color, fmt.Sprintf("  PARTIAL %s: output truncated", result.Collector), "warning")
			}
		}
	}
	if issues == 0 {
		writeSummaryLine(output, color, "  none", "")
	}
	return issues
}

func writeProcessSummary(output *strings.Builder, color bool, process *report.ProcessData) {
	if process == nil {
		return
	}
	writeSummaryLine(output, color, "Top processes:", "")
	for i, item := range process.TopByCPU {
		if i == 3 {
			break
		}
		writeSummaryLine(output, color, fmt.Sprintf("  pid=%d %s cpu=%.1f%% rss=%dMiB",
			item.PID, item.Comm, item.CPUPct, item.MemRSS/(1024*1024)), "")
	}
}

func writeRecommendationSummary(output *strings.Builder, color bool, recommendations []report.Recommendation) {
	if len(recommendations) == 0 {
		return
	}
	writeSummaryLine(output, color, "Recommendations:", "")
	for i, recommendation := range recommendations {
		if i == 5 {
			break
		}
		writeSummaryLine(output, color, fmt.Sprintf("  %d. %s", recommendation.Priority, recommendation.Title), "")
	}
}

func writeNextCommands(output *strings.Builder, color bool, anomalies []report.Anomaly, issues int) {
	writeSummaryLine(output, color, "Next commands:", "")
	if len(anomalies) > 0 {
		writeSummaryLine(output, color, fmt.Sprintf("  melisa collect --profile deep --focus %s -o followup.json", anomalies[0].Category), "")
	} else {
		writeSummaryLine(output, color, "  melisa collect --profile standard -o followup.json", "")
	}
	if issues > 0 {
		writeSummaryLine(output, color, "  melisa capabilities", "")
	}
}

func anomalySeverityRank(severity report.Severity) int {
	if severity == report.SeverityCritical {
		return 0
	}
	return 1
}

func resourceStatus(metric report.USEMetric) string {
	switch {
	case metric.Utilization >= 95 || metric.Saturation > 50 || metric.Errors > 100:
		return "critical"
	case metric.Utilization >= 80 || metric.Saturation > 10 || metric.Errors > 0:
		return "warning"
	default:
		return "ok"
	}
}

func processSummary(reportData *report.Report) *report.ProcessData {
	for _, result := range reportData.Categories["process"] {
		if process, ok := result.Data.(*report.ProcessData); ok {
			return process
		}
	}
	return nil
}

func sortedResultCategories(categories map[string][]report.Result) []string {
	names := make([]string, 0, len(categories))
	for name := range categories {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func writeSummaryLine(output *strings.Builder, color bool, line, status string) {
	line = boundedSummaryLine(line)
	if color {
		code := ""
		switch status {
		case "critical":
			code = "\x1b[31m"
		case "warning":
			code = "\x1b[33m"
		case "ok":
			code = "\x1b[32m"
		}
		if code != "" {
			line = code + line + "\x1b[0m"
		}
	}
	output.WriteString(line)
	output.WriteByte('\n')
}

func boundedSummaryLine(line string) string {
	runes := []rune(line)
	if len(runes) <= summaryWidth {
		return line
	}
	return string(runes[:summaryWidth-1]) + "…"
}
