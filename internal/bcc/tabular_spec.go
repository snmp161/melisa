package bcc

import (
	"fmt"
	"github.com/snmp161/melisa/internal/report"
	"math"
	"strconv"
	"strings"
)

type columnKind uint8

const (
	columnString columnKind = iota
	columnInt
	columnFloat
)

func TabularResultParser(tool string, category report.Category) func(string, int) (*report.Result, error) {
	return func(raw string, maxEvents int) (*report.Result, error) {
		events, truncated, err := ParseTabularEventsForTool(tool, raw, maxEvents)
		if err != nil {
			return nil, err
		}
		return &report.Result{Collector: tool, Category: category, Tier: 2, Events: events, Truncated: truncated}, nil
	}
}

// ParseTabularEventsForTool parses a table using a tool-specific column specification.
func ParseTabularEventsForTool(tool, raw string, maxEvents int) ([]report.Event, bool, error) {
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	if len(lines) < 2 {
		return nil, false, nil
	}
	headerIndex := -1
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || isPreambleLine(trimmed) {
			continue
		}
		headerIndex = i
		break
	}
	if headerIndex < 0 {
		return nil, false, nil
	}
	headers := strings.Fields(lines[headerIndex])
	if len(headers) < 2 {
		return nil, false, fmt.Errorf("malformed tabular header %q", lines[headerIndex])
	}

	events := make([]report.Event, 0, len(lines)-headerIndex-1)
	truncated := false
	for _, line := range lines[headerIndex+1:] {
		line = strings.TrimSpace(line)
		if line == "" || isPreambleLine(line) || strings.HasPrefix(line, "[") || strings.Contains(line, "+0x") {
			continue
		}
		if maxEvents > 0 && len(events) >= maxEvents {
			truncated = true
			break
		}
		event, err := parseTabularRow(tool, headers, strings.Fields(line))
		if err != nil {
			return nil, false, fmt.Errorf("parse %s row %.200q: %w", tool, line, err)
		}
		events = append(events, event)
	}
	return events, truncated, nil
}

func parseTabularRow(tool string, headers, fields []string) (report.Event, error) {
	event := report.Event{Details: make(map[string]any, len(headers))}
	fieldIndex := 0
	for headerIndex, header := range headers {
		name := strings.ToLower(header)
		rest := restColumnForTool(tool)
		switch {
		case name == rest && headerIndex == len(headers)-1:
			if fieldIndex >= len(fields) {
				return event, fmt.Errorf("missing rest-of-line column %q", header)
			}
			event.Details[name] = strings.Join(fields[fieldIndex:], " ")
			fieldIndex = len(fields)
		case name == commColumnForTool(tool) && headerIndex < len(headers)-1:
			comm, next, err := parseVariableComm(tool, header, headers[headerIndex+1], fields, fieldIndex)
			if err != nil {
				return event, err
			}
			event.Comm = comm
			if name == "pcomm" {
				event.Details[name] = event.Comm
			}
			fieldIndex = next
		default:
			if fieldIndex >= len(fields) {
				return event, fmt.Errorf("missing column %q", header)
			}
			value := fields[fieldIndex]
			fieldIndex++
			if err := assignTabularValue(&event, name, value, kindForHeader(header)); err != nil {
				return event, err
			}
		}
	}
	if fieldIndex != len(fields) {
		return event, fmt.Errorf("unexpected %d trailing fields", len(fields)-fieldIndex)
	}
	return event, nil
}

func parseVariableComm(tool, header, nextHeader string, fields []string, start int) (string, int, error) {
	nextKind := kindForHeader(nextHeader)
	end := start + 1
	if nextKind != columnString {
		for end < len(fields) && !valueHasKind(fields[end], nextKind) {
			end++
		}
	}
	if end <= start || end >= len(fields) {
		return "", start, fmt.Errorf("cannot find end of variable-width %s in %s", header, tool)
	}
	return strings.Join(fields[start:end], " "), end, nil
}

func assignTabularValue(event *report.Event, name, value string, kind columnKind) error {
	switch name {
	case "time", "time(s)":
		event.Time = value
		return nil
	case "pid":
		pid, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("parse PID %q: %w", value, err)
		}
		event.PID = pid
		return nil
	}

	switch kind {
	case columnInt:
		parsed, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return fmt.Errorf("parse integer %s=%q: %w", name, value, err)
		}
		event.Details[name] = parsed
	case columnFloat:
		parsed, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return fmt.Errorf("parse number %s=%q: %w", name, value, err)
		}
		if math.IsNaN(parsed) || math.IsInf(parsed, 0) {
			event.Details[name] = value
		} else {
			event.Details[name] = parsed
		}
	default:
		event.Details[name] = value
	}
	return nil
}

func valueHasKind(value string, kind columnKind) bool {
	switch kind {
	case columnInt:
		_, err := strconv.ParseInt(value, 10, 64)
		return err == nil
	case columnFloat:
		_, err := strconv.ParseFloat(value, 64)
		return err == nil
	default:
		return false
	}
}

const (
	toolExecsnoop   = "execsnoop"
	toolOpensnoop   = "opensnoop"
	toolFilelife    = "filelife"
	toolMountsnoop  = "mountsnoop"
	toolBtrfsslower = "btrfsslower"
	toolExt4slower  = "ext4slower"
	toolXfsslower   = "xfsslower"
	toolNfsslower   = "nfsslower"
	toolZfsslower   = "zfsslower"
	toolFileslower  = "fileslower"
)

func commColumnForTool(tool string) string {
	if tool == toolExecsnoop {
		return "pcomm"
	}
	return "comm"
}

func restColumnForTool(tool string) string {
	switch tool {
	case toolExecsnoop:
		return "args"
	case toolOpensnoop:
		return "path"
	case toolFilelife:
		return "file"
	case toolMountsnoop:
		return "call"
	case toolExt4slower, toolXfsslower, toolBtrfsslower, toolNfsslower, toolZfsslower, toolFileslower:
		return "filename"
	default:
		return ""
	}
}

func kindForHeader(header string) columnKind {
	switch strings.ToLower(header) {
	case "pid", "ppid", "tgid", "tid", "uid", "gid", "fd", "err", "ret", "dport",
		"count", "bytes", "allocs", "misses", "hits", "dirties", "inode", "ino", "inum",
		"major", "minor", "cpu", "node", "off_kb":
		return columnInt
	case "lat", "lat(ms)", "age(s)", "ratio", "pct", "percent", "avg", "avg_lat_ms":
		return columnFloat
	default:
		return columnString
	}
}
