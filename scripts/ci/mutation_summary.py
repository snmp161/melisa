#!/usr/bin/env python3
import argparse
import json
import os
from collections import Counter
from pathlib import Path

UNRESOLVED = {"LIVED", "NOT COVERED", "TIMED OUT"}


def normalize_path(filename, package_path=""):
    path = Path(filename)
    if package_path and len(path.parts) == 1:
        path = Path(package_path) / path
    if path.is_absolute():
        path = Path(os.path.relpath(path, Path.cwd()))
    return path.as_posix()


def summarize(report_path, required_files, package_path=""):
    report = json.loads(Path(report_path).read_text(encoding="utf-8"))
    lines = [f"## `{report_path}`", ""]
    lines.append(
        "Mutants: {total} covered, {killed} killed, {lived} lived, "
        "{not_covered} not covered, {timed_out} timed out, {not_viable} not viable.".format(
            total=report.get("mutants_total", 0),
            killed=report.get("mutants_killed", 0),
            lived=report.get("mutants_lived", 0),
            not_covered=report.get("mutants_not_covered", 0),
            timed_out=report.get("mutants_timed_out", 0),
            not_viable=report.get("mutants_not_viable", 0),
        )
    )
    lines.append(
        f"Test efficacy: {report.get('test_efficacy', 0):.2f}%; "
        f"mutant coverage: {report.get('mutations_coverage', 0):.2f}%."
    )
    by_file = {}
    unresolved = []
    for file in report.get("files", []):
        filename = normalize_path(file["file_name"], package_path)
        mutations = file.get("mutations", [])
        by_file[filename] = Counter(mutation["status"] for mutation in mutations)
        for mutation in mutations:
            if mutation["status"] in UNRESOLVED:
                unresolved.append((filename, mutation))
    if unresolved:
        lines.extend(["", "Surviving or unresolved mutants:", ""])
        for filename, mutation in sorted(
            unresolved,
            key=lambda item: (
                item[0], item[1]["line"], item[1]["column"], item[1]["type"]
            ),
        ):
            lines.append(
                f"- `{filename}:{mutation['line']}:{mutation['column']}` "
                f"{mutation['type']} — **{mutation['status']}**"
            )
    else:
        lines.extend(["", "No surviving or unresolved mutants."])

    failures = []
    for filename in required_files:
        filename = normalize_path(filename, package_path)
        if filename not in by_file:
            failures.append(f"`{filename}` is missing from the report")
            continue
        count = sum(by_file[filename][status] for status in UNRESOLVED)
        if count:
            failures.append(f"`{filename}` has {count} surviving or unresolved mutants")
    if required_files:
        lines.append("")
        if failures:
            lines.append("Core mutation gate FAILED: " + "; ".join(failures) + ".")
        else:
            lines.append("Core mutation gate passed for anomaly rules and health score.")
    print("\n".join(lines))
    return 1 if failures else 0


def main():
    parser = argparse.ArgumentParser(description="Summarize a gremlins JSON report")
    parser.add_argument("report")
    parser.add_argument("--require-clean", action="append", default=[], metavar="FILE")
    parser.add_argument("--package-path", default="")
    args = parser.parse_args()
    return summarize(args.report, args.require_clean, args.package_path)


if __name__ == "__main__":
    raise SystemExit(main())
