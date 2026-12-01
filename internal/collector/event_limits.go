package collector

import "fmt"

const (
	DefaultMaxEventsPerCollector   = 1000
	MaxEventsPerCollectorHardLimit = 100000
)

// NormalizeMaxEvents applies the default and hard upper bound shared by collectors.
func NormalizeMaxEvents(value int) (int, error) {
	if value < 0 || value > MaxEventsPerCollectorHardLimit {
		return 0, fmt.Errorf("max-events must be between 0 and %d (0 means %d)", MaxEventsPerCollectorHardLimit, DefaultMaxEventsPerCollector)
	}
	if value == 0 {
		return DefaultMaxEventsPerCollector, nil
	}
	return value, nil
}
