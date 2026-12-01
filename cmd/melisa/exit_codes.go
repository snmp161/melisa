package main

import (
	"errors"
	"fmt"

	"github.com/snmp161/melisa/internal/report"
)

const (
	exitWarning         = 1
	exitCritical        = 2
	exitPartial         = 3
	exitCollectionError = 4
)

type exitError struct {
	code int
	err  error
}

func (e *exitError) Error() string { return e.err.Error() }
func (e *exitError) Unwrap() error { return e.err }

func errorExitCode(err error) int {
	if outcome, ok := errors.AsType[*exitError](err); ok {
		return outcome.code
	}
	return 1
}

func collectionExitError(reportData *report.Report, collectErr error, failOn string, nagios bool) error {
	if failOn != string(report.SeverityWarning) && failOn != string(report.SeverityCritical) && failOn != "" {
		return fmt.Errorf("fail-on must be warning or critical")
	}
	if collectErr != nil {
		if failOn == "" {
			return collectErr
		}
		if nagios {
			return &exitError{code: 3, err: collectErr}
		}
		return &exitError{code: exitCollectionError, err: collectErr}
	}
	if failOn == "" {
		return nil
	}
	if reportData == nil {
		code := exitCollectionError
		if nagios {
			code = exitPartial
		}
		return &exitError{code: code, err: errors.New("collection returned no report")}
	}

	severity := reportSeverity(reportData)
	if severity == report.SeverityCritical && (failOn == "warning" || failOn == "critical") {
		return &exitError{code: exitCritical, err: errors.New("critical anomaly detected")}
	}
	partial := partialReport(reportData)
	if failOn == "critical" {
		if severity == report.SeverityWarning || partial {
			return &exitError{code: exitPartial, err: errors.New("partial report")}
		}
		return nil
	}
	if severity == report.SeverityWarning {
		return &exitError{code: exitWarning, err: errors.New("warning anomaly detected")}
	}
	if partial {
		return &exitError{code: exitPartial, err: errors.New("partial report")}
	}
	return nil
}

func reportSeverity(reportData *report.Report) report.Severity {
	for _, anomaly := range reportData.Summary.Anomalies {
		if anomaly.Severity == report.SeverityCritical {
			return report.SeverityCritical
		}
	}
	for _, anomaly := range reportData.Summary.Anomalies {
		if anomaly.Severity == report.SeverityWarning {
			return report.SeverityWarning
		}
	}
	return ""
}

func partialReport(reportData *report.Report) bool {
	for _, results := range reportData.Categories {
		for _, result := range results {
			if len(result.Errors) > 0 || result.Truncated {
				return true
			}
		}
	}
	return false
}
