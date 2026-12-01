#!/usr/bin/env bash
set -euo pipefail

packages=(clang llvm linux-tools-generic libbpf-dev)
case "${1:-}" in
  "")
    ;;
  --with-rpm)
    packages+=(rpm)
    ;;
  *)
    echo "Usage: $0 [--with-rpm]" >&2
    exit 2
    ;;
esac

sudo apt-get update
sudo apt-get install -y "${packages[@]}"

if ! command -v bpftool >/dev/null 2>&1; then
  shopt -s nullglob
  candidates=(/usr/lib/linux-tools/*/bpftool)
  if [[ ${#candidates[@]} -eq 0 ]]; then
    echo "bpftool not found after installing linux-tools-generic" >&2
    exit 1
  fi
  sudo ln -sf "${candidates[0]}" /usr/local/bin/bpftool
fi
