#!/usr/bin/env bash
set -euo pipefail

root=$(git rev-parse --show-toplevel)
cd "$root"
command -v docker >/dev/null || { echo "docker is required for reproducible BPF generation" >&2; exit 1; }
command -v curl >/dev/null || { echo "curl is required to fetch pinned BPF inputs" >&2; exit 1; }

commit=c32912840154a82205530cd6d498b346ac73a6d1
base=https://raw.githubusercontent.com/libbpf/vmlinux.h/$commit/include

fetch_header() {
    local arch=$1 source=$2 expected=$3
    local directory=.cache/bpf/$arch
    local header=$directory/vmlinux.h
    mkdir -p "$directory"
    if [[ ! -f $header ]]; then
        curl -fsSL "$base/$source" -o "$header.download"
        mv "$header.download" "$header"
    fi
    echo "$expected  $header" | sha256sum -c -
}

fetch_header x86 x86_64/vmlinux_6.19.h 0b19715a3b9d5b3488fe6ade51c4d889d15a322f893ccd13ec030b8f59265df2
fetch_header arm64 aarch64/vmlinux_6.19.h 600769a5eb243d0e4f81f1a4517281214eae8bf04d3f888b6951a3a954e34d88

image=melisa-bpf-toolchain:clang18-go1.27.4
docker build --tag "$image" --file scripts/ebpf/Dockerfile scripts/ebpf
mkdir -p .cache/bpf/gopath .cache/bpf/gocache .cache/bpf/gomodcache
docker run --rm \
    --user "$(id -u):$(id -g)" \
    --env HOME=/tmp \
    --env GOPATH=/src/.cache/bpf/gopath \
    --env GOCACHE=/src/.cache/bpf/gocache \
    --env GOMODCACHE=/src/.cache/bpf/gomodcache \
    --volume "$root:/src" \
    --workdir /src \
    "$image" \
    bash scripts/ebpf/generate-in-container.sh
