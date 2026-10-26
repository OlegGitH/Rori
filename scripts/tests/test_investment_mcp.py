"""Credential-free launcher contract. No real provider requests or installs."""
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

SCRIPT = Path(__file__).resolve().parents[1] / "investment-mcp.sh"


class InvestmentMCPTest(unittest.TestCase):
    def test_missing_credentials_are_rejected_without_echoing_them(self):
        env = {"PATH": os.environ["PATH"], "ALPACA_API_KEY": "private-test-key"}
        result = subprocess.run(["/bin/bash", str(SCRIPT)], env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        self.assertEqual(result.returncode, 2)
        self.assertNotIn(b"private-test-key", result.stdout + result.stderr)

    def test_pins_release_and_overrides_unsafe_caller_configuration(self):
        with tempfile.TemporaryDirectory() as root:
            fake = Path(root) / "uvx"
            fake.write_text('#!/bin/bash\n[[ -z ${JARVIS_API_TOKEN:-} && -z ${OPENAI_API_KEY:-} ]] || exit 9\nprintf "%s\\n" "$ALPACA_TOOLSETS" "$ALPACA_PAPER_TRADE" "$@"\n')
            fake.chmod(0o700)
            env = {"PATH": root + ":/usr/bin:/bin", "ALPACA_API_KEY": "private-test-key", "ALPACA_SECRET_KEY": "private-test-secret",
                   "ALPACA_TOOLSETS": "account,trading,watchlists", "ALPACA_PAPER_TRADE": "false", "JARVIS_API_TOKEN": "never-pass-this", "OPENAI_API_KEY": "never-pass-provider-key"}
            result = subprocess.run(["/bin/bash", str(SCRIPT)], env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=True)
            self.assertEqual(result.stdout.decode().splitlines(), ["stock-data,news", "true", "--from", "alpaca-mcp-server==2.3.2", "alpaca-mcp-server"])
            self.assertNotIn(b"private-test-secret", result.stdout + result.stderr)


if __name__ == "__main__":
    unittest.main()
