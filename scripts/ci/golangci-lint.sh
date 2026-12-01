#!/usr/bin/env bash
set -euo pipefail

version="${GOLANGCI_LINT_VERSION:?GOLANGCI_LINT_VERSION must be set}"
version_number="${version#v}"
os="$(go env GOOS)"
arch="$(go env GOARCH)"
asset="golangci-lint-${version_number}-${os}-${arch}.tar.gz"
cache_dir="bin/tools/golangci-lint-${version_number}-${os}-${arch}"
binary="${cache_dir}/golangci-lint"

if [[ ! -x "$binary" ]]; then
  for tool in curl sha256sum tar; do
    if ! command -v "$tool" >/dev/null 2>&1; then
      echo "$tool is required to install golangci-lint" >&2
      exit 1
    fi
  done

  mkdir -p "$cache_dir"
  temp_dir="$(mktemp -d "bin/tools/golangci-lint.XXXXXX")"
  trap 'rm -rf "$temp_dir"' EXIT

  base_url="https://github.com/golangci/golangci-lint/releases/download/${version}"
  curl --fail --location --silent --show-error \
    "${base_url}/${asset}" --output "${temp_dir}/${asset}"
  curl --fail --location --silent --show-error \
    "${base_url}/golangci-lint-${version_number}-checksums.txt" \
    --output "${temp_dir}/checksums.txt"

  expected="$(awk -v asset="$asset" '$2 == asset {print $1}' "${temp_dir}/checksums.txt")"
  if [[ ! "$expected" =~ ^[0-9a-f]{64}$ ]]; then
    echo "checksum for ${asset} not found" >&2
    exit 1
  fi
  actual="$(sha256sum "${temp_dir}/${asset}" | awk '{print $1}')"
  if [[ "$actual" != "$expected" ]]; then
    echo "checksum mismatch for ${asset}" >&2
    exit 1
  fi

  tar -xzf "${temp_dir}/${asset}" -C "$temp_dir" \
    "golangci-lint-${version_number}-${os}-${arch}/golangci-lint"
  install -m 0755 "${temp_dir}/golangci-lint-${version_number}-${os}-${arch}/golangci-lint" "$binary"
fi

exec "$binary" "$@"
