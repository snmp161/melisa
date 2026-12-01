package analysis

import "testing"

func TestDefaultThresholdsReturnsIndependentRules(t *testing.T) {
	first := DefaultThresholds()
	metric := first[0].Metric
	warning := first[0].Warning
	first[0].Metric = "mutated"
	first[0].Warning = -1
	second := DefaultThresholds()
	if second[0].Metric != metric || second[0].Warning != warning {
		t.Fatalf("thresholds were mutated: %+v", second[0])
	}
}
