package mcp

import (
	"fmt"
	"github.com/snmp161/melisa/internal/report"
	"slices"
)

const (
	defaultMCPEventLimit = 100
	maxMCPEventLimit     = 10000
)

type collectorError struct {
	Collector string   `json:"collector"`
	Category  string   `json:"category"`
	Tier      int      `json:"tier"`
	Errors    []string `json:"errors"`
	Truncated bool     `json:"truncated,omitempty"`
}

type collectionSummary struct {
	Metadata        report.Metadata  `json:"metadata"`
	Summary         report.Summary   `json:"summary"`
	CollectorErrors []collectorError `json:"collector_errors"`
	Message         string           `json:"message"`
}

type collectorEvents struct {
	Collector string         `json:"collector"`
	Category  string         `json:"category"`
	Events    []report.Event `json:"events"`
	Truncated bool           `json:"truncated,omitempty"`
}

type collectorHistograms struct {
	Collector  string             `json:"collector"`
	Category   string             `json:"category"`
	Histograms []report.Histogram `json:"histograms"`
}

type collectorStacks struct {
	Collector string              `json:"collector"`
	Category  string              `json:"category"`
	Stacks    []report.StackTrace `json:"stacks"`
}

type collectorData struct {
	Collector string `json:"collector"`
	Category  string `json:"category"`
	Tier      int    `json:"tier"`
	Data      any    `json:"data"`
}

type detailResponse struct {
	collectionSummary
	Events     []collectorEvents     `json:"events,omitempty"`
	Histograms []collectorHistograms `json:"histograms,omitempty"`
	Stacks     []collectorStacks     `json:"stacks,omitempty"`
	Data       []collectorData       `json:"data,omitempty"`
	AIContext  *report.AIContext     `json:"ai_context,omitempty"`
}

func validDetail(value string) bool {
	switch value {
	case "summary", "errors", "events", "histograms", "stacks", "data", "ai_prompt", "full":
		return true
	default:
		return false
	}
}

func responseForDetail(reportData *report.Report, detail string, maxEvents int) (any, error) {
	if reportData == nil {
		return nil, fmt.Errorf("collection returned no report")
	}
	if detail == "full" {
		for category, results := range reportData.Categories {
			for i := range results {
				var truncated bool
				results[i].Events, truncated = limitedEvents(results[i].Events, maxEvents)
				results[i].Truncated = results[i].Truncated || truncated
			}
			reportData.Categories[category] = results
		}
		return reportData, nil
	}

	response := detailResponse{collectionSummary: summarizeCollection(reportData)}
	switch detail {
	case "summary", "errors":
	case "events":
		response.Events = make([]collectorEvents, 0)
		for _, category := range sortedCategories(reportData.Categories) {
			for _, result := range reportData.Categories[category] {
				events, truncated := limitedEvents(result.Events, maxEvents)
				response.Events = append(response.Events, collectorEvents{
					Collector: result.Collector, Category: string(result.Category),
					Events: events, Truncated: truncated,
				})
			}
		}
	case "histograms":
		response.Histograms = make([]collectorHistograms, 0)
		for _, category := range sortedCategories(reportData.Categories) {
			for _, result := range reportData.Categories[category] {
				response.Histograms = append(response.Histograms, collectorHistograms{
					Collector: result.Collector, Category: string(result.Category), Histograms: result.Histograms,
				})
			}
		}
	case "stacks":
		response.Stacks = make([]collectorStacks, 0)
		for _, category := range sortedCategories(reportData.Categories) {
			for _, result := range reportData.Categories[category] {
				response.Stacks = append(response.Stacks, collectorStacks{
					Collector: result.Collector, Category: string(result.Category), Stacks: result.Stacks,
				})
			}
		}
	case "data":
		response.Data = make([]collectorData, 0)
		for _, category := range sortedCategories(reportData.Categories) {
			for _, result := range reportData.Categories[category] {
				response.Data = append(response.Data, collectorData{
					Collector: result.Collector, Category: string(result.Category), Tier: result.Tier, Data: result.Data,
				})
			}
		}
	case "ai_prompt":
		response.AIContext = reportData.AIContext
	default:
		return nil, fmt.Errorf("unknown detail %q", detail)
	}
	return response, nil
}

func summarizeCollection(reportData *report.Report) collectionSummary {
	summary := collectionSummary{
		Metadata:        reportData.Metadata,
		Summary:         reportData.Summary,
		CollectorErrors: make([]collectorError, 0),
		Message:         "Collection summary. Use detail=events, histograms, stacks, data, ai_prompt, or full for more data; max_events bounds event output.",
	}
	for _, category := range sortedCategories(reportData.Categories) {
		for _, result := range reportData.Categories[category] {
			if len(result.Errors) == 0 && !result.Truncated {
				continue
			}
			summary.CollectorErrors = append(summary.CollectorErrors, collectorError{
				Collector: result.Collector,
				Category:  string(result.Category),
				Tier:      result.Tier,
				Errors:    append([]string(nil), result.Errors...),
				Truncated: result.Truncated,
			})
		}
	}
	return summary
}

func limitedEvents(events []report.Event, limit int) ([]report.Event, bool) {
	if len(events) <= limit {
		return events, false
	}
	return events[:limit], true
}

func sortedCategories(categories map[string][]report.Result) []string {
	names := make([]string, 0, len(categories))
	for name := range categories {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}
