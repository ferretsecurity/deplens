import unittest

from experiment import score


class ScoreTest(unittest.TestCase):
    case = {"project": "sample", "requirements": ["Foo_bar>=1,<2"], "state": "complete"}
    raw = {"package_type": "pypi", "raw": "Foo_bar>=1,<2"}
    correct = {**raw, "name": "foo-bar", "version_constraint": "<2,>=1"}

    def result(self, *rows, case=None, path="setup.py"):
        source = {"detector": "python-setup-py", "path": path,
                  "analysis": {"extraction": "complete"}, "dependencies": rows}
        return score(case or self.case, [source])

    def test_raw_only_and_wrong_constraint(self):
        for row, false_count in [(self.raw, 0), ({**self.correct, "version_constraint": "<3"}, 1)]:
            result = self.result(row)
            self.assertEqual((result["raw"], result["structured"]), (1, 0))
            self.assertEqual(len(result["false_refs"]), false_count)

    def test_duplicates_and_unrelated_reference(self):
        result = self.result(self.correct, self.correct, {"raw": "unknown"})
        self.assertEqual((result["raw"], result["structured"]), (1, 1))
        self.assertEqual(len(result["false_refs"]), 2)

    def test_incomplete_or_wrong_source(self):
        self.assertTrue(self.result()["false_complete"])
        self.assertTrue(self.result(self.correct, case={**self.case, "state": "partial"})["false_complete"])
        wrong_path = self.result(self.correct, path="another.py")
        self.assertEqual(wrong_path["raw"], 0)
        self.assertEqual(len(wrong_path["false_refs"]), 1)
        self.assertEqual(wrong_path["state"], "unrecognized")
