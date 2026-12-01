import io
import json
import tempfile
import unittest
from contextlib import redirect_stdout
from pathlib import Path

from mutation_summary import summarize


class MutationSummaryTest(unittest.TestCase):
    def write_report(self, directory, files):
        path = Path(directory) / "report.json"
        path.write_text(json.dumps({"files": files}), encoding="utf-8")
        return path

    def run_summary(self, files, required, package_path=""):
        with tempfile.TemporaryDirectory() as directory:
            output = io.StringIO()
            with redirect_stdout(output):
                status = summarize(self.write_report(directory, files), required, package_path)
            return status, output.getvalue()

    def test_core_gate_ignores_unrelated_survivor(self):
        status, output = self.run_summary(
            [
                {"file_name": "internal/analysis/anomaly.go", "mutations": [mutation("KILLED")]},
                {"file_name": "internal/analysis/health.go", "mutations": [mutation("KILLED")]},
                {"file_name": "internal/bcc/parsers.go", "mutations": [mutation("LIVED")]},
            ],
            ["internal/analysis/anomaly.go", "internal/analysis/health.go"],
        )
        self.assertEqual(status, 0, output)
        self.assertIn("Core mutation gate passed", output)
        self.assertIn("internal/bcc/parsers.go", output)

    def test_core_gate_rejects_survivor_and_missing_file(self):
        status, output = self.run_summary(
            [{"file_name": "internal/analysis/health.go", "mutations": [mutation("LIVED")]}],
            ["internal/analysis/anomaly.go", "internal/analysis/health.go"],
        )
        self.assertEqual(status, 1)
        self.assertIn("missing from the report", output)
        self.assertIn("has 1 surviving or unresolved mutants", output)

    def test_all_core_files_are_required(self):
        with open("scripts/ci/mutation.sh", encoding="utf-8") as script:
            contents = script.read()
        for filename in ("anomaly.go", "thresholds.go", "availability.go", "lookup.go", "health.go"):
            self.assertIn(f"--require-clean internal/analysis/{filename}", contents)

    def test_package_path_qualifies_gremlins_file_names(self):
        status, output = self.run_summary(
            [
                {"file_name": "anomaly.go", "mutations": [mutation("KILLED")]},
                {"file_name": "health.go", "mutations": [mutation("KILLED")]},
            ],
            ["internal/analysis/anomaly.go", "internal/analysis/health.go"],
            "internal/analysis",
        )
        self.assertEqual(status, 0, output)

    def test_timeout_is_unresolved(self):
        status, output = self.run_summary(
            [
                {"file_name": str(Path.cwd() / "internal/analysis/anomaly.go"), "mutations": [mutation("KILLED")]},
                {"file_name": "internal/analysis/health.go", "mutations": [mutation("TIMED OUT")]},
            ],
            ["internal/analysis/anomaly.go", "internal/analysis/health.go"],
        )
        self.assertEqual(status, 1)
        self.assertIn("TIMED OUT", output)


def mutation(status):
    return {"line": 10, "column": 4, "type": "CONDITIONALS_BOUNDARY", "status": status}


if __name__ == "__main__":
    unittest.main()
