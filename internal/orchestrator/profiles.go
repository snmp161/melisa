package orchestrator

import "time"

const (
	profileAll     = "all"
	profileDefault = "default"
)

// ProfileConfig defines collection parameters for a named profile.
type ProfileConfig struct {
	Duration   time.Duration
	Collectors []string // list of collector names, or ["all"]
	Extra      []string // additional collectors for deep profiles
}

func profileConfigs() map[string]ProfileConfig {
	return map[string]ProfileConfig{
		"quick": {
			Duration: 10 * time.Second,
			Collectors: []string{
				"cpu_utilization",
				"memory_info",
				"disk_stats",
				"network_stats",
				"system_info",
				"process_info",
				"biolatency", // Tier 2 if available
				"tcpretrans", // Tier 2 if available
				"opensnoop",  // high signal process tracing
				"oomkill",    // OOM kill events
			},
		},
		"standard": {
			Duration:   30 * time.Second,
			Collectors: []string{profileDefault},
		},
		"deep": {
			Duration:   60 * time.Second,
			Collectors: []string{"all"},
			Extra: []string{
				"memleak",
				"offwaketime",
				"biostacks",
				"wakeuptime",
				"biotop",
				"tcpstates",
				"tcplife",
			},
		},
	}
}

// GetProfile returns the profile config for the given name.
// Falls back to "standard" if unknown.
func GetProfile(name string) ProfileConfig {
	if p, ok := profileConfigs()[name]; ok {
		return p
	}
	return profileConfigs()["standard"]
}

// ProfileNames returns available profile names.
func ProfileNames() []string {
	return []string{"quick", "standard", "deep"}
}
