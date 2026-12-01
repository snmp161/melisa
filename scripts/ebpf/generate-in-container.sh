#!/usr/bin/env bash
set -euo pipefail

cd /src
mkdir -p .cache/bpf/bin
GOBIN=/src/.cache/bpf/bin go install github.com/cilium/ebpf/cmd/bpf2go@v0.22.0
for arch in amd64 arm64; do
    header_arch=x86
    if [[ $arch == arm64 ]]; then
        header_arch=arm64
    fi
    GOOS=linux GOARCH="$arch" CGO_ENABLED=0 GOPACKAGE=bpf \
        .cache/bpf/bin/bpf2go \
        -verbose \
        -go-package bpf \
        -target "$arch" \
        -type event \
        -cc clang-18 \
        -strip llvm-strip-18 \
        -output-dir internal/ebpf/bpf \
        -output-stem tcpretrans \
        Tcpretrans internal/ebpf/c/tcpretrans.bpf.c -- \
        -O2 -g -Wall -Werror -Wno-error=missing-declarations \
        "-I/src/.cache/bpf/$header_arch" \
        -I/src/internal/ebpf/c
done
