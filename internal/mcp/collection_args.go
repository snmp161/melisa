package mcp

import (
	"fmt"
	"math"
)

func strictStringArg(args map[string]any, key, defaultValue string) (string, error) {
	value, ok := args[key]
	if !ok || value == nil {
		return defaultValue, nil
	}
	text, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("%s must be a string", key)
	}
	if text == "" {
		return defaultValue, nil
	}
	return text, nil
}

func numberArg(args map[string]any, key string) (float64, bool, error) {
	value, ok := args[key]
	if !ok || value == nil {
		return 0, false, nil
	}
	number, ok := value.(float64)
	if !ok {
		return 0, false, fmt.Errorf("%s must be a number", key)
	}
	return number, true, nil
}

func pidArgument(args map[string]any) ([]int, error) {
	pid, found, err := numberArg(args, "pid")
	if err != nil || !found {
		return nil, err
	}
	if pid <= 0 || pid != math.Trunc(pid) || pid > math.MaxInt32 {
		return nil, fmt.Errorf("pid must be a positive integer no greater than %d", math.MaxInt32)
	}
	return []int{int(pid)}, nil
}

func eventLimitArgument(args map[string]any) (int, error) {
	limit, found, err := numberArg(args, "max_events")
	if err != nil {
		return 0, err
	}
	if !found {
		return defaultMCPEventLimit, nil
	}
	if limit <= 0 || limit != math.Trunc(limit) || limit > maxMCPEventLimit {
		return 0, fmt.Errorf("max_events must be a positive integer no greater than %d", maxMCPEventLimit)
	}
	return int(limit), nil
}
