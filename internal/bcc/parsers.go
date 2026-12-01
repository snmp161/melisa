package bcc

import (
	"cmp"
	"errors"
	"fmt"
	"github.com/snmp161/melisa/internal/report"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Pre-compiled regexes for hot-path parsers (avoid re-compilation per call).
var (
	// ansiEscapeRe matches ANSI terminal escape sequences (e.g. color codes).
	ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;]*[mGKHF]`)
	// bucketRe matches BCC histogram bucket lines: "  0 -> 1  : 10  |**|"
	bucketRe = regexp.MustCompile(`^\s*(\d+)\s*->\s*(\d+)\s*:\s*(\d+)`)
	// diskSectionRe matches per-disk section headers: "disk = 'nvme0n1'"
	diskSectionRe = regexp.MustCompile(`(?i)disk\s*=\s*'?(\w+)'?`)
)

// stripANSI removes ANSI terminal escape sequences from s.
func stripANSI(s string) string {
	return ansiEscapeRe.ReplaceAllString(s, "")
}

// isPreambleLine returns true for BCC tool status lines that appear before the
// actual data (e.g. "Tracing block device I/O... Hit Ctrl-C to end.").
func isPreambleLine(line string) bool {
	return strings.HasPrefix(line, "Tracing") || strings.HasPrefix(line, "Attaching")
}

// --- Histogram Parser ---

// ParseHistogram parses BCC-style power-of-2 histogram output.
// Format:
//
//	usecs     : count   distribution
//	  0 -> 1  : 10     |**                            |
//	  2 -> 3  : 50     |***********                   |
//
// Returns a Histogram with ordered buckets and computed percentiles.
// ANSI escape codes in raw are stripped before parsing.
func ParseHistogram(raw string, name, unit string) (*report.Histogram, error) {
	raw = stripANSI(raw)
	lines := strings.Split(raw, "\n")
	buckets := make([]report.HistBucket, 0, 32) // typical histogram has 10-30 buckets

	for _, line := range lines {
		matches := bucketRe.FindStringSubmatch(line)
		if matches == nil {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || isPreambleLine(trimmed) {
				continue
			}
			lower := strings.ToLower(trimmed)
			if (strings.HasPrefix(lower, "disk =") || strings.HasPrefix(lower, "hardirq =") || strings.HasPrefix(lower, "softirq =")) ||
				(strings.Contains(lower, "count") && strings.Contains(lower, "distribution")) {
				continue
			}
			return nil, fmt.Errorf("%w: %.200q", ErrMalformedHistogram, trimmed)
		}
		low, err := strconv.ParseInt(matches[1], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid lower bound: %w", ErrMalformedHistogram, err)
		}
		high, err := strconv.ParseInt(matches[2], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid upper bound: %w", ErrMalformedHistogram, err)
		}
		count, err := strconv.ParseInt(matches[3], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid bucket count: %w", ErrMalformedHistogram, err)
		}
		buckets = append(buckets, report.HistBucket{Low: low, High: high, Count: count})
	}

	if len(buckets) == 0 {
		return nil, classifyEmptyHistogram(raw)
	}

	// Compute statistics
	hist := &report.Histogram{
		Name:    name,
		Unit:    unit,
		Buckets: buckets,
	}
	computeHistStats(hist)
	return hist, nil
}

// ErrNoHistogramData is returned when no histogram buckets are found in output.
// This is normal for tools that had no events during the collection period.
var ErrNoHistogramData = fmt.Errorf("no histogram buckets found")

// ErrMalformedHistogram marks non-empty output that does not look like a histogram.
var ErrMalformedHistogram = fmt.Errorf("malformed histogram output")

func classifyEmptyHistogram(raw string) error {
	for line := range strings.SplitSeq(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || isPreambleLine(trimmed) {
			continue
		}
		lower := strings.ToLower(trimmed)
		if strings.Contains(lower, "count") && strings.Contains(lower, "distribution") {
			continue
		}
		if strings.HasPrefix(lower, "disk =") || strings.HasPrefix(lower, "hardirq =") || strings.HasPrefix(lower, "softirq =") {
			continue
		}
		return fmt.Errorf("%w: %.200q", ErrMalformedHistogram, trimmed)
	}
	return ErrNoHistogramData
}

// ParseHistogramResult wraps ParseHistogram and returns an empty Result
// instead of an error when no histogram data is found.
func ParseHistogramResult(raw, collector string, category report.Category, histName, unit string) (*report.Result, error) {
	hist, err := ParseHistogram(raw, histName, unit)
	if err != nil {
		if errors.Is(err, ErrNoHistogramData) {
			return &report.Result{Collector: collector, Category: category, Tier: 2}, nil
		}
		return nil, err
	}
	return &report.Result{Collector: collector, Category: category, Tier: 2, Histograms: []report.Histogram{*hist}}, nil
}

// ParsePerDiskHistogram parses biolatency -D style output with per-disk sections.
func ParsePerDiskHistogram(raw string, unit string) ([]report.Histogram, error) {
	// Split into per-disk sections
	// Format: "disk = 'nvme0n1'" followed by histogram lines
	sections := splitDiskSections(raw)
	var histograms []report.Histogram

	for diskName, section := range sections {
		h, err := ParseHistogram(section, "block_io_latency_"+diskName, unit)
		if err != nil {
			if errors.Is(err, ErrNoHistogramData) {
				continue
			}
			return nil, err
		}
		histograms = append(histograms, *h)
	}

	if len(histograms) == 0 {
		// Try parsing as single histogram
		h, err := ParseHistogram(raw, "block_io_latency", unit)
		if err != nil {
			return nil, err
		}
		histograms = append(histograms, *h)
	}
	return histograms, nil
}

func splitDiskSections(raw string) map[string]string {
	sections := make(map[string]string)
	lines := strings.Split(raw, "\n")
	currentDisk := ""
	currentLines := make([]string, 0, 64)

	for _, line := range lines {
		matches := diskSectionRe.FindStringSubmatch(line)
		if matches != nil {
			if currentDisk != "" && len(currentLines) > 0 {
				sections[currentDisk] = strings.Join(currentLines, "\n")
			}
			currentDisk = matches[1]
			currentLines = currentLines[:0] // reuse backing array
		} else if currentDisk != "" {
			currentLines = append(currentLines, line)
		}
	}
	if currentDisk != "" && len(currentLines) > 0 {
		sections[currentDisk] = strings.Join(currentLines, "\n")
	}
	return sections
}

func computeHistStats(h *report.Histogram) {
	var totalCount int64
	var weightedSum float64

	for _, b := range h.Buckets {
		totalCount += b.Count
		mid := float64(b.Low+b.High) / 2.0
		weightedSum += mid * float64(b.Count)
	}

	h.TotalCount = totalCount
	if totalCount > 0 {
		h.Mean = weightedSum / float64(totalCount)
	}

	// Compute percentiles
	h.P50 = computePercentile(h.Buckets, totalCount, 0.50)
	h.P90 = computePercentile(h.Buckets, totalCount, 0.90)
	h.P99 = computePercentile(h.Buckets, totalCount, 0.99)
	h.P999 = computePercentile(h.Buckets, totalCount, 0.999)

	if len(h.Buckets) > 0 {
		h.Max = float64(h.Buckets[len(h.Buckets)-1].High)
	}
}

func computePercentile(buckets []report.HistBucket, totalCount int64, pct float64) float64 {
	target := int64(math.Ceil(float64(totalCount) * pct))
	var cumulative int64

	for _, b := range buckets {
		cumulative += b.Count
		if cumulative >= target {
			// Linear interpolation within bucket
			mid := float64(b.Low+b.High) / 2.0
			return mid
		}
	}
	if len(buckets) > 0 {
		return float64(buckets[len(buckets)-1].High)
	}
	return 0
}

// --- Folded Stack Parser ---

// ParseFoldedStacks parses folded stack trace output (e.g., from profile -f).
// Format: "func1;func2;func3 count"
func ParseFoldedStacks(raw string, stackType string) ([]report.StackTrace, error) {
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	stacks := make([]report.StackTrace, 0, len(lines))

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// Find last space -- everything before is the stack, after is the count
		lastSpace := strings.LastIndex(line, " ")
		if lastSpace < 0 {
			continue
		}

		stack := line[:lastSpace]
		countStr := line[lastSpace+1:]
		count, err := strconv.Atoi(countStr)
		if err != nil {
			continue
		}

		stacks = append(stacks, report.StackTrace{
			Stack: stack,
			Count: count,
			Type:  stackType,
		})
	}

	// Sort by count descending
	slices.SortFunc(stacks, func(a, b report.StackTrace) int { return cmp.Compare(b.Count, a.Count) })

	return stacks, nil
}

// --- Specific Tool Parsers ---

const biolatencyTool = "biolatency"

// ParseRunqlat parses runqlat histogram output.
func ParseRunqlat(raw string) (*report.Result, error) {
	return ParseHistogramResult(raw, "runqlat", categoryCPU, "run_queue_latency", "us")
}

// ParseBiolatency parses biolatency output (possibly per-disk with -D flag).
func ParseBiolatency(raw string) (*report.Result, error) {
	hists, err := ParsePerDiskHistogram(raw, "us")
	if err != nil {
		if errors.Is(err, ErrNoHistogramData) {
			return &report.Result{Collector: biolatencyTool, Category: categoryDisk, Tier: 2}, nil
		}
		return nil, err
	}
	return &report.Result{
		Collector:  biolatencyTool,
		Category:   categoryDisk,
		Tier:       2,
		Histograms: hists,
	}, nil
}

// ParseTcpconnlat parses tcpconnlat tabular event output.
func ParseTcpconnlat(raw string, maxEvents int) (*report.Result, error) {
	events, truncated, err := ParseTabularEventsForTool(toolTCPConnlat, raw, maxEvents)
	if err != nil {
		return nil, err
	}
	return &report.Result{
		Collector: toolTCPConnlat,
		Category:  categoryNetwork,
		Tier:      2,
		Events:    events,
		Truncated: truncated,
	}, nil
}

// ParseTcpretrans parses tcpretrans tabular event output.
func ParseTcpretrans(raw string, maxEvents int) (*report.Result, error) {
	events, truncated, err := ParseTabularEventsForTool(toolTCPRetrans, raw, maxEvents)
	if err != nil {
		return nil, err
	}
	return &report.Result{
		Collector: toolTCPRetrans,
		Category:  categoryNetwork,
		Tier:      2,
		Events:    events,
		Truncated: truncated,
	}, nil
}

// ParseTcprtt parses tcprtt histogram output.
func ParseTcprtt(raw string) (*report.Result, error) {
	return ParseHistogramResult(raw, "tcprtt", categoryNetwork, "tcp_rtt", "us")
}

// ParseGethostlatency parses gethostlatency tabular output.
func ParseGethostlatency(raw string, maxEvents int) (*report.Result, error) {
	events, truncated, err := ParseTabularEventsForTool(toolGethostlatency, raw, maxEvents)
	if err != nil {
		return nil, err
	}
	return &report.Result{
		Collector: toolGethostlatency,
		Category:  categoryNetwork,
		Tier:      2,
		Events:    events,
		Truncated: truncated,
	}, nil
}

// ParseBiosnoop parses biosnoop tabular event output.
func ParseBiosnoop(raw string, maxEvents int) (*report.Result, error) {
	events, truncated, err := ParseTabularEventsForTool(toolBiosnoop, raw, maxEvents)
	if err != nil {
		return nil, err
	}
	return &report.Result{
		Collector: toolBiosnoop,
		Category:  categoryDisk,
		Tier:      2,
		Events:    events,
		Truncated: truncated,
	}, nil
}

// ParseTcpdrop parses tcpdrop output (events + kernel stacks).
func ParseTcpdrop(raw string, maxEvents int) (*report.Result, error) {
	events, truncated, err := ParseTabularEventsForTool(toolTCPDrop, raw, maxEvents)
	if err != nil {
		return nil, err
	}
	// tcpdrop also contains kernel stacks -- parse those too
	stacks, _ := extractInlineStacks(raw)
	return &report.Result{
		Collector: toolTCPDrop,
		Category:  categoryNetwork,
		Tier:      2,
		Events:    events,
		Stacks:    stacks,
		Truncated: truncated,
	}, nil
}

// extractInlineStacks pulls kernel stack traces from inline output like tcpdrop.
func extractInlineStacks(raw string) ([]report.StackTrace, error) {
	lines := strings.Split(raw, "\n")
	stacks := make([]report.StackTrace, 0, 16)
	currentStack := make([]string, 0, 32)

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") || // kernel address
			strings.Contains(trimmed, "+0x") { // kernel symbol+offset
			currentStack = append(currentStack, trimmed)
		} else if len(currentStack) > 0 {
			stacks = append(stacks, report.StackTrace{
				Stack: strings.Join(currentStack, ";"),
				Count: 1,
				Type:  "kernel",
			})
			currentStack = nil
		}
	}
	if len(currentStack) > 0 {
		stacks = append(stacks, report.StackTrace{
			Stack: strings.Join(currentStack, ";"),
			Count: 1,
			Type:  "kernel",
		})
	}
	return stacks, nil
}

// ParseProfileStacks parses `profile -af` folded stack output.
func ParseProfileStacks(raw string) (*report.Result, error) {
	stacks, err := ParseFoldedStacks(raw, "on-cpu")
	if err != nil {
		return nil, err
	}

	totalSamples := 0
	for _, s := range stacks {
		totalSamples += s.Count
	}

	return &report.Result{
		Collector: toolProfile,
		Category:  categoryStacktrace,
		Tier:      2,
		Stacks:    stacks,
		Data: &report.StackData{
			TotalSamples: totalSamples,
			UniqueStacks: len(stacks),
		},
	}, nil
}

// ParseOffcputime parses offcputime -fK folded stack output.
func ParseOffcputime(raw string) (*report.Result, error) {
	stacks, err := ParseFoldedStacks(raw, "off-cpu")
	if err != nil {
		return nil, err
	}

	var totalUs int64
	for _, s := range stacks {
		totalUs += int64(s.Count)
	}

	return &report.Result{
		Collector: toolOffCPUTime,
		Category:  categoryStacktrace,
		Tier:      2,
		Stacks:    stacks,
		Data: &report.StackData{
			TotalSamples: len(stacks),
			UniqueStacks: len(stacks),
			TotalUs:      totalUs,
		},
	}, nil
}

// ParseCachestat parses cachestat periodic output.
func ParseCachestat(raw string, maxEvents int) (*report.Result, error) {
	events, _, err := ParseTabularEventsForTool(toolCachestat, raw, maxEvents)
	if err != nil {
		return nil, err
	}
	return &report.Result{
		Collector: toolCachestat,
		Category:  categoryMemory,
		Tier:      2,
		Events:    events,
	}, nil
}

// ParseExecsnoop parses execsnoop tabular output.
func ParseExecsnoop(raw string, maxEvents int) (*report.Result, error) {
	events, truncated, err := ParseTabularEventsForTool(toolExecsnoop, raw, maxEvents)
	if err != nil {
		return nil, err
	}
	return &report.Result{
		Collector: toolExecsnoop,
		Category:  categoryProcess,
		Tier:      2,
		Events:    events,
		Truncated: truncated,
	}, nil
}
