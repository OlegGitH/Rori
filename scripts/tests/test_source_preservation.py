import importlib.util
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location("preserve_source", ROOT / "scripts/preserve_source.py")
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)
SCANNER = ROOT / ".paro/tools/gitleaks-8.30.1"


class PreservationTests(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory()
        self.addCleanup(self.temporary.cleanup)
        self.root = Path(self.temporary.name) / "repository"
        self.root.mkdir()
        self.git("init", "-q")
        self.git("config", "user.name", "Preservation Test")
        self.git("config", "user.email", "test@localhost")
        (self.root / "README.md").write_text("Initial\n")
        shutil.copy2(ROOT / ".gitignore", self.root / ".gitignore")
        self.git("add", ".")
        self.git("commit", "-qm", "Initial fixture")
        self.scanner = Path(self.temporary.name) / "scanner"
        self.scanner.write_text("#!/bin/sh\nexit 0\n")
        self.scanner.chmod(0o700)
        self.destination = Path(self.temporary.name) / "preserved"

    def git(self, *args):
        return module.git(self.root, *args)

    def preserve(self, **options):
        return module.snapshot(self.root, self.destination, self.scanner,
                               ROOT / ".gitleaks.toml", "refs/heads/preservation/test", **options)

    def test_roundtrip_preserves_untracked_source_without_changing_branch_or_index(self):
        (self.root / "new.go").write_text("package fixture\n")
        (self.root / "README.md").write_text("Changed\n")
        self.git("add", "README.md")
        before = self.git("status", "--porcelain")
        proof = self.preserve()
        self.assertEqual(before, self.git("status", "--porcelain"))
        self.assertFalse(proof["reviewed"])
        self.assertFalse(proof["history_included"])
        self.assertFalse(proof["off_host_copy"])
        restored = Path(self.temporary.name) / "restored"
        subprocess.run(["git", "clone", "-q", "-b", "preservation/test", str(self.destination / "source.bundle"), str(restored)], check=True)
        self.assertEqual((restored / "new.go").read_text(), "package fixture\n")
        self.assertEqual((restored / "README.md").read_text(), "Changed\n")

    def test_nested_secrets_and_generated_output_are_excluded_but_samples_survive(self):
        app = self.root / "web/project"
        app.mkdir(parents=True)
        for name in [".env.local", ".env.production", ".env", ".env.example", ".env.local.example", "code.ts"]:
            (app / name).write_text("fixture\n")
        cache = app / ".next-claude-dev/cache"
        cache.mkdir(parents=True)
        (cache / "state").write_text("generated")
        self.preserve()
        names = self.git("ls-tree", "-r", "--name-only", "preservation/test").decode().splitlines()
        for name in [".env.local", ".env.production", ".env", ".next-claude-dev/cache/state"]:
            self.assertNotIn("web/project/" + name, names)
        self.assertIn("web/project/.env.example", names)
        self.assertIn("web/project/.env.local.example", names)
        self.assertIn("web/project/code.ts", names)

    def test_tracked_private_file_is_rejected_even_if_gitignore_would_hide_it(self):
        (self.root / ".env.local").write_text("fixture")
        self.git("add", "-f", ".env.local")
        self.git("commit", "-qm", "Tracked private-file fixture")
        with self.assertRaises(module.PreservationError):
            self.preserve()
        self.assertNotEqual(subprocess.run(["git", "show-ref", "--verify", "--quiet", "refs/heads/preservation/test"], cwd=str(self.root)).returncode, 0)

    def test_external_symlink_is_never_scanned_or_exported(self):
        outside = Path(self.temporary.name) / "outside"
        outside.write_text("private")
        (self.root / "link").symlink_to(outside)
        with self.assertRaises(module.PreservationError):
            self.preserve()

    def test_scan_failure_creates_no_preservation_ref(self):
        self.scanner.write_text("#!/bin/sh\nexit 1\n")
        with self.assertRaises(module.PreservationError):
            self.preserve()
        self.assertFalse((self.destination / "source.bundle").exists())

    def test_scan_only_cannot_create_a_backup_or_overwrite_a_destination(self):
        proof = self.preserve(scan_only=True)
        self.assertTrue(proof["scan_only"])
        self.assertFalse((self.destination / "source.bundle").exists())
        with self.assertRaises(module.PreservationError):
            self.preserve()

    @unittest.skipUnless(SCANNER.is_file(), "optional pinned Gitleaks binary not installed")
    def test_actual_policy_blocks_provider_and_rori_credentials(self):
        self.scanner = SCANNER
        (self.root / "credential.txt").write_text("jv_svc_" + "a91b7c6d" * 5 + "\nsk-apx" + "d31c9b80" * 5)
        with self.assertRaises(module.PreservationError):
            self.preserve()
        findings = json.loads((self.destination / "findings-private.json").read_text())
        self.assertTrue({"rori-access-token", "apinex-api-key"}.issubset({f["RuleID"] for f in findings}))
        self.assertTrue(all(f["Secret"] == "REDACTED" for f in findings))


if __name__ == "__main__":
    unittest.main()
