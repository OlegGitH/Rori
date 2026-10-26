"""Restore command contracts with a fake gcloud; never contact cloud services."""
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

SCRIPT = Path(__file__).resolve().parents[1] / "restore_drill.sh"


class RestoreDrillTests(unittest.TestCase):
    def run_drill(self, **overrides):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            command = root / "gcloud"
            command.write_text('#!/bin/sh\nprintf "%s\\n" "$*" >> "$COMMAND_LOG"\n')
            command.chmod(0o755)
            # An allowlist ensures local credentials and cloud configuration
            # cannot accidentally reach even the mocked child process.
            env = {key: os.environ[key] for key in ["PATH", "HOME"] if key in os.environ}
            env.update(PATH=str(root) + os.pathsep + env.get("PATH", "/usr/bin:/bin"),
                       COMMAND_LOG=str(root / "commands"),
                       RESTORE_ALLOW_CLOUD_MUTATIONS="1", GCP_PROJECT="isolated-test",
                       GCP_SOURCE_INSTANCE="original", GCP_DRILL_INSTANCE="rori-restore-test",
                       RESTORE_POINT="2026-10-22T12:00:00Z", RESTORE_DRILL_PHASE="clone")
            env.update(overrides)
            result = subprocess.run(["sh", str(SCRIPT)], env=env, capture_output=True, text=True, timeout=10)
            calls = (root / "commands").read_text() if (root / "commands").exists() else ""
            return result, calls

    def test_clone_requires_no_verification_secrets_or_image(self):
        result, calls = self.run_drill()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(len(calls.splitlines()), 1)
        self.assertIn("sql instances clone original rori-restore-test", calls)
        self.assertNotIn("jobs deploy", calls)
        self.assertIn("No recovery gate has passed", result.stdout)

    def test_rejects_mutation_without_authorization(self):
        result, calls = self.run_drill(RESTORE_ALLOW_CLOUD_MUTATIONS="0")
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(calls, "")

    def test_rejects_live_target_or_unqualified_restore_point(self):
        for override in [{"GCP_DRILL_INSTANCE": "original"}, {"RESTORE_POINT": "2026-10-22T12:00:00"}, {"RESTORE_DRILL_PHASE": "anything"}]:
            with self.subTest(override=override):
                result, calls = self.run_drill(**override)
                self.assertNotEqual(result.returncode, 0)
                self.assertEqual(calls, "")

    def test_verify_fails_before_cloud_without_its_required_inputs(self):
        result, calls = self.run_drill(RESTORE_DRILL_PHASE="verify")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("RESTORE_SOURCE_DATABASE", result.stderr)
        self.assertEqual(calls, "")

    def test_verify_only_runs_read_only_checker_once(self):
        result, calls = self.run_drill(
            RESTORE_DRILL_PHASE="verify", RESTORE_SOURCE_DATABASE="original_db",
            RESTORE_EXPECT_DATABASE="rori_restore_test", JARVIS_IMAGE_DIGEST="registry/backend@sha256:" + "a"*64,
            DRILL_DATABASE_URL_SECRET="private-drill-db", DRILL_DATABASE_SECRET_VERSION="1",
            DRILL_DATABASE_CA_SECRET="private-drill-ca", DRILL_DATABASE_CA_VERSION="1",
            DRILL_BASELINE_SECRET="frozen-baseline", DRILL_BASELINE_VERSION="2",
            DRILL_SERVICE_ACCOUNT="recovery@example.test", DRILL_NETWORK="private", DRILL_SUBNET="dr")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(len(calls.splitlines()), 1)
        self.assertIn("--command /app/restorecheck --args verify", calls)
        self.assertNotIn("migrate", calls)
        self.assertIn("Recovery is NOT certified", result.stdout)


if __name__ == "__main__":
    unittest.main()
