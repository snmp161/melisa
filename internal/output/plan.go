package output

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/snmp161/melisa/internal/report"
)

type PlannedCollector struct {
	Name      string          `json:"name"`
	Category  report.Category `json:"category"`
	Tier      int             `json:"tier"`
	Run       bool            `json:"run"`
	Args      []string        `json:"args,omitempty"`
	CostClass string          `json:"cost_class"`
	Reason    string          `json:"reason,omitempty"`
}

type CollectionPlan struct {
	Profile          string             `json:"profile"`
	ExpectedDuration string             `json:"expected_duration"`
	TimeBudget       string             `json:"time_budget,omitempty"`
	MaxParallel      int                `json:"max_parallel"`
	Collectors       []PlannedCollector `json:"collectors"`
}

func WritePlanFile(plan *CollectionPlan, path, format string) error {
	if plan == nil {
		return fmt.Errorf("collection plan is nil")
	}
	if format != "json" && format != "text" {
		return fmt.Errorf("format must be json or text")
	}
	var writer io.Writer = os.Stdout
	if path != "" && path != "-" {
		// #nosec G304 -- path is the explicit CLI output destination.
		file, err := os.Create(path)
		if err != nil {
			return fmt.Errorf("create output file: %w", err)
		}
		defer func() { _ = file.Close() }()
		writer = file
	}
	if format == "json" {
		encoder := json.NewEncoder(writer)
		encoder.SetIndent("", "  ")
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(plan); err != nil {
			return fmt.Errorf("encode collection plan: %w", err)
		}
		return nil
	}
	_, err := io.WriteString(writer, FormatPlan(plan))
	return err
}

func FormatPlan(plan *CollectionPlan) string {
	var output strings.Builder
	fmt.Fprintf(&output, "Profile %s | expected %s | max_parallel %d\n", plan.Profile, plan.ExpectedDuration, plan.MaxParallel)
	if plan.TimeBudget != "" {
		fmt.Fprintf(&output, "Total time budget: %s\n", plan.TimeBudget)
	}
	for _, item := range plan.Collectors {
		action := "RUN "
		if !item.Run {
			action = "SKIP"
		}
		line := fmt.Sprintf("%s %s (tier %d, %s)", action, item.Name, item.Tier, item.CostClass)
		if len(item.Args) > 0 {
			line += " args=" + strings.Join(item.Args, " ")
		}
		if item.Reason != "" {
			line += " reason=" + item.Reason
		}
		output.WriteString(boundedSummaryLine(line))
		output.WriteByte('\n')
	}
	return output.String()
}
