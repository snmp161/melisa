# melisa

![melisa terminal demo](docs/images/melisa_quick_profile.gif)

melisa is a point-in-time Linux performance diagnostic tool. It collects data through 8 procfs/sysfs collectors, a registry of 67 BCC tools, and one native eBPF collector, then produces a JSON report with raw measurements, threshold-based anomalies, a heuristic health score, and suggested tuning actions. It works as a standalone CLI or as an MCP server for interactive analysis.

[![Go 1.27+](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go)](https://go.dev)
[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)
[![BCC Coverage](https://img.shields.io/badge/BCC_tools-67%2F80-green)](https://github.com/iovisor/bcc)
[![Schema](https://img.shields.io/badge/schema-v1.1.0-blue)](docs/schema/report-1.1.0.schema.json)

```bash
sudo melisa collect --profile quick -o report.json
```

The command writes a JSON report to `report.json` (`-o -` selects stdout). Total runtime depends on the selected profile, host, and available collection tools.

---

## Key Features

| Feature | What it does |
|---------|-------------|
| **Health Score** | Heuristic 0–100 summary derived from USE metrics and detected anomalies |
| **37 Anomaly Rules** | Static thresholds over current values and, where applicable, two-point rate measurements |
| **Recommendations** | Suggested tuning commands with evidence, tagged as "fix" or "optimization"; review before applying |
| **67 BCC Tool Specifications** | Histogram, event, and stack-trace parsers; actual availability depends on the host |
| **GPU/PCIe Topology** | NVIDIA GPU metrics, PCI→NUMA mapping, and cross-NUMA GPU-NIC pair detection |
| **Page Reclaim Tracking** | Direct reclaim rates, compaction stalls, and THP split counters |
| **NUMA Analysis** | Per-node miss ratio, distance matrix, and CPU mapping |
| **Network Data** | Conntrack, softnet, IRQ distribution, accept queues, and TCP/UDP sysctls |
| **MCP Server** | MCP access over stdio for interactive diagnostics |
| **Before/After Diff** | Comparison of health scores, USE metrics, anomalies, and histograms |
| **Observer Effect Mitigation** | Tier 1 baselines run before BCC/eBPF tools; PID exclusion and overhead measurement |
| **Documentation** | 22 chapters in English and Russian covering Linux performance and melisa internals |

---

## Quick Start

[GitHub Releases](https://github.com/snmp161/melisa/releases) provides standalone Linux binaries (`melisa-linux-amd64` and `melisa-linux-arm64`) and DEB/RPM packages. DEB packages target Debian and Ubuntu; RPM packages target AlmaLinux, Rocky Linux, and RHEL. Packages install the binary as `/usr/bin/melisa`.

```bash
# Build (requires Go 1.27+, cross-compile from macOS/Linux)
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o melisa ./cmd/melisa/

# Deploy and run
scp melisa root@server:/usr/local/bin/
ssh root@server "melisa collect --profile quick -o /tmp/report.json"

# Install BCC tools (first time only)
ssh root@server "melisa install"
```

The CLI does not require a configuration file. Tier 2 tools are optional and can be installed with `melisa install`.

### Human-readable summaries

JSON remains the default output format. For an incident summary on screen, use text output or render an existing report:

```bash
melisa collect --profile quick --format text
melisa show /tmp/report.json
melisa show /tmp/report.json --format json
melisa show /tmp/report.json --flamegraph /tmp/stacks.svg
```

`--flamegraph` additionally writes an SVG when the saved report contains positive-count stack traces; the usual text or JSON output is unchanged.

```text
Host prod-01 | kernel 6.8.0 | 8 CPUs | 32 GB | host
Profile quick | duration 10s | schema 1.1.0 | health 95/100
Resources:
  cpu               ok       util= 40.0% sat=  0.0% errors=0
  memory            ok       util= 50.0% sat=  0.0% errors=0
Anomalies (0):
Collector issues:
  none
Next commands:
  melisa collect --profile standard -o followup.json
```

Lines are limited to 100 columns. Color is used only on a terminal, never for files or when `NO_COLOR` is set.

### Exit codes for automation

Anomalies and partial reports do not change the default successful exit status. Opt in with `--fail-on=warning` or `--fail-on=critical`; the report is written before the status is returned.

| Condition | Default codes | `--nagios` |
|---|---:|---:|
| Healthy / threshold not met | 0 | 0 |
| Warning (`--fail-on=warning`) | 1 | 1 |
| Critical anomaly | 2 | 2 |
| Partial report or unmet critical threshold | 3 | 3 |
| Collection error (`--fail-on` set) | 4 | 3 |

Example: `melisa collect --profile quick --fail-on=critical -o report.json`.

---

## MCP Server

melisa includes a built-in [Model Context Protocol](https://modelcontextprotocol.io/) server. AI agents connect over stdio and interactively diagnose system performance.

**Claude Desktop / Cursor config** (`claude_desktop_config.json`):

```json
{
  "mcpServers": {
    "melisa": {
      "command": "ssh",
      "args": ["root@your-server", "/usr/local/bin/melisa", "mcp"]
    }
  }
}
```

### MCP Tools

| Tool | What it does |
|------|-------------|
| `get_health` | Explicit Tier 1 collection with health score, anomalies, real load average, and CPU saturation |
| `collect_metrics` | Summary-first collection; optional `focus`, `duration`, `pid`, `detail`, and `max_events` |
| `explain_anomaly` | Possible causes and suggested actions for an anomaly ID |
| `list_anomalies` | Explanation IDs for 37 active rules and 3 legacy IDs, with an explicit `legacy` flag |

### Typical AI Workflow

```
Agent                              melisa
  │                                   │
  ├── get_health ──────────────────►  │  "score: 68, cpu_utilization CRITICAL"
  │                                   │
  ├── explain_anomaly ─────────────►  │  "Possible causes, what to check, suggested actions..."
  │   anomaly_id: cpu_utilization     │
  │                                   │
  ├── collect_metrics ─────────────►  │  Summary: health, anomalies, recommendations,
  │   detail: full                    │  collector errors; full JSON only on request
  │                                   │
  └── (agent analyzes & recommends)   │
```

---

## How It Works

Three collection tiers with availability-based fallback:

```
Tier 1: 8 collectors (/proc, /sys, ss, ethtool, nvidia-smi, dmesg)
        Network diagnostics, page reclaim & THP tracking,
        NUMA topology analysis, GPU/PCIe cross-NUMA detection.
        Core procfs/sysfs reads usually need no root. External utilities,
        process data, logs, and some metrics depend on permissions.

Tier 2: 67 BCC tools — runqlat, biolatency, tcpconnlat, etc.
        Root + bcc-tools required. `melisa install` handles setup.

Tier 3: Native eBPF (cilium/ebpf) — tcpretrans kprobe
        Root + kernel ≥ 5.8 + BTF. Does not require BCC for this collector.
        Committed bpf2go bindings and amd64/arm64 objects are embedded in normal builds and go install.
        Regenerate with `make generate` (non-privileged Docker, pinned clang/LLVM and per-arch vmlinux.h).
```

Collection runs in **two phases** to reduce observer effect on Tier 1 baselines:
1. **Phase 1** — Tier 1 collectors capture baselines before BCC/eBPF startup
2. **Phase 2** — available BCC/eBPF tools run in parallel; their own activity can still affect the system

`metadata.observer_overhead.child_pids` retains BCC PIDs through Phase 2 for self-event filtering. CPU and context switches are process-wide deltas from `getrusage` for melisa and reaped children; memory combines current self RSS (using the host page size) with peak child RSS. Disk I/O fields cover melisa itself.

### Report Structure

| Section | Content |
|---------|---------|
| `summary.health_score` | Heuristic weighted 0-100 score (CPU 1.5x, Memory 1.5x, Disk 1.0x, Network 1.0x) |
| `summary.anomalies[]` | Threshold hits with severity, metric, value, threshold |
| `summary.resources` | USE metrics per resource (utilization, saturation, errors). Saturation is a percentage/rate: disk average queue relative to queue capacity, network drop/overflow/retransmit rates, and container throttling during the window |
| `summary.recommendations[]` | Suggested commands with `type` (fix/optimization) and evidence; review before applying |
| `categories.*` | Raw data: histograms, events, stack traces per subsystem |
| `ai_context.prompt` | Dynamic prompt with system context and 27 anti-patterns |

---

## Collection Profiles

| Profile | Target collection interval | What runs | Purpose |
|---------|---------------------------|-----------|---------|
| **quick** | 10s | Selected Tier 1 collectors + biolatency, tcpretrans, opensnoop, oomkill | Short health snapshot |
| **standard** | 30s | Tier 1 and registered BCC tools except 11 expensive tracers | Broader diagnostic report |
| **deep** | 60s | All 67 registered tools, including expensive tracers | Additional stack and event data |

The intervals control collection, not the total command runtime. Tool startup, external utilities, and shutdown can make a run longer. A positive `--duration` override (for example `--duration 2s`) is used for collector deadlines, the overall timeout (duration plus a 30-second grace period), and `metadata.duration`. Unknown profiles and focus areas are rejected with the valid names. Focus accepts comma-separated `cpu`, `memory`, `disk`, `network`, `process`, `container`, `stacks`/`stacktrace`, or `all`.

Host safeguards: Tier 2/3 startup is limited to 2 tools by default (`--max-parallel`, maximum 32). Expensive tracers are skipped when `MemAvailable` is below 1 GiB, load average exceeds 2×CPU count, or CPU PSI some10 exceeds 20%; the reason is recorded in `errors`. `--allow-expensive` includes them and overrides preflight. Children get lower CPU/I/O priority and `oom_score_adj=500`. `--time-budget 45s` enforces the total deadline. An abstract Unix socket rejects simultaneous collections with `another collection is running`; its scope is one network namespace.

Preview the selected tools, exact argv, cost classes, availability, skip reasons, and expected duration without starting processes or loading BPF programs:

```bash
melisa collect --profile quick --duration 2s --dry-run
melisa collect --profile deep --dry-run --format json -o plan.json
```

```bash
# Quick health check
sudo melisa collect --profile quick -o report.json

# Full analysis with AI prompt
sudo melisa collect --profile standard --ai-prompt -o report.json

# Deep dive focused on disk
sudo melisa collect --profile deep --focus disk -o report.json

# Profile a specific process
sudo melisa collect --profile standard --pid 12345 -o app.json

# Profile a container (relative or absolute v1/v2 cgroup paths are accepted)
sudo melisa collect --profile standard --cgroup /system.slice/nginx.service -o nginx.json
# Equivalent absolute v1 form: --cgroup /sys/fs/cgroup/cpu/system.slice/nginx.service

# Raise or lower the BCC/native per-collector event cap (0 = 1000, maximum 100000)
sudo melisa collect --profile standard --max-events 5000 -o app.json

# Compare before/after a change
melisa diff before.json after.json -o diff.json
melisa diff before.json after.json --json  # deterministic JSON on stdout, with host/profile/schema warnings
```

---

## Anomaly Detection — 37 Rules

Rate-based rules use two-point sampling (delta over interval) to distinguish current activity from cumulative counters. A threshold hit reports a configured condition; it does not by itself establish a root cause.

| Metric | Warning | Critical | Source |
|--------|---------|----------|--------|
| cpu_utilization | 80% | 95% | /proc/stat |
| cpu_iowait | 10% | 30% | /proc/stat |
| load_average | 2x CPUs | 4x CPUs | /proc/loadavg |
| memory_utilization | 85% | 95% | /proc/meminfo |
| swap_usage | 10% | 50% | /proc/meminfo |
| direct_reclaim_rate | 10/s | 1000/s | /proc/vmstat (rate) |
| compaction_stall_rate | 1/s | 100/s | /proc/vmstat (rate) |
| thp_split_rate | 1/s | 100/s | /proc/vmstat (rate) |
| numa_miss_ratio | 5% | 20% | /sys/devices/system/node |
| disk_utilization | 70% | 90% | /proc/diskstats |
| disk_avg_latency | 5ms | 50ms | /proc/diskstats |
| tcp_retransmits | 10/s | 50/s | /proc/net/snmp (rate) |
| conntrack_usage_pct | 70% | 90% | /proc/sys/net/netfilter |
| softnet_dropped | 1/s | 100/s | /proc/net/softnet_stat (rate) |
| listen_overflows | 1/s | 100/s | /proc/net/netstat (rate) |
| tcp_close_wait | 1 | 100 | ss |
| tcp_rcvq_drop | 1/s | 100/s | /proc/net/netstat (rate) |
| tcp_zero_window_drop | 1/s | 50/s | /proc/net/netstat (rate) |
| listen_queue_saturation | 70% | 90% | ss -tnl fill % |
| irq_imbalance | 5x | 20x | /proc/softirqs (active multi-queue CPUs with meaningful traffic) |
| cpu_throttling | 10% periods | 50% periods | cgroup cpu.stat (two-point window) |
| gpu_nic_cross_numa | 1 pair | 1 pair | sysfs PCI NUMA |
| ... and 16 more (BCC histograms, PSI, container, NIC, UDP) | | | |

---

## BCC Tools — 67 Tools

The registry contains 67 tool specifications based on Brendan Gregg's [BPF observability tools](https://www.brendangregg.com/BPF/bcc-tracing-tools.png). Installed tools, kernel compatibility, and output formats vary by host.

| Subsystem | Count | Tools |
|-----------|-------|-------|
| **CPU** | 10 | runqlat, runqlen, cpudist, hardirqs, softirqs, runqslower, cpufreq, cpuunclaimed, llcstat, funccount |
| **Disk** | 21 | biolatency, biosnoop, biotop, bitesize, ext4slower/dist, btrfsslower/dist, xfsslower/dist, nfsslower/dist, zfsslower/dist, fileslower, filelife, mountsnoop, mdflush, scsilatency, nvmelatency, vfsstat |
| **Memory** | 7 | cachestat, oomkill, drsnoop, shmsnoop, numamove, memleak, slabratetop |
| **Network** | 14 | tcpconnlat, tcpretrans, tcprtt, tcpdrop, tcpstates, tcpconnect, tcpaccept, tcplife, udpconnect, sofdsnoop, sockstat, skbdrop, tcpsynbl, gethostlatency |
| **Process** | 9 | execsnoop, opensnoop, killsnoop, threadsnoop, syncsnoop, exitsnoop, statsnoop, capable, syscount |
| **Stacks** | 6 | profile, offcputime, wakeuptime, offwaketime, biostacks, stackcount |

24 tools support `--pid` filtering for per-process analysis.

---

## Manual Usage (without AI)

```bash
# Health score
jq '.summary.health_score' report.json

# All anomalies
jq '.summary.anomalies[]' report.json

# Review suggested recommendations
jq '.summary.recommendations[] | {type, title, commands}' report.json

# Network sysctls
jq '.categories.network[0].data.sysctls' report.json

# Page reclaim pressure
jq '.categories.memory[0].data.reclaim' report.json

# NUMA miss ratio per node
jq '.categories.memory[0].data.numa_nodes[] | {node, miss_ratio, cpus}' report.json

# Top CPU processes
jq '.categories.process[0].data.top_by_cpu[:5]' report.json

# BCC histogram percentiles
jq '.categories.cpu[].histograms[]? | {name, p50, p99, max}' report.json
```

---

## Documentation — 22 Chapters (EN + RU)

Chapters covering Linux performance concepts and melisa implementation:

| Chapters | Topic |
|----------|-------|
| 00-01 | Introduction, Linux fundamentals (/proc, /sys, cgroups, PSI) |
| 02-07 | CPU, Memory, Disk, Network, Process, Container analysis |
| 08-10 | System collector, BCC tools registry, Native eBPF |
| 11-13 | Anomaly detection (37 rules), Recommendations engine, AI integration |
| 14-17 | Report diffing, Orchestrator, Output formats, Appendix |
| **18** | **GPU & PCIe Topology** — nvidia-smi, NUMA mapping, GPUDirect RDMA |
| **19** | **Page Reclaim & THP** — watermarks, direct reclaim, compaction, THP defrag |
| **20** | **NUMA Optimization** — distance matrix, numactl, K8s topology manager |
| **21** | **Production Tuning Checklist** — all sysctls + one-liner tuning script |

All chapters available in English and Russian: [`docs/en/`](docs/en/) | [`docs/ru/`](docs/ru/)

---

## Architecture

```
cmd/melisa/           CLI (cobra) + MCP subcommand
internal/
  ├── collector/       8 Tier 1 collectors + BCC adapter + GPU/PCIe
  ├── executor/        BCC runner, security, output parsers, tool registry
  ├── ebpf/            Native eBPF loader (cilium/ebpf, CO-RE)
  ├── mcp/             MCP server (4 tools, stdio JSON-RPC)
  ├── model/           Types, USE metrics, 37 anomalies, health score
  ├── observer/        PID tracker, overhead measurement
  ├── orchestrator/    Two-phase execution, signal handling, profiles
  ├── output/          JSON, FlameGraph SVG, AI prompt generator
  ├── diff/            Report comparison engine
  └── installer/       Distro detection, package installation
```

**Security**: BCC binaries are checked for root ownership, allowed paths, symlinks, group/world-writable permissions, and writable parent directories (sticky parents such as `/tmp` are allowed). `/snap/bin` is not an allowed tool path. External tools are executed without a shell using a fixed PATH, an empty HOME, and `PYTHONNOUSERSITE=1`. Stdout is capped at 50MB per BCC tool. AI prompts mark process names, paths, hostnames, command lines, and kernel logs as untrusted data rather than instructions; PID-filtered and host-wide BCC tools are listed explicitly.

---

## Requirements

| | Minimum | Notes |
|---|---|---|
| **Build** | Go 1.27+ | Cross-compile: `GOOS=linux GOARCH=amd64` |
| **Tier 1** | Linux procfs/sysfs | Core reads usually need no root; external utilities and some metrics depend on permissions |
| **Tier 2** | Root + bcc-tools | `sudo melisa install` handles installation; some distros also need kernel headers |
| **Tier 3** | Root + kernel ≥ 5.8 with BTF | Falls back to Tier 2 when the native collector is unavailable |

### Machine-readable readiness

```bash
melisa capabilities --json
melisa capabilities --json --require-tier 2
```

JSON includes the effective UID and `CapEff` bits for `CAP_BPF`, `CAP_PERFMON`, and `CAP_SYS_ADMIN`, lockdown mode, BPF-related sysctl values, tracefs/debugfs, BTF, the BCC version and all 67 tool availability entries, and embedded native objects. `achievable_tier` reflects actual privileges and host restrictions, not just kernel features. `--require-tier` prints the result first and returns a non-zero status if the requested tier is unavailable.

### Integration Test Targets

The Docker-based integration script targets Ubuntu 24.04, Ubuntu 22.04, Debian 12, Fedora 40, and Rocky Linux 9. These scenarios are run manually and are not part of the GitHub Actions workflow.

---

## Development

Go 1.27.0 is the minimum language version. Use Go 1.27.4 for the full check suite to match CI and include the latest standard-library security fixes. Unit tests and ordinary builds do not require root, BCC, or access to the host procfs/sysfs.

```bash
go test -v ./...                    # unit tests
go test -race ./...                 # with race detector
GOTOOLCHAIN=go1.27.4 make check     # formatting, tidy, tests, vet, lint, vulnerabilities
make build                          # build the CLI for the host platform
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for the development workflow and privileged test requirements.

---

## Roadmap

- [ ] Concurrent ethtool calls (parallel NIC enrichment)
- [ ] `--compact` flag for 256+ CPU servers
- [ ] Per-cgroup memory pressure tracking
- [ ] AMD ROCm GPU support
- [ ] OpenTelemetry export
- [ ] Web UI for report visualization

---

## Contributing

Contributions welcome! Areas where help is especially appreciated:

- **New BCC tool parsers** — we're at 67/80 of Gregg's toolkit
- **AMD GPU support** — ROCm equivalent of our nvidia-smi integration
- **Documentation** — translations, tutorials, real-world case studies
- **Testing** — malformed input edge cases, container-specific scenarios

Please open an issue first to discuss significant changes.

---

## Troubleshooting

| Problem | Fix |
|---------|-----|
| `tool "X" not found` | `sudo melisa install` |
| `binary "X" not owned by root` | `chown root:root /usr/sbin/X-bpfcc` |
| Empty histogram data with no `errors` | Normal — no events during window |
| Empty histogram/events with `errors` | Read the bounded collector error: argument, permission, BPF, Python, parse, or other non-zero-exit failure |
| BCC collector skipped for privileges | Run with `CAP_SYS_ADMIN`, or with both `CAP_BPF` and `CAP_PERFMON`; root normally supplies the required capabilities |
| `exit status 1` from BCC tool | Check the collector `errors` and `dmesg` for BPF errors |

---

## Limitations

- **Not a monitoring system.** melisa produces an on-demand snapshot. For continuous monitoring, use tools such as Prometheus, Grafana, or Datadog alongside it.
- **No historical trends or alerting.** Reports describe the collection interval; melisa does not store a time series or run as a daemon.
- **No automatic proof of causality.** Anomalies are independent threshold checks. Correlating them into a root-cause chain requires additional analysis.
- **Heuristic scoring.** Health Score is a weighted heuristic summary, not a calibrated measure of failure probability or overall system health.
- **Recommendations require review.** Suggested sysctls and commands may not be appropriate for every workload; validate them before applying to production.
- **Environment-dependent collection.** BCC tools require root, compatible kernel/BCC versions, and sometimes kernel headers. Tier 1 output can be partial when external utilities, files, or permissions are unavailable. When a collector's primary source, such as `/proc/stat` or `/proc/meminfo`, cannot be read, its result carries the reason in `errors` with `data: null`, and the analysis skips it instead of treating missing data as zero. Missing optional procfs/sysfs sources, such as scheduler sysctls, conntrack counters, and PSI files, are reported in `errors` with an availability kind and path. Anomaly evaluators skip unavailable PSI instead of treating it as measured zero pressure.
- **System-level only.** melisa does not explain application-internal causes. Use application profilers and traces for that analysis.
- **NVIDIA GPUs only.** AMD ROCm support is not implemented.

---

## License

Copyright 2024-2026 sysdiag contributors
Copyright 2026 Sergey Ovchinnikov

[Apache License 2.0](LICENSE)

---

Melisa is derived from [melisai](https://github.com/dmitriimaksimovdevelop/melisai). Original copyright and license notices are preserved in [LICENSE](LICENSE) and [NOTICE](NOTICE).

**Built on the shoulders of [Brendan Gregg's](https://www.brendangregg.com/) BPF ecosystem, the [USE Method](https://www.brendangregg.com/usemethod.html), and [cilium/ebpf](https://github.com/cilium/ebpf).**
