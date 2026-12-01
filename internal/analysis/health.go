package analysis

import "github.com/snmp161/melisa/internal/report"

// ComputeHealthScore computes a 0-100 health score.
// 100 = healthy, 0 = critical.
// Based on USE methodology: deduct points for utilization/saturation/errors.
func ComputeHealthScore(resources map[string]report.USEMetric, anomalies []report.Anomaly) int {
	score := 100
	for resource, use := range resources {
		weight := resourceWeight(report.Category(resource))
		switch {
		case use.Utilization >= 95:
			score -= int(15 * weight)
		case use.Utilization >= 85:
			score -= int(8 * weight)
		case use.Utilization >= 70:
			score -= int(3 * weight)
		}
		switch {
		case use.Saturation > 50:
			score -= int(15 * weight)
		case use.Saturation > 10:
			score -= int(8 * weight)
		case use.Saturation > 1:
			score -= int(3 * weight)
		}
		switch {
		case use.Errors > 1000:
			score -= int(10 * weight)
		case use.Errors > 100:
			score -= int(5 * weight)
		case use.Errors > 0:
			score -= int(2 * weight)
		}
	}
	for _, anomaly := range anomalies {
		switch anomaly.Severity {
		case "critical":
			score -= 10
		case "warning":
			score -= 5
		}
	}
	return min(max(score, 0), 100)
}

func resourceWeight(resource report.Category) float64 {
	switch resource {
	case categoryCPU, categoryMemory:
		return 1.5
	case categoryDisk, categoryNetwork:
		return 1.0
	case "container_cpu", "container_memory":
		return 1.2
	default:
		return 0.5
	}
}
