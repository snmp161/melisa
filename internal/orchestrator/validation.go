package orchestrator

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// ResolveProfile returns a named profile or an error listing valid names.
func ResolveProfile(name string) (ProfileConfig, error) {
	profile, ok := profileConfigs()[name]
	if !ok {
		return ProfileConfig{}, fmt.Errorf("unknown profile %q (valid: %s)", name, strings.Join(ProfileNames(), ", "))
	}
	return profile, nil
}

// ParseDuration parses an explicit positive duration from CLI or MCP.
func ParseDuration(value string) (time.Duration, error) {
	duration, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("invalid duration %q: %w", value, err)
	}
	if duration <= 0 {
		return 0, fmt.Errorf("duration must be positive, got %s", duration)
	}
	return duration, nil
}

// EffectiveDuration applies an optional override to the profile default.
func EffectiveDuration(profile ProfileConfig, override time.Duration) (time.Duration, error) {
	if override < 0 {
		return 0, fmt.Errorf("duration must not be negative, got %s", override)
	}
	if override == 0 {
		return profile.Duration, nil
	}
	return override, nil
}

// ParseFocus parses a comma-separated focus argument.
func ParseFocus(value string) ([]string, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	return NormalizeFocus(strings.Split(value, ","))
}

// NormalizeFocus validates focus areas and normalizes "all" to no filtering.
func NormalizeFocus(focus []string) ([]string, error) {
	if len(focus) == 0 {
		return nil, nil
	}
	normalized := make([]string, 0, len(focus))
	for _, area := range focus {
		area = strings.TrimSpace(area)
		if area == "" {
			return nil, fmt.Errorf("focus contains an empty area (valid: %s)", strings.Join(validFocusNames(), ", "))
		}
		if area == "all" {
			if len(focus) != 1 {
				return nil, fmt.Errorf("focus %q cannot be combined with other areas", "all")
			}
			return nil, nil
		}
		if _, ok := focusCategorySet()[area]; !ok && area != "stacktrace" {
			return nil, fmt.Errorf("unknown focus area %q (valid: %s)", area, strings.Join(validFocusNames(), ", "))
		}
		normalized = append(normalized, area)
	}
	return normalized, nil
}

func validFocusNames() []string {
	names := []string{"all", "stacktrace"}
	for name := range focusCategorySet() {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}
