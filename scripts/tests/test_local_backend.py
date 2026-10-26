"""Credential-free checks that local startup cannot silently replace saved data."""
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


LAUNCHER = Path(__file__).resolve().parents[1] / "local-backend.sh"


class LocalBackendGuardTests(unittest.TestCase):
    def run_start(self, database_url, *, environment="development", docker_offline=False):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "scripts").mkdir()
            (root / "mock-bin").mkdir()
            shutil.copy2(LAUNCHER, root / "scripts/local-backend.sh")
            (root / ".env").write_text(
                f"DATABASE_URL={database_url}\nJARVIS_ENV={environment}\n"
            )
            docker = root / "mock-bin/docker"
            docker.write_text(
                '#!/bin/sh\nprintf "%s\\n" "$*" >> "$COMMAND_LOG"\n'
                + ("exit 1\n" if docker_offline else
                   'if [ "$1" = info ]; then exit 0; fi\nexit 1\n')
            )
            docker.chmod(0o755)
            env = os.environ.copy()
            env["PATH"] = str(root / "mock-bin") + os.pathsep + env["PATH"]
            env["COMMAND_LOG"] = str(root / "commands")
            result = subprocess.run(
                ["bash", str(root / "scripts/local-backend.sh"), "start"],
                env=env, capture_output=True, text=True, timeout=10,
            )
            calls = (root / "commands").read_text() if (root / "commands").exists() else ""
            self.assertFalse((root / ".paro").exists(), "Unsafe startup created runtime state")
            self.assertNotIn("secret-marker", result.stdout + result.stderr)
            return result, calls

    def test_temporary_database_is_rejected_before_docker_or_schema_changes(self):
        result, calls = self.run_start("postgres://jarvis:secret-marker@127.0.0.1:55432/paro")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("no temporary database is created", result.stderr)
        self.assertEqual(calls, "")

    def test_missing_original_volume_never_initializes_a_new_workspace(self):
        result, calls = self.run_start("postgres://jarvis:secret-marker@127.0.0.1:55433/paro")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("refusing to silently create an empty workspace", result.stderr)
        self.assertEqual(calls.splitlines(), ["info", "volume inspect paro_postgres-data"])

    def test_local_launcher_rejects_production_configuration(self):
        result, calls = self.run_start(
            "postgres://jarvis:secret-marker@127.0.0.1:55433/paro", environment="production"
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("deployment configuration", result.stderr)
        self.assertEqual(calls, "")

    def test_docker_outage_does_not_fall_back_to_an_empty_database(self):
        result, calls = self.run_start(
            "postgres://jarvis:secret-marker@127.0.0.1:55433/paro", docker_offline=True
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(calls.splitlines(), ["info"])


if __name__ == "__main__":
    unittest.main()
