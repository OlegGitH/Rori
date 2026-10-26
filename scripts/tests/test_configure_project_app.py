"""Credential-free tests for persistent project connection setup."""
import importlib.util
from pathlib import Path
import tempfile
import unittest

spec = importlib.util.spec_from_file_location("project_setup", Path(__file__).resolve().parents[1] / "configure-project-app.py")
setup = importlib.util.module_from_spec(spec)
spec.loader.exec_module(setup)


class ProjectSetupTest(unittest.TestCase):
    def test_origins_are_bounded_before_credentials_are_sent(self):
        self.assertEqual(setup.origin("http://127.0.0.1:8080/"), "http://127.0.0.1:8080")
        self.assertEqual(setup.origin("https://api.example"), "https://api.example")
        for value in ["http://remote.example", "https://user:secret@api.example", "https://api.example/path", "https://api.example?token=private", "https://api.example#fragment", "file:///tmp/api", "http://localhost:invalid"]:
            with self.subTest(value=value), self.assertRaises(ValueError):
                setup.origin(value)

    def test_ambiguous_or_archived_projects_fail_closed(self):
        row = {"id": "one", "title": "Lab", "status": "active"}
        self.assertEqual(setup.choose_project([row], "Lab"), row)
        for rows in [[], [row, dict(row, id="two")], [dict(row, status="archived")], [dict(row, id="../outside")]]:
            with self.assertRaises(ValueError):
                setup.choose_project(rows, "Lab")
        self.assertEqual(setup.choose_project([row, dict(row, id="two")], "Lab", "two")["id"], "two")

    def test_merge_preserves_unrelated_settings_without_copying_owner_credentials(self):
        original = "# Local options\nPORT=3400\nINVESTMENT_PROJECT_ID=old\nINVESTMENT_PROJECT_ID=duplicate\n"
        values = {"INVESTMENT_PROJECT_ID": "new", "JARVIS_API_URL": "http://127.0.0.1:8080"}
        merged = setup.merge_settings(original, values)
        self.assertIn("# Local options\nPORT=3400", merged)
        self.assertEqual(merged.count("INVESTMENT_PROJECT_ID="), 1)
        self.assertEqual(setup.merge_settings(merged, values), merged)
        self.assertNotIn("JARVIS_API_TOKEN", merged)
        with self.assertRaises(ValueError):
            setup.merge_settings("", {"PROJECT_ID": "one\nEVIL=two"})

    def test_atomic_private_file_and_symlink_rejection(self):
        with tempfile.TemporaryDirectory() as directory:
            file = Path(directory) / ".env.local"
            setup.save_settings(file, {"PROJECT_ID": "one"})
            self.assertEqual(file.stat().st_mode & 0o777, 0o600)
            setup.save_settings(file, {"PROJECT_ID": "two"})
            self.assertEqual(file.read_text(), "PROJECT_ID=two\n")
            link = Path(directory) / "linked"
            link.symlink_to(file)
            with self.assertRaises(ValueError):
                setup.save_settings(link, {"PROJECT_ID": "bad"})
            self.assertEqual(file.read_text(), "PROJECT_ID=two\n")

    def test_api_redirects_cannot_forward_authentication(self):
        self.assertIsNone(setup.NoRedirect().redirect_request(None, None, 302, "Found", {}, "https://other.example"))


if __name__ == "__main__":
    unittest.main()
