package analysis

func psiMeasured(available *bool, values ...float64) bool {
	if available != nil {
		return *available
	}
	for _, value := range values {
		if value != 0 {
			return true
		}
	}
	return false
}
