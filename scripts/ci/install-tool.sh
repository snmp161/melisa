#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 4 ]]; then
    echo "usage: $0 <name> <url> <sha256> <output-name>" >&2
    exit 2
fi
name=$1
url=$2
expected=$3
output=$4
root=$(git rev-parse --show-toplevel)
destination="$root/.cache/tools/$output"
if [[ -x $destination ]]; then
    exit 0
fi
mkdir -p "$root/.cache/tools"
archive="$root/.cache/tools/$name.archive"
rm -f "$archive"
if command -v gh >/dev/null; then
    repo_path=${url#https://github.com/}
    repository=${repo_path%%/releases/download/*}
    tag_asset=${repo_path#*/releases/download/}
    tag=${tag_asset%%/*}
    asset=${tag_asset#*/}
    gh release download "$tag" --repo "$repository" --pattern "$asset" --output "$archive"
else
    curl -fsSL "$url" -o "$archive"
fi
echo "$expected  $archive" | sha256sum -c -
entry=
while IFS= read -r candidate; do
    if [[ ${candidate##*/} == "$output" ]]; then
        entry=$candidate
        break
    fi
done < <(tar -tf "$archive")
if [[ -z $entry ]]; then
    echo "archive $name does not contain $output" >&2
    exit 1
fi
tar -xOf "$archive" "$entry" > "$destination"
rm -f "$archive"
chmod +x "$destination"
