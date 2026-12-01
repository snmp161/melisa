#!/usr/bin/env bash
set -euo pipefail

root=$(git rev-parse --show-toplevel)
cd "$root"

output_dir=${MUTATION_OUTPUT_DIR:-.cache/mutation}
mkdir -p "$output_dir"
output_dir=$(cd "$output_dir" && pwd)
summary="$output_dir/summary.md"
: > "$summary"
status=0

gremlins="$output_dir/bin/gremlins"
if [[ ! -x "$gremlins" ]]; then
    mkdir -p "$output_dir/bin"
    GOBIN="$output_dir/bin" go install github.com/go-gremlins/gremlins/cmd/gremlins@v0.7.0
fi

workdir="$output_dir/worktree"
rm -rf "$workdir"
mkdir -p "$workdir"
trap 'rm -rf "$workdir"' EXIT
cp -a cmd internal testdata scripts go.mod go.sum "$workdir/"
cd "$workdir"
if [[ -n "${MUTATION_DIFF:-}" ]]; then
    export GIT_DIR="$root/.git"
    export GIT_WORK_TREE="$workdir"
fi

read -r -a packages <<< "${MUTATION_PACKAGES:-analysis bcc diff}"
for package in "${packages[@]}"; do
    report="$output_dir/$package.json"
    log="$output_dir/$package.log"
    rm -f "$report" "$log"
    args=(
        unleash "./internal/$package"
        --output "$report"
        --workers "${MUTATION_WORKERS:-4}"
        --test-cpu "${MUTATION_TEST_CPU:-1}"
        --timeout-min "${MUTATION_TIMEOUT_MIN:-15s}"
        --output-statuses lctv
    )
    if [[ -n "${MUTATION_DIFF:-}" ]]; then
        args+=(--diff "$MUTATION_DIFF")
    fi
    if ! "$gremlins" "${args[@]}" | tee "$log"; then
        status=1
    fi

    summary_args=()
    if [[ "$package" == analysis && "${MUTATION_REQUIRE_CORE:-1}" == 1 ]]; then
        summary_args+=(
            --require-clean internal/analysis/anomaly.go
            --require-clean internal/analysis/thresholds.go
            --require-clean internal/analysis/availability.go
            --require-clean internal/analysis/lookup.go
            --require-clean internal/analysis/health.go
        )
    fi
    if [[ -f "$report" ]]; then
        if ! python3 scripts/ci/mutation_summary.py --package-path "internal/$package" "${summary_args[@]}" "$report" >> "$summary"; then
            status=1
        fi
    else
        printf '\n## %s\n\nNo JSON report was produced; inspect %s.\n' "$package" "$log" >> "$summary"
        status=1
    fi
done

exit "$status"
