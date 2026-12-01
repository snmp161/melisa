package analysis

import "github.com/snmp161/melisa/internal/report"

func dataOf[T any](reportData *report.Report, category report.Category) (*T, bool) {
	if reportData == nil {
		return nil, false
	}
	for _, result := range reportData.Categories[string(category)] {
		if data, ok := result.Data.(*T); ok {
			return data, true
		}
	}
	return nil, false
}

func forEachData[T any](reportData *report.Report, category report.Category, fn func(*T)) {
	if reportData == nil {
		return
	}
	for _, result := range reportData.Categories[string(category)] {
		if data, ok := result.Data.(*T); ok {
			fn(data)
		}
	}
}
