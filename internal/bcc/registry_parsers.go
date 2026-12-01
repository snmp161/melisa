package bcc

import "github.com/snmp161/melisa/internal/report"

func ResultParser(parse func(string) (*report.Result, error)) func(string, int) (*report.Result, error) {
	return func(raw string, _ int) (*report.Result, error) {
		return parse(raw)
	}
}

func HistogramResultParser(tool string, category report.Category, name, unit string) func(string, int) (*report.Result, error) {
	return func(raw string, _ int) (*report.Result, error) {
		return ParseHistogramResult(raw, tool, category, name, unit)
	}
}

func FoldedTimeResultParser(tool, stackType string) func(string, int) (*report.Result, error) {
	return func(raw string, _ int) (*report.Result, error) {
		stacks, err := ParseFoldedStacks(raw, stackType)
		if err != nil {
			return nil, err
		}
		var totalUS int64
		for _, stack := range stacks {
			totalUS += int64(stack.Count)
		}
		return &report.Result{
			Collector: tool, Category: categoryStacktrace, Tier: 2, Stacks: stacks,
			Data: &report.StackData{TotalSamples: len(stacks), UniqueStacks: len(stacks), TotalUs: totalUS},
		}, nil
	}
}

func FoldedCountResultParser(tool, stackType string) func(string, int) (*report.Result, error) {
	return func(raw string, _ int) (*report.Result, error) {
		stacks, err := ParseFoldedStacks(raw, stackType)
		if err != nil {
			return nil, err
		}
		totalSamples := 0
		for _, stack := range stacks {
			totalSamples += stack.Count
		}
		return &report.Result{
			Collector: tool, Category: categoryStacktrace, Tier: 2, Stacks: stacks,
			Data: &report.StackData{TotalSamples: totalSamples, UniqueStacks: len(stacks)},
		}, nil
	}
}
