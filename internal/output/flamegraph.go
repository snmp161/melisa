package output

import (
	"cmp"
	"fmt"
	"html"
	"math"
	"os"
	"slices"
	"strings"

	"github.com/snmp161/melisa/internal/report"
)

// WriteFlameGraph writes all positive-count stack traces in a saved report as SVG.
func WriteFlameGraph(reportData *report.Report, path string) error {
	if reportData == nil {
		return fmt.Errorf("report is nil")
	}
	var stacks []report.StackTrace
	for _, results := range reportData.Categories {
		for _, result := range results {
			stacks = append(stacks, result.Stacks...)
		}
	}
	svg := GenerateFlameGraphSVG(stacks, "Melisa stack traces")
	if svg == "" {
		return fmt.Errorf("report contains no positive-count stack traces")
	}
	// #nosec G304,G703 -- path is the explicit CLI output destination.
	if err := os.WriteFile(path, []byte(svg), 0o600); err != nil {
		return fmt.Errorf("write flame graph: %w", err)
	}
	return nil
}

// GenerateFlameGraphSVG renders folded stacks as an SVG flame graph.
func GenerateFlameGraphSVG(stacks []report.StackTrace, title string) string {
	stacks, totalSamples := validStacks(stacks)
	if totalSamples == 0 {
		return ""
	}

	const (
		width       = 1200
		height      = 400
		frameHeight = 16
		fontSize    = 12
	)
	var svg strings.Builder
	fmt.Fprintf(&svg, `<?xml version="1.0" standalone="no"?>
<!DOCTYPE svg PUBLIC "-//W3C//DTD SVG 1.1//EN" "http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd">
<svg version="1.1" width="%d" height="%d" xmlns="http://www.w3.org/2000/svg">
<style>
  .func { font-family: monospace; font-size: %dpx; }
  rect:hover { stroke: black; stroke-width: 1; }
</style>
<text x="10" y="20" class="func" style="font-size:14px; font-weight:bold">%s — %d samples</text>
`, width, height, fontSize, html.EscapeString(title), totalSamples)

	type frame struct {
		name   string
		depth  int
		xStart float64
		xWidth float64
	}
	var frames []frame
	x := 0.0
	for _, stack := range stacks {
		functions := strings.Split(stack.Stack, ";")
		stackWidth := float64(stack.Count) / float64(totalSamples) * float64(width-20)
		for depth, name := range functions {
			frames = append(frames, frame{name: name, depth: depth, xStart: x + 10, xWidth: stackWidth})
		}
		x += stackWidth
	}

	colors := []string{
		"#ff6633", "#ff8855", "#ffaa77", "#ffcc99",
		"#ff5533", "#ff7744", "#ff9966", "#ffbb88",
		"#e85533", "#e87744", "#e89966", "#eebb88",
	}
	for _, frame := range frames {
		if frame.xWidth < 1 {
			continue
		}
		y := float64(height-30) - float64(frame.depth*frameHeight)
		if y < 30 {
			continue
		}
		label := truncateFlameGraphLabel(frame.name, int(frame.xWidth/7))
		color := colors[frame.depth%len(colors)]
		fmt.Fprintf(&svg, `<rect x="%.1f" y="%.1f" width="%.1f" height="%d" fill="%s" rx="1"/>`,
			frame.xStart, y, frame.xWidth, frameHeight-1, color)
		if label != "" {
			fmt.Fprintf(&svg, `<text x="%.1f" y="%.1f" class="func">%s</text>`,
				frame.xStart+2, y+float64(frameHeight-3), html.EscapeString(label))
		}
		svg.WriteString("\n")
	}
	svg.WriteString("</svg>\n")
	return svg.String()
}

func validStacks(stacks []report.StackTrace) ([]report.StackTrace, int64) {
	valid := make([]report.StackTrace, 0, len(stacks))
	var total int64
	for _, stack := range stacks {
		if stack.Count <= 0 || strings.TrimSpace(stack.Stack) == "" || total > math.MaxInt64-int64(stack.Count) {
			continue
		}
		total += int64(stack.Count)
		valid = append(valid, stack)
	}
	slices.SortFunc(valid, func(a, b report.StackTrace) int {
		return cmp.Or(cmp.Compare(a.Stack, b.Stack), cmp.Compare(a.Type, b.Type), cmp.Compare(a.Count, b.Count))
	})
	return valid, total
}

func truncateFlameGraphLabel(label string, maxChars int) string {
	runes := []rune(label)
	if len(runes) <= maxChars {
		return label
	}
	if maxChars <= 3 {
		return ""
	}
	return string(runes[:maxChars-2]) + ".."
}
