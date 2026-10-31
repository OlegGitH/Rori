import contextlib
import importlib.util
import io
import json
import os
from pathlib import Path
import re
import sys
import tempfile
import time
import unittest

spec = importlib.util.spec_from_file_location("test_report", Path(__file__).parents[1] / "test_report.py")
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)


class ReportTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.folder = self.root / "run"

    def stage(self, program, timeout=5):
        return {"id": "fixture", "name": "Fixture", "category": "Unit", "command": [sys.executable, "-c", program], "working_directory": str(self.root), "status": "pending", "output": "", "exit_code": None, "timeout_seconds": timeout}

    def execute(self, stage):
        run = {"run_id": "run", "scope": "fixture", "started_at": "2026-10-31T12:00:00+01:00", "stages": [stage]}
        with contextlib.redirect_stdout(io.StringIO()):
            m.execute_stage(stage, run, self.root, self.folder)
        return run

    def test_success_keeps_complete_log_and_durable_result(self):
        stage = self.stage("print('verified')")
        self.execute(stage)
        self.assertEqual(stage["status"], "passed")
        self.assertIn("verified", (self.folder / "logs/fixture.log").read_text())
        self.assertEqual(json.loads((self.folder / "results.json").read_text())["status"], "passed")

    def test_silent_hang_has_a_finite_deadline(self):
        stage = self.stage("import time; time.sleep(30)", timeout=.15)
        started = time.monotonic()
        self.execute(stage)
        self.assertLess(time.monotonic() - started, 4)
        self.assertEqual(stage["exit_code"], 124)
        self.assertTrue(stage["timed_out"])
        self.assertEqual(stage["status"], "failed")

    @unittest.skipUnless(os.name == "posix", "forked stdout owner is POSIX-specific")
    def test_exited_parent_cannot_leave_a_stdout_holding_child_forever(self):
        stage = self.stage("import os,time; child=os.fork(); time.sleep(30) if child==0 else None", timeout=.15)
        self.execute(stage)
        self.assertEqual(stage["exit_code"], 124)
        self.assertTrue(stage["timed_out"])

    def test_large_output_is_bounded_in_json_and_complete_on_disk(self):
        stage = self.stage("print('x'*450000)")
        self.execute(stage)
        self.assertEqual(stage["status"], "passed")
        self.assertLess(len(stage["output"]), 301000)
        self.assertGreater((self.folder / "logs/fixture.log").stat().st_size, 450000)

    def test_latest_links_to_the_run_instead_of_breaking_relative_evidence_links(self):
        self.execute(self.stage("print('ok')"))
        latest = (self.root / "latest.html").read_text()
        self.assertIn('href="run/report.html"', latest)
        self.assertIn('content="0;url=run/report.html"', latest)
        self.assertNotIn('href="logs/', latest)

    def test_summary_is_json_not_html_entities_or_executable_run_text(self):
        run = self.execute(self.stage("print('ok')"))
        run["run_id"] = '</script><script>alert("test")</script>'
        page = m.report_document(run)
        payload = re.search(r'const summary=(.*?);function setDetails', page).group(1)
        self.assertNotIn("</script>", payload)
        self.assertEqual(json.loads(payload)["run_id"], run["run_id"])

    def test_missing_executable_is_an_accurate_failure(self):
        stage = self.stage("pass")
        stage["command"] = [str(self.root / "missing")]
        self.execute(stage)
        self.assertEqual(stage["exit_code"], 127)
        self.assertEqual(stage["status"], "failed")


if __name__ == "__main__":
    unittest.main()
