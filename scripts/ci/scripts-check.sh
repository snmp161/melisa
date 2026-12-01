#!/usr/bin/env bash
set -euo pipefail

root=$(git rev-parse --show-toplevel)
cd "$root"

bash scripts/ci/install-tool.sh shellcheck \
    https://github.com/koalaman/shellcheck/releases/download/v0.11.0/shellcheck-v0.11.0.linux.x86_64.tar.xz \
    8c3be12b05d5c177a04c29e3c78ce89ac86f1595681cab149b65b97c4e227198 shellcheck
bash scripts/ci/install-tool.sh actionlint \
    https://github.com/rhysd/actionlint/releases/download/v1.7.8/actionlint_1.7.8_linux_amd64.tar.gz \
    be92c2652ab7b6d08425428797ceabeb16e31a781c07bc388456b4e592f3e36a actionlint
bash scripts/ci/install-tool.sh zizmor \
    https://github.com/zizmorcore/zizmor/releases/download/v1.16.0/zizmor-x86_64-unknown-linux-gnu.tar.gz \
    0f140ff7580062640c819f8f57e0f7f7b4ceef1a7312b3c9942931f5fe747cc6 zizmor

while IFS= read -r file; do
    .cache/tools/shellcheck -x -P "$(dirname "$file")" "$file"
done < <(git ls-files -co --exclude-standard '*.sh')

python3 - <<'PY'
from pathlib import Path
import subprocess

files = subprocess.check_output(
    ["git", "ls-files", "-co", "--exclude-standard", "*.py"], text=True
).splitlines()
for filename in files:
    source = Path(filename).read_text(encoding="utf-8")
    compile(source, filename, "exec")
print(f"Python syntax: {len(files)} files")
PY

PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s scripts/ci -p '*_test.py'

.cache/tools/actionlint -color=false
.cache/tools/zizmor --min-severity=high --no-progress .github/workflows
