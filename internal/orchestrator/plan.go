package orchestrator

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/snmp161/melisa/internal/bcc"
	"github.com/snmp161/melisa/internal/collector"
	"github.com/snmp161/melisa/internal/output"
)

// Preview returns the collectors and arguments that a collection would use.
func Preview(_ context.Context, opts Options) (*output.CollectionPlan, error) {
	cfg, collectors, err := prepareConfig(opts)
	if err != nil {
		return nil, err
	}
	cfg.Quiet = true
	active := New(collectors, cfg).filterCollectors()
	selected := make(map[string]bool, len(active))
	for _, item := range active {
		selected[item.Name()] = true
	}
	registry := bcc.Registry()
	pressure := readHostPressure(cfg.ProcRoot).reason()
	plan := &output.CollectionPlan{
		Profile: cfg.Profile, ExpectedDuration: cfg.Duration.String(), MaxParallel: cfg.MaxParallel,
	}
	if cfg.TimeBudget > 0 {
		plan.TimeBudget = cfg.TimeBudget.String()
	}
	for _, item := range collectors {
		availability := item.Available()
		planned := output.PlannedCollector{
			Name: item.Name(), Category: item.Category(), Tier: availability.Tier,
			Run: availability.Tier > 0 && selected[item.Name()], CostClass: "normal",
		}
		spec := registry[item.Name()]
		if spec != nil {
			if spec.CostClass == bcc.CostExpensive {
				planned.CostClass = "expensive"
			}
			planned.Args = previewArgs(spec, cfg)
		}
		switch {
		case availability.Tier == 0:
			planned.Reason = availability.Reason
		case !selected[item.Name()]:
			planned.Reason = "not selected by profile or focus"
		case planned.CostClass == "expensive" && pressure != "" && !cfg.AllowExpensive:
			planned.Run = false
			planned.Reason = "host pressure: " + pressure + " (use --allow-expensive to override)"
		}
		plan.Collectors = append(plan.Collectors, planned)
	}
	slices.SortFunc(plan.Collectors, func(a, b output.PlannedCollector) int {
		return strings.Compare(a.Name, b.Name)
	})
	return plan, nil
}

func previewArgs(spec *bcc.ToolSpec, cfg collector.CollectConfig) []string {
	duration := cfg.Duration
	if duration < 5*time.Second && (spec.Name == "profile" || spec.Name == "offcputime") {
		duration = 5 * time.Second
	}
	args := spec.BuildArgs(duration)
	if spec.PIDFlag != "" && len(cfg.TargetPIDs) > 0 {
		args = append([]string{spec.PIDFlag, strconv.Itoa(cfg.TargetPIDs[0])}, args...)
	}
	return args
}
