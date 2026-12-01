package main

import (
	"context"
	"errors"
	"testing"

	"github.com/snmp161/melisa/internal/orchestrator"
	"github.com/snmp161/melisa/internal/report"
)

func TestCollectionExitCodes(t *testing.T) {
	collectionFailure := errors.New("collection failed")
	for _, test := range []struct {
		name       string
		severity   report.Severity
		partial    bool
		collectErr error
		failOn     string
		nagios     bool
		want       int
	}{
		{name: "default ignores critical", severity: report.SeverityCritical, want: 0},
		{name: "warning", severity: report.SeverityWarning, failOn: "warning", want: 1},
		{name: "warning below critical", severity: report.SeverityWarning, failOn: "critical", want: 3},
		{name: "critical on warning", severity: report.SeverityCritical, failOn: "warning", want: 2},
		{name: "critical", severity: report.SeverityCritical, failOn: "critical", want: 2},
		{name: "partial on warning", partial: true, failOn: "warning", want: 3},
		{name: "partial on critical", partial: true, failOn: "critical", want: 3},
		{name: "healthy critical threshold", failOn: "critical", want: 0},
		{name: "nagios warning", severity: report.SeverityWarning, failOn: "warning", nagios: true, want: 1},
		{name: "nagios critical", severity: report.SeverityCritical, failOn: "critical", nagios: true, want: 2},
		{name: "nagios partial", partial: true, failOn: "critical", nagios: true, want: 3},
		{name: "collection error", collectErr: collectionFailure, failOn: "warning", want: 4},
		{name: "nagios collection error", collectErr: collectionFailure, failOn: "critical", nagios: true, want: 3},
		{name: "default collection error", collectErr: collectionFailure, want: 1},
		{name: "nagios without opt-in", severity: report.SeverityCritical, nagios: true, want: 0},
		{name: "nil report", failOn: "warning", want: 4},
		{name: "nil report nagios", failOn: "critical", nagios: true, want: 3},
		{name: "invalid threshold", failOn: "partial", want: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			var reportData *report.Report
			if test.collectErr == nil && test.name != "nil report" && test.name != "nil report nagios" {
				reportData = &report.Report{Summary: report.Summary{}}
				if test.severity != "" {
					reportData.Summary.Anomalies = []report.Anomaly{{Severity: test.severity}}
				}
				if test.partial {
					reportData.Categories = map[string][]report.Result{"cpu": {{Errors: []string{"unavailable"}}}}
				}
			}
			err := collectionExitError(reportData, test.collectErr, test.failOn, test.nagios)
			if test.want == 0 {
				if err != nil {
					t.Fatalf("error = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatal("expected an exit error")
			}
			if got := errorExitCode(err); got != test.want {
				t.Fatalf("exit code = %d, want %d (%v)", got, test.want, err)
			}
		})
	}
}

func TestCLIWritesReportBeforeFailureExit(t *testing.T) {
	captures := &commandCaptures{}
	deps := commandDependencies{
		collect: func(context.Context, orchestrator.Options) (*report.Report, error) {
			return &report.Report{Summary: report.Summary{Anomalies: []report.Anomaly{{Severity: report.SeverityCritical}}}}, nil
		},
		writeJSON: func(*report.Report, string) error {
			captures.writeCalls++
			return nil
		},
	}
	cmd := newRootCmd(deps)
	cmd.SetArgs([]string{"collect", "--fail-on", "critical"})
	if err := cmd.Execute(); errorExitCode(err) != 2 {
		t.Fatalf("exit code = %d, want 2 (%v)", errorExitCode(err), err)
	}
	if captures.writeCalls != 1 {
		t.Fatal("report was not written before the failure exit")
	}
}

func TestErrorExitCodeDefaultsToOne(t *testing.T) {
	if got := errorExitCode(errors.New("ordinary")); got != 1 {
		t.Fatalf("exit code = %d, want 1", got)
	}
}
