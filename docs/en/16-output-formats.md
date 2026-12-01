# Chapter 16: Output Formats

## Overview

melisa produces structured JSON, bounded text summaries, SVG flame graphs, and AI prompts. The output package (`internal/output/`) handles formatting and writing.

## Source Files: output/ (5 files)

| File | Lines | Purpose |
|------|-------|---------|
| `json.go` | ~106 | JSON serialization to file or stdout |
| `flamegraph.go` | ~106 | SVG flame graph from folded stacks |
| `ai_prompt.go` | ~103 | AI/LLM analysis prompt (see Chapter 13) |
| `progress.go` | ~53 | Collection progress display |
| `summary.go` | ~220 | Bounded human-readable report summaries |
| `color.go` | ~20 | Terminal and `NO_COLOR` handling |

## Text summaries

`melisa collect --format text` prints a human-readable summary while JSON remains the default. `melisa show <report.json>` renders a saved report as text; `--format json` writes the typed JSON document instead. Both commands accept `-o` for a file.

The summary includes host context, resource health, anomalies, collector issues, top processes, recommendations, and suggested next commands. Lines are capped at 100 columns. ANSI colors are used only on a terminal and are disabled for files, pipes, and whenever `NO_COLOR` is set. Golden tests cover healthy, degraded, and partial reports.

## Exit statuses

The default exit status remains 0 for anomalies and partial reports. `--fail-on=warning` or `--fail-on=critical` enables status reporting; the report is written before returning it. Warning returns 1, critical 2, partial reports or an unmet critical threshold 3, and collection errors 4. `--nagios` uses 0/1/2/3 for healthy/warning/critical/unknown, including collection errors. Ordinary CLI and output errors return 1.

## JSON Output

### WriteJSON()

```go
func WriteJSON(report *model.Report, path string) error {
    data, err := json.MarshalIndent(report, "", "  ")

    if path == "" || path == "-" {
        os.Stdout.Write(data)
    } else {
        // Atomic write: write to temp file, then rename
        tmpFile := path + ".tmp"
        os.WriteFile(tmpFile, data, 0644)
        os.Rename(tmpFile, path)
    }
}
```

**Atomic write pattern**: Writing to a temporary file and renaming prevents partial writes if melisa is killed mid-write. `os.Rename` is atomic on the same filesystem.

### JSON Schema

The public report format is versioned as `1.1.0`. Its canonical machine-readable definition uses JSON Schema Draft 2020-12:

- [Report JSON Schema 1.1.0](../schema/report-1.1.0.schema.json)
- [Sanitized example report](../../testdata/report_1.1.0.json)

The schema describes required fields, optional `omitempty` fields, nested collector data, and summary objects. `Result.data` contains one of the documented typed payloads or `null`; BCC results commonly use `null` because their measurements are stored in `histograms`, `events`, or `stacks`. A collector that failed also has `data: null`, with the reason in `errors` (see Chapter 15, *Collector Failures*). Fields such as `metadata.focus_areas`, `metadata.capabilities`, and `summary.anomalies` can also be `null` when their Go slices are nil.

Ordinary unprivileged tests compile the schema and validate both the captured example and output written by `WriteJSON`. Collection itself does not perform runtime schema validation, so schema validation remains optional for consumers and does not change partial-report behavior.

## Flame Graph Generator

### WriteFlameGraph()

```bash
melisa show /tmp/report.json --flamegraph /tmp/stacks.svg
```

The command writes an SVG containing all positive-count stack traces in the saved report, in addition to its normal text or JSON output. It returns an error if no such stacks are available. FlameGraph output must be a file path, not stdout. The JSON `flamegraph_svg` field remains part of schema 1.1.0 and is not populated by this optional file export.

Flame graphs visualize CPU profiling data:

```
┌──────────────────────────────────────────────────────────┐
│ root                                                      │
├──────────┬───────────────────────────┬───────────────────┤
│ goroutine│ goroutine 2               │ goroutine 3       │
│ 1        │                           │                   │
│          ├───────────┬───────────────┤                   │
│          │handleReq  │other          │                   │
│          ├─────┬─────┤               │                   │
│          │json │ db  │               │                   │
│          │     │Query│               │                   │
└── ── ── ─┴─────┴─────┴── ── ── ── ──┴── ── ── ── ── ──┘
Width = proportion of CPU time
```

- Wide bars = hot functions consuming lots of CPU
- Vertical stacking = call chain
- Read bottom-to-top: caller → callee

## Progress Reporter

```go
type ProgressReporter struct {
    quiet bool
}

func (p *ProgressReporter) Start(name string) {
    if !p.quiet {
        fmt.Fprintf(os.Stderr, "  %-30s ", name)
    }
}

func (p *ProgressReporter) Done(duration time.Duration) {
    if !p.quiet {
        fmt.Fprintf(os.Stderr, "✓ %s\n", duration.Round(time.Millisecond))
    }
}
```

Output during collection:
```
melisa v0.2.0 — collecting with standard profile (30s)
  cpu_utilization               ✓ 1.003s
  memory_info                   ✓ 12ms
  disk_io                       ✓ 1.001s
  network_stats                 ✓ 45ms
  process_top                   ✓ 1.005s
  container_info                ✓ 3ms
  system_info                   ✓ 218ms
```

---

*Next: [Chapter 17 — Appendix](17-appendix.md)*
