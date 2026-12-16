"""Regression tests for the isolated acceleration experiments."""

import contextlib
import io
import json
import tempfile
import unittest
from pathlib import Path

from benchmark_acceleration import ROOT, compare_projects, compare_windows, overlay


class BenchTest(unittest.TestCase):
    def test_removed_window_does_not_shift_decision_comparison(self):
        def sample(times):
            return {
                "validated_relations": [
                    {
                        "reference": 1,
                        "query": 2,
                        "validation": {
                            "observations": [
                                {"query_time": i, "window": 2, "passes": bool(i % 2)}
                                for i in times
                            ]
                        },
                    }
                ]
            }

        self.assertEqual(
            compare_windows(sample([1, 2, 3]), sample([2, 3])),
            {"validation.common": 2, "validation.removed": 1},
        )

    def test_evidence_diff_separates_roundoff_from_status_and_missing_records(self):
        with tempfile.TemporaryDirectory() as folder:
            a, b = Path(folder) / "a", Path(folder) / "b"
            for directory, wave, passed, items in (
                (a, 0.75, False, [1, 2]),
                (b, 0.75 + 1e-14, True, [1]),
            ):
                (directory / "0").mkdir(parents=True)
                payload = {
                    "timing_models": [],
                    "wave": wave,
                    "passed": passed,
                    "items": items,
                }
                (directory / "0/OpenSync.opensync").write_text(
                    json.dumps({"payload": payload})
                )
            with contextlib.redirect_stdout(io.StringIO()):
                compare_projects(a, b)
            delta = json.loads((b / "delta.json").read_text())
            self.assertTrue(delta["models_equal"])
            self.assertEqual(delta["counts"], {"roundoff": 1, "other": 1, "length": 1})

    def test_overlays_write_only_under_the_research_folder(self):
        for variant in ["v1", "valid", "anchors", "gate-narrow"]:
            with self.subTest(variant=variant), tempfile.TemporaryDirectory() as folder:
                work = Path(folder)
                mapping = json.loads(overlay(work, variant.split("-")).read_text())[
                    "Replace"
                ]
                self.assertEqual(bool(mapping), variant != "v1")
                for source, target in mapping.items():
                    self.assertTrue(Path(source).is_relative_to(ROOT))
                    self.assertEqual(Path(target).parent, work)
                    self.assertNotEqual(
                        Path(source).read_text(), Path(target).read_text()
                    )


if __name__ == "__main__":
    unittest.main()
