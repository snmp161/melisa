# Chapter 15: Orchestrator

## Overview

The orchestrator (`internal/orchestrator/orchestrator.go`) is the brain of melisa. It runs all collectors in parallel, handles signals, manages timeouts, and assembles the final report.

## Source Files: orchestrator/ (3 files)

| File | Lines | Purpose |
|------|-------|---------|
| `orchestrator.go` | ~136 | Main execution loop |
| `profiles.go` | ~106 | Quick/standard/deep profile definitions |

## The Run() Method

```go
func (o *Orchestrator) Run(ctx context.Context) (*model.Report, error) {
    // 1. Create cancellation context for signal handling
    ctx, cancel := context.WithCancel(ctx)
    defer cancel()

    // 2. Apply timeout from profile
    ctx, timeoutCancel := context.WithTimeout(ctx, profile.Timeout)
    defer timeoutCancel()

    // 3. Signal handler: graceful shutdown on SIGINT/SIGTERM
    go func() {
        sigCh := make(chan os.Signal, 1)
        signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
        select {
        case <-sigCh:
            cancel()  // Cancel all collectors
        case <-ctx.Done():
            // Normal completion
        }
    }()

    // 4. Run collectors in parallel
    results := o.runCollectors(ctx, cfg)

    // 5. Assemble report
    report := &model.Report{
        Metadata:   metadata,
        System:     systemInfo,
        Categories: results,
    }

    // 6. Phase 4: Analysis
    report.Summary.Resources = model.ComputeUSEMetrics(report)
    report.Summary.Anomalies = model.DetectAnomalies(report, model.DefaultThresholds())
    report.Summary.HealthScore = model.ComputeHealthScore(report.Summary.Resources, report.Summary.Anomalies)
    report.Summary.Recommendations = model.GenerateRecommendations(report)

    return report, nil
}
```

### Signal Handling Design

The signal handler goroutine is started **after** `context.WithTimeout()` to ensure it uses the final context. This prevents a race condition where the signal handler might reference a context that's subsequently wrapped.

### Parallel Collector Execution

```go
func (o *Orchestrator) runCollectorsParallel(ctx context.Context, collectors []collector.Collector) map[string][]*model.Result {
    var wg sync.WaitGroup
    var mu sync.Mutex
    results := make(map[string][]*model.Result)

    for _, c := range collectors {
        wg.Add(1)
        go func(c collector.Collector) {
            defer wg.Done()
            // A panic is recovered and recorded like an error.
            result, err := c.Collect(ctx, o.config)
            if err != nil {
                // Keep the collector in the report: errors set, data null.
                result = &model.Result{Collector: c.Name(), Category: c.Category(), Errors: []string{err.Error()}}
            }
            mu.Lock()
            results[c.Category()] = append(results[c.Category()], result)
            mu.Unlock()
        }(c)
    }
    wg.Wait()
    return results
}
```

**Key concurrency pattern**: Each collector runs in its own goroutine. Results are protected by a mutex when appending to the shared map. The `WaitGroup` ensures all collectors complete before proceeding to analysis.

### Collector Failures

A failed collector stays in the report. When `Collect` returns an error or panics, the orchestrator records a result with the message in `errors` and `data: null`. USE metrics, anomaly rules, and recommendations skip results without data, so missing data never reads as a measured zero and causes no health-score deduction.

Tier 1 collectors return an error when their primary source cannot be read or holds no usable data:

| Collector | Primary source | Error when |
|---|---|---|
| `cpu_utilization` | `/proc/stat` | the file is unreadable; the aggregate `cpu` line is missing, truncated, or malformed; or the counters do not advance between samples |
| `memory_info` | `/proc/meminfo` | the file is unreadable or has no valid `MemTotal` |
| `disk_stats` | `/proc/diskstats` | the file is unreadable |
| `network_stats` | `/proc/net/dev` | the file is unreadable or lists no valid interface |
| `process_info` | `/proc/<pid>/stat` | `/proc` cannot be listed or holds no readable process |
| `container_info` | the cgroup given with `--cgroup` | the cgroup does not exist in the hierarchies the metrics are read from |

A collector can also return data together with `errors` when only part of it is unavailable: `process_info` reports that `mem_pct` was not computed without `MemTotal`, and `gpu_pcie` reports an `nvidia-smi` that is installed but fails. Optional procfs/sysfs sources, including scheduler sysctls, conntrack counters, and PSI files, report `not_present`, `permission_denied`, or `malformed` with the source path. Unavailable PSI is marked as not measured internally and is skipped by anomaly evaluators; a successfully read PSI zero remains a measured zero.

BCC collectors require `CAP_SYS_ADMIN`, or both `CAP_BPF` and `CAP_PERFMON`; native eBPF uses the same privilege check. Without them, availability is Tier 0 and the collector is skipped with a reason. A BCC tool that exits non-zero keeps any usable partial output and records a bounded one-line `errors` summary classified as an argument, permission, BPF compile/load, Python, or other failure. Executor output truncation sets `truncated` and adds a warning. A stop at the collection deadline is normal and preserves partial output; malformed histogram output is an error, whereas a header or preamble without buckets means no activity.

The CLI and MCP use the same `orchestrator.Collect(ctx, Options)` entry point. It resolves and validates profile, focus, and duration, applies filters and collection limits, selects built-in or injected collectors, runs the two-phase collection, and optionally attaches the AI prompt. Adapters only translate their input into `Options` and serialize the returned report.

`metadata.observer_overhead.child_pids` includes BCC children immediately after process start and keeps them through Phase 2. CPU user/system and voluntary/involuntary context switches are process-wide deltas from `getrusage(RUSAGE_SELF)` and `getrusage(RUSAGE_CHILDREN)`, so they remain available after child exit. Memory combines current self RSS, computed with `os.Getpagesize()`, and peak child RSS from `Maxrss`. Disk read/write byte deltas cover melisa itself. The PID registry is cleared after the overhead snapshot.

## Collection Profiles

| Profile | Interval | Tool selection |
|---|---:|---|
| `quick` | 10s | Selected Tier 1 plus biolatency, tcpretrans, opensnoop, and oomkill |
| `standard` | 30s | All registered tools except 11 expensive tracers |
| `deep` | 60s | All 67 registered tools, including expensive tracers |

The effective duration is the positive CLI/MCP override or, when it is absent, the profile duration. It configures collector deadlines, `metadata.duration`, and the overall timeout (the duration plus a 30-second grace period). Unknown profiles and focus areas are errors; focus accepts comma-separated category names, `stacks`/`stacktrace`, or `all`. Focus-specific duration maps are not used.

### Host safeguards

Phase 2 startup is limited to two concurrent tools by default (`--max-parallel`, maximum 32). Expensive tools are skipped with a recorded reason when `MemAvailable` is below 1 GiB, load average exceeds twice the CPU count, or CPU PSI some10 exceeds 20%. `--allow-expensive` includes them and overrides preflight. Children receive lower CPU and best-effort I/O priority and `oom_score_adj=500`; host sysctls and workload settings are not changed.

`--time-budget` sets an exact total deadline, while tool startup has a 30-second grace period bounded by the overall context. An abstract Unix socket named `@melisa-collection` prevents simultaneous collections. Abstract sockets are scoped to the network namespace, so containers or other namespaces have independent locks.

`melisa collect --dry-run` renders the same plan as text or JSON: selected and skipped collectors, exact argv, cost class, availability reason, expected duration, and time budget. Preview uses the shared configuration path but does not start processes or load BPF programs.

## Execution Phases

```
Phase 1: Initialize     → Create collectors, apply profile
Phase 2: Collect         → Run all collectors in parallel
Phase 3: Assemble        → Categorize results into report structure
Phase 4: Analyze         → USE metrics, anomalies, health score, recommendations
Phase 5: Output          → JSON file or stdout
```

---

*Next: [Chapter 16 — Output Formats](16-output-formats.md)*
