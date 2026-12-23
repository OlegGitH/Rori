"""setup.sh, configure.sh and the Compose files, without a Docker daemon."""
import os
from pathlib import Path
import re
import shutil
import socket
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
TOOLS = ["sh", "env", "dirname", "cat", "sed", "awk", "tail", "head", "tr", "id", "uname", "stat", "mkdir", "chmod", "chown", "grep",
         "openssl", "od", "dd", "base64", "printenv", "curl", "sleep", "ps"]


class SetupTests(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        (self.root / "scripts").mkdir()
        self.bin = self.root / "bin"
        self.bin.mkdir()
        shutil.copy2(ROOT / "setup.sh", self.root / "setup.sh")
        for name in ("configure.sh", "doctor.sh"):
            shutil.copy2(ROOT / "scripts" / name, self.root / "scripts" / name)
        for name in TOOLS:
            found = shutil.which(name)
            if found:
                (self.bin / name).symlink_to(found)
        self.log = self.root / "docker.log"

    def docker(self, body):
        file = self.bin / "docker"
        file.write_text('#!/bin/sh\necho "$*" >> "$DOCKER_LOG"\n' + body + "\n")
        file.chmod(0o755)

    def run_setup(self, **settings):
        environment = {"PATH": str(self.bin), "HOME": str(self.root), "DOCKER_LOG": str(self.log), **settings}
        return subprocess.run(["sh", str(self.root / "setup.sh"), "--no-open"], env=environment, capture_output=True, text=True, timeout=60)

    def calls(self):
        return self.log.read_text().splitlines() if self.log.exists() else []

    def test_missing_docker_and_stopped_daemon_are_explained(self):
        result = self.run_setup()
        self.assertEqual(result.returncode, 1)
        self.assertIn("get-docker", result.stderr)
        self.docker('[ "$1" != info ] || { echo "Cannot connect" >&2; exit 1; }')
        self.assertIn("Start Docker", self.run_setup().stderr)
        self.docker('[ "$1" != info ] || { echo "permission denied" >&2; exit 1; }')
        self.assertIn("linux-postinstall", self.run_setup().stderr)
        self.assertFalse((self.root / ".env").exists())

    def test_occupied_port_is_named_before_anything_starts(self):
        self.docker("exit 0")
        with socket.socket() as other:
            other.bind(("127.0.0.1", 0))
            other.listen()
            port = other.getsockname()[1]
            result = self.run_setup(RORI_CONSOLE_PORT=str(port))
        self.assertEqual(result.returncode, 1)
        self.assertIn("Port {}, needed by the console".format(port), result.stderr)
        self.assertIn("RORI_CONSOLE_PORT={}".format(port + 1), result.stderr)
        self.assertFalse([call for call in self.calls() if " up " in call])

    def free_ports(self):
        sockets = [socket.socket() for _ in range(3)]
        for item in sockets:
            item.bind(("127.0.0.1", 0))
        ports = [str(item.getsockname()[1]) for item in sockets]
        for item in sockets:
            item.close()
        return dict(zip(("RORI_CONSOLE_PORT", "RORI_API_PORT", "RORI_TEMPORAL_PORT"), ports))

    def test_default_builds_and_a_version_downloads(self):
        self.docker('case "$*" in *" up "*) exit 1;; esac')
        result = self.run_setup(**self.free_ports())
        self.assertIn("compose up --detach --build", self.calls(), result.stderr)
        self.assertFalse([call for call in self.calls() if " pull " in call])
        self.log.unlink()
        with (self.root / ".env").open("a") as file:
            file.write("RORI_VERSION=v9.9.9\n")
        self.run_setup(**self.free_ports())
        self.assertIn("compose pull console migrate api worker", self.calls())
        self.assertIn("compose up --detach --no-build", self.calls())
        self.docker('case "$*" in *" pull "*) exit 1;; esac')
        self.assertIn("RORI_VERSION=v9.9.9 could not be downloaded", self.run_setup(**self.free_ports()).stderr)

    def test_configuration_is_private_and_never_replaced(self):
        script = ["sh", str(self.root / "scripts/configure.sh")]
        subprocess.run(script, check=True, capture_output=True)
        environment, key = self.root / ".env", self.root / ".paro/vault.key"
        before = environment.read_text(), key.read_text()
        self.assertEqual({environment.stat().st_mode & 0o777, key.stat().st_mode & 0o777}, {0o600})
        self.assertNotIn("MODEL", before[0])  # defaults have one source: compose.yaml
        self.assertIn("RORI_UID={}\n".format(key.stat().st_uid), before[0])
        subprocess.run(script, check=True, capture_output=True)
        self.assertEqual(before, (environment.read_text(), key.read_text()))


class ComposeTests(unittest.TestCase):
    def test_configure_supplies_every_required_setting(self):
        required = set(re.findall(r"\$\{([A-Z_]+):\?", (ROOT / "compose.yaml").read_text()))
        supplied = set(re.findall(r"^([A-Z_]+)=", (ROOT / "scripts/configure.sh").read_text(), re.M))
        self.assertTrue(required)
        self.assertLessEqual(required, supplied)

    def test_demo_cannot_share_an_installation(self):
        demo, script = (ROOT / "compose.demo.yaml").read_text(), (ROOT / "scripts/demo.sh").read_text()
        self.assertIn("project=rori-demo", script)
        self.assertIn("file: ./.demo/.paro/vault.key", demo)
        self.assertNotIn("rori/backend", demo)
        self.assertEqual(demo.count("image: rori-demo-"), 5)
        self.assertNotIn("mock", (ROOT / "compose.yaml").read_text())


if __name__ == "__main__":
    unittest.main()
