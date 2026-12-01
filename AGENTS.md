# AGENTS.md — Rules for LLM Agents Working in the Melisa Repository

## Core Rules

1. **Preserve the diagnostic contract.** Melisa produces point-in-time Linux performance reports through its CLI and MCP server. It is not a daemon, a continuous monitoring system, or an automatic remediation tool.
2. **Keep collection read-only.** Collectors must not change sysctls, network configuration, services, workloads, or other host state. Package installation belongs only to the explicitly invoked `melisa install` command. Recommendations are report data: never execute suggested tuning commands during collection or tests.
3. **Degrade gracefully.** Missing permissions, procfs/sysfs files, external tools, BCC support, BTF, or kernel features must not crash the entire collection. Return partial results with useful per-collector errors where the existing design allows it.
4. **Preserve observer-effect mitigation.** Tier 1 baselines run before BCC/native eBPF tools. Keep context cancellation, process cleanup, and partial-report behavior on SIGINT/SIGTERM intact.
5. **Treat the JSON report as a public interface.** The current schema version is `1.1.0`. Keep changes backward-compatible unless a schema change is explicitly requested; update schema version, tests, examples, and documentation together when it changes.
6. Keep changes scoped to the requested task. Do not fix unrelated issues or weaken tests to obtain a passing result.

## Repository Map

- `cmd/melisa/`: Cobra CLI, output handling, and MCP subcommand.
- `internal/collector/`: Tier 1 collectors and native eBPF collector.
- `internal/bcc/`: BCC tool registry, output parsers, binary-name resolution, and collector adapter.
- `internal/executor/`: generic security-checked process execution and output limits.
- `internal/ebpf/`: native eBPF loading, BTF detection, and embedded objects.
- `internal/orchestrator/`: profiles, two-phase collection, filtering, and signal handling.
- `internal/report/`: public report types and JSON payload decoding; schema version 1.1.0.
- `internal/analysis/`: USE metrics, anomalies, health score, recommendations, and AI prompts.
- `internal/procfs/`: shared procfs/sysfs reads, PSI parsing, and source-availability errors.
- `internal/mcp/`: MCP stdio server and tool handlers.
- `internal/output/`: JSON, progress output, and FlameGraph SVG.
- `internal/diff/`: before/after report comparison.
- `internal/installer/`: explicitly invoked BCC/tool installation.
- `internal/observer/`: PID tracking and collection overhead measurement.
- `internal/readiness/`: machine-readable privileges, kernel readiness, BCC tools, and native objects.
- `testdata/`: captured procfs/sysfs trees and tool-output fixtures.
- `tests/integration/`: manual Docker-based distribution tests and release artifact verification.
- `tests/validation/`: privileged workload and anomaly-detection validation.
- `docs/en/` and `docs/ru/`: user and implementation documentation; keep them in sync.
- `docs/BACKLOG.md`: remaining project-hygiene tasks and acceptance criteria.
- `docs/development/`: native eBPF migration plans and AI prompt templates.

## Go and Dependencies

- The Go language version is pinned in `go.mod` (`1.27.0`); CI and release workflows pin the toolchain separately (`1.27.4`). Do not silently change either version.
- Prefer the standard library and existing dependencies. Discuss a new direct dependency before adding it.
- Release and cross-compilation builds use `CGO_ENABLED=0`. Do not impose that setting on race-enabled tests.
- Match existing package conventions and favor simple, direct code over new frameworks or abstraction layers.
- Preserve depguard layering: `report`/`procfs`/`logging`/`observer` are foundational; `executor`, `collector`, `bcc`, `ebpf`, `analysis`, `output`, and `diff` must not import higher layers; `orchestrator` may compose collectors and analysis; `mcp` and CLI are the top layer. Only executor, collectors, and installer may import `os/exec`; library logging goes through `internal/logging`.
- Propagate contexts and deadlines. External processes must be terminated and resources closed on cancellation.
- Return actionable errors with collector or tool context. Do not hide failures with empty successful results.

## External Commands and Security

- Never construct a shell command for external execution. Pass executable names and argument arrays directly.
- Use `collector.CommandRunner` for ordinary collector utilities so tests can substitute fakes.
- Run BCC tools through `executor.Executor`/`BCCExecutor`; preserve allowed-path, root-ownership, symlink, permission, environment, output-limit, and process-group signal checks.
- Treat procfs, sysfs, command output, and BCC output as untrusted input. Bound allocations and event counts, and test malformed or truncated data.
- Do not print or store secrets, report environment variables unnecessarily, or run recommendations automatically.

## Tests and Fixtures

- Add or update tests for behavior changes and regression tests for fixed bugs.
- Unit tests must run without root, BCC, eBPF, Docker, or access to the real host procfs/sysfs. Use `t.TempDir()`, `ProcRoot`/`SysRoot`, fake command runners, and fixtures.
- Put reusable captured inputs in `testdata/`. Update fixtures deliberately; do not rewrite expected output merely to match a regression.
- Do not delete, skip, or weaken existing tests to make a change pass. A skip must reflect a genuinely unavailable optional capability, not a failing assertion.
- Cover parser malformed-input cases, collector unavailability, cancellation, and deterministic report ordering where relevant.
- For user-visible behavior, update `README.md` and the affected English and Russian documentation in the same change.

## Required Checks

For ordinary Go changes, run before delivery:

```bash
GOTOOLCHAIN=go1.27.4 make check
make build
```

Use Go 1.27.4 for the full check suite to match CI and include current standard-library security fixes. `make check` runs formatting, module tidiness, race-enabled tests, vet, pinned golangci-lint, govulncheck, and script/workflow checks. Use focused `go test` commands during iteration, but do not replace the final full check with them.

`make mutation` is a separate pinned gremlins run over analysis, BCC, and diff logic. Its full mode requires zero lived, uncovered, or timed-out mutants in anomaly rules and health-score code; use `MUTATION_PACKAGES=analysis` for focused iteration. Reports stay under `.cache/mutation/` and are removed by `make clean`.

For changes affecting collection or report generation, also exercise the real CLI on Linux when the environment permits:

```bash
go run ./cmd/melisa collect --profile quick --duration 2s --quiet -o -
```

Verify that the output is valid JSON and inspect per-collector errors. Missing BCC tools or kernel/BCC incompatibility on a development host is an environment limitation; distinguish it from a code regression and report it accurately.

### Native eBPF

- Do not edit generated `internal/ebpf/bpf/tcpretrans_*_bpfel.{go,o}` files by hand. Run `make generate` after changing the C source or pinned toolchain inputs.
- `make generate` uses a non-privileged Docker build with pinned Ubuntu, clang/LLVM, Go, and per-architecture `libbpf/vmlinux.h` inputs verified by SHA-256. Downloaded headers and caches stay in `.cache/` and are ignored.
- Generated Go bindings and both architecture objects are committed so clean checkouts and `go install` retain native eBPF. CI regenerates twice and requires an empty diff. Preserve the BCC fallback when native eBPF cannot load on the host.

### Privileged and Distribution Tests

- `make test-integration` pulls images and starts privileged Docker containers with the host PID namespace. It is a manual test target, not part of GitHub Actions; run it only when requested or explicitly approved.
- `make test-validation` requires root, installs host packages, creates resource-intensive workloads, changes OOM settings, and kills workload/Melisa processes. Never run it on a developer or production host without explicit approval; use a disposable Linux environment.
- Do not claim these environment-dependent suites passed when only unit tests were run.

## Git and Releases

- The default branch is `main`.
- `main` is protected. Perform every task in a separate branch and merge all changes into `main` through a pull request after required checks pass. Never push directly to `main`, bypass branch protection, or use administrative overrides to merge.
- Use Conventional Commits when a commit is requested: `type(scope): description`, with types such as `feat`, `fix`, `refactor`, `test`, `docs`, `ci`, `build`, and `chore`.
- Commit or push only when the user asks. Never rewrite published history or use `git push --force`.
- Do not commit binaries, `dist/`, diagnostic reports, credentials, or local tool configuration.
- Releases are created from `v*` tags, not ordinary pushes to `main`. Keep `.goreleaser.yaml`, release workflows, `LICENSE`, and `NOTICE` consistent when changing release contents.
- Keep GitHub Release titles identical to their tags (`vX.Y.Z`). When editing release notes with `gh release edit`, do not override the title with a project-name prefix or another format.
- Keep this file, the Makefile, README, and CI workflows synchronized when commands, architecture, or development requirements change.

### Semantic versioning and release recommendations

- Follow Semantic Versioning (SemVer) for Melisa application releases: increment PATCH for backward-compatible bug and security fixes, MINOR for backward-compatible functionality, and MAJOR for incompatible changes to public behavior or interfaces. If a release combines several categories, choose the highest required bump.
- Treat exported Go APIs, CLI commands, flags and exit codes, MCP tools, and the report format as public contracts. The application version and the JSON report schema version are independent.
- When release-worthy changes have accumulated since the latest release, proactively tell the user in the delivery summary. Summarize the unreleased changes, explain why a release is appropriate, and recommend a PATCH, MINOR, or MAJOR bump with a concrete version suggestion. Do not use an arbitrary commit count as a release threshold, and do not require a release for internal-only changes with no user-facing impact.
- The user alone decides whether and when to make a release and approves the final version number. Do not create release tags, GitHub Releases, or publish release artifacts without an explicit user request.
- For Go module releases v2 or later, follow semantic import versioning and update the module path and imports accordingly. While the application is v0.x, treat it as pre-1.0, but still explicitly flag breaking changes and compatibility risks to the user.
