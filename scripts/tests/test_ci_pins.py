import importlib.util
import json
from pathlib import Path
import shutil
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location("check_ci_pins", ROOT / "scripts/check_ci_pins.py")
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


class CIPinTests(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory()
        self.addCleanup(self.temporary.cleanup)
        self.root = Path(self.temporary.name)
        (self.root / "scripts").mkdir()
        shutil.copy2(ROOT / "scripts/ci-tool-pins.json", self.root / "scripts/ci-tool-pins.json")
        shutil.copytree(ROOT / ".github/workflows", self.root / ".github/workflows")

    def test_current_workflow_inventory_is_consistent(self):
        self.assertEqual(module.check(self.root), [])

    def test_mutable_action_or_scanner_cannot_pass(self):
        file = self.root / ".github/workflows/test.yml"
        text = file.read_text()
        pin = json.loads((self.root / "scripts/ci-tool-pins.json").read_text())["actions"][0]["commit"]
        file.write_text(text.replace(pin, "v4", 1))
        self.assertTrue(any("mutable" in error for error in module.check(self.root)))
        file.write_text(text + "\n# go run scanner@latest\n")
        self.assertTrue(any("unversioned" in error for error in module.check(self.root)))

    def test_different_immutable_commit_requires_inventory_review(self):
        file = self.root / ".github/workflows/test.yml"
        pin = json.loads((self.root / "scripts/ci-tool-pins.json").read_text())["actions"][0]["commit"]
        file.write_text(file.read_text().replace(pin, "a" * 40, 1))
        self.assertTrue(any("differs" in error for error in module.check(self.root)))

    def test_unknown_action_is_not_trusted_only_because_it_has_a_hash(self):
        file = self.root / ".github/workflows/test.yml"
        file.write_text(file.read_text() + "\n      - uses: unknown/action@" + "a" * 40 + "\n")
        self.assertTrue(any("absent" in error for error in module.check(self.root)))

    def test_new_workflows_and_missing_revisions_are_checked(self):
        file = self.root / ".github/workflows/added.yaml"
        file.write_text("steps:\n  - uses: actions/checkout\n")
        self.assertTrue(any("added.yaml: mutable" in error for error in module.check(self.root)))
        file.write_text("jobs:\n  test:\n    uses: ./.github/workflows/test.yml\n")
        self.assertEqual(module.check(self.root), [])


if __name__ == "__main__":
    unittest.main()
