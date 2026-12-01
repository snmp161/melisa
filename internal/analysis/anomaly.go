package analysis

import (
	"fmt"
	"strings"

	"github.com/snmp161/melisa/internal/report"
)

// Threshold defines an anomaly detection rule.
type Threshold struct {
	Metric    string
	Category  report.Category
	Warning   float64
	Critical  float64
	Evaluator func(reportData *report.Report) (float64, bool)
	Message   func(value float64) string
}

// histogramP99Evaluator returns an evaluator that searches for histograms
// from a given collector and returns the max P99 value in milliseconds.
// If rotational is true, only matches histograms for rotational (HDD) devices;
// if false, only matches non-rotational (SSD/NVMe) devices.
// It cross-references with Tier 1 disk data to determine device type.
func histogramP99Evaluator(collectorName report.CollectorName, rotational bool) func(*report.Report) (float64, bool) {
	return func(r *report.Report) (float64, bool) {
		devices := make(map[string]bool)
		forEachData(r, categoryDisk, func(disk *report.DiskData) {
			for _, device := range disk.Devices {
				devices[device.Name] = device.Rotational
			}
		})
		var maximum float64
		found := false
		for _, results := range r.Categories {
			value, ok := histogramResultsP99(results, collectorName, rotational, devices)
			if ok {
				maximum = max(maximum, value)
				found = true
			}
		}
		return maximum, found
	}
}

func histogramResultsP99(results []report.Result, collector report.CollectorName, rotational bool, devices map[string]bool) (float64, bool) {
	var maximum float64
	found := false
	for _, result := range results {
		if result.Collector != string(collector) {
			continue
		}
		for _, histogram := range result.Histograms {
			if histogram.P99 <= 0 || !matchesDeviceType(histogram.Name, collector, rotational, devices) {
				continue
			}
			value := histogram.P99
			if histogram.Unit == "us" {
				value /= 1000
			}
			maximum = max(maximum, value)
			found = true
		}
	}
	return maximum, found
}

func matchesDeviceType(histogram string, collector report.CollectorName, rotational bool, devices map[string]bool) bool {
	if collector != "biolatency" || len(devices) == 0 {
		return true
	}
	name := extractDeviceName(histogram)
	if name == "" {
		return true
	}
	deviceRotational, known := devices[name]
	return !known || deviceRotational == rotational
}

// extractDeviceName extracts a device name from a histogram name like
// "block_io_latency_nvme0n1" → "nvme0n1".
func extractDeviceName(histName string) string {
	name, found := strings.CutPrefix(histName, "block_io_latency_")
	if found && name != "" {
		return name
	}
	return ""
}

// DetectAnomalies runs all threshold checks against the report.
func DetectAnomalies(reportData *report.Report) []report.Anomaly {
	var anomalies []report.Anomaly

	for _, threshold := range DefaultThresholds() {
		value, found := threshold.Evaluator(reportData)
		if !found {
			continue
		}

		var severity report.Severity
		switch {
		case value >= threshold.Critical:
			severity = "critical"
		case value >= threshold.Warning:
			severity = "warning"
		default:
			continue // below all thresholds
		}

		anomalies = append(anomalies, report.Anomaly{
			Severity:  severity,
			Category:  threshold.Category,
			Metric:    threshold.Metric,
			Message:   threshold.Message(value),
			Value:     fmt.Sprintf("%.2f", value),
			Threshold: fmt.Sprintf("warning=%.0f, critical=%.0f", threshold.Warning, threshold.Critical),
		})
	}

	return anomalies
}

func multiQueueNetwork(net *report.NetworkData) bool {
	singleQueue := false
	for _, iface := range net.Interfaces {
		if iface.RxQueues > 1 {
			return true
		}
		if iface.RxQueues == 1 {
			singleQueue = true
		}
	}
	return !singleQueue
}
