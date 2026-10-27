import importlib.util
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch
from types import SimpleNamespace

spec = importlib.util.spec_from_file_location("alien", Path(__file__).parents[1] / "alien-agent.py")
alien = importlib.util.module_from_spec(spec)
spec.loader.exec_module(alien)

class AlienClientTests(unittest.TestCase):
    def test_task_paging_uses_guest_endpoint_and_encodes_the_cursor(self):
        with patch.object(alien, "request", return_value={"items": []}) as request:
            alien.execute(SimpleNamespace(command="tasks", page=True, limit=25, cursor="position/value+suffix"))
            request.assert_called_once_with("/tasks/page?limit=25&cursor=position%2Fvalue%2Bsuffix")
    def test_task_cursor_cannot_be_silently_ignored_by_legacy_output(self):
        with patch.object(alien, "request") as request, self.assertRaises(ValueError):
            alien.execute(SimpleNamespace(command="tasks", page=False, limit=100, cursor="position"))
        request.assert_not_called()
    def test_legacy_tasks_contract_is_unchanged(self):
        with patch.object(alien, "request", return_value=[]) as request:
            self.assertEqual(alien.execute(SimpleNamespace(command="tasks")), [])
            request.assert_called_once_with("/tasks")
    def test_claim_is_saved_privately_without_leaking_lease_in_output(self):
        with tempfile.TemporaryDirectory() as directory, patch.dict(os.environ, {"JARVIS_ALIEN_STATE_DIR": directory}), patch.object(alien, "request", return_value={"task": {"id": "task1"}, "entries": [], "lease": "fencing-secret"}):
            output = alien.execute(SimpleNamespace(command="claim", task="task1"))
            self.assertNotIn("lease", output)
            self.assertEqual(alien.lease("task1"), "fencing-secret")
            if os.name != "nt":
                self.assertEqual(alien.claim_path("task1").stat().st_mode & 0o777, 0o600)
    def test_path_traversal_rejected(self):
        with self.assertRaises(ValueError): alien.claim_path("../../outside")
    def test_remote_http_and_embedded_credentials_rejected(self):
        for url in ("http://jarvis.example", "https://user:password@example.com", "https://example.com?token=secret"):
            with patch.dict(os.environ, {"JARVIS_API_URL": url, "JARVIS_ALIEN_TOKEN": "jv_alien_dummy"}), self.assertRaises(ValueError):
                alien.request("/me")
    def test_progress_reuses_key_and_private_lease(self):
        with tempfile.TemporaryDirectory() as directory, patch.dict(os.environ, {"JARVIS_ALIEN_STATE_DIR": directory}):
            alien.save_claim("task1", {"lease": "saved"})
            file = Path(directory) / "progress.json"
            file.write_text(json.dumps({"summary": "Done", "tokens": 5}))
            with patch.object(alien, "request", return_value={"id": "entry"}) as request:
                alien.execute(SimpleNamespace(command="report", task="task1", file=str(file), key="stable"))
                self.assertEqual(request.call_args[0][2]["operation_key"], "stable")
                self.assertEqual(request.call_args[0][2]["lease"], "saved")
    def test_release_only_removes_local_claim_after_acknowledgement(self):
        with tempfile.TemporaryDirectory() as directory, patch.dict(os.environ, {"JARVIS_ALIEN_STATE_DIR": directory}):
            alien.save_claim("task1", {"lease": "saved"})
            with patch.object(alien, "request", side_effect=ValueError("unreachable")), self.assertRaises(ValueError):
                alien.execute(SimpleNamespace(command="release", task="task1"))
            self.assertTrue(alien.claim_path("task1").exists())
            with patch.object(alien, "request", return_value=None):
                alien.execute(SimpleNamespace(command="release", task="task1"))
            self.assertFalse(alien.claim_path("task1").exists())

if __name__ == "__main__": unittest.main()
