import importlib.util
from pathlib import Path
import unittest

spec = importlib.util.spec_from_file_location("release_gate", Path(__file__).resolve().parents[1] / "release_gate.py")
gate = importlib.util.module_from_spec(spec)
spec.loader.exec_module(gate)


class ReleaseBoundaryTests(unittest.TestCase):
    def environment(self):
        return {"protection_rules": [{"type": "required_reviewers", "reviewers": [{"id": 1}]}],
                "deployment_branch_policy": {"protected_branches": True, "custom_branch_policies": False}}

    def test_approved_environment_and_protected_main(self):
        gate.validate(self.environment(), "refs/heads/main", "true")

    def test_ref_or_protection_cannot_be_bypassed(self):
        for ref, protected in [("refs/heads/feature", "true"), ("refs/tags/v1", "true"), ("refs/heads/main", "false")]:
            with self.subTest(ref=ref, protected=protected), self.assertRaises(ValueError):
                gate.validate(self.environment(), ref, protected)

    def test_required_reviewers_cannot_be_empty(self):
        env = self.environment()
        env["protection_rules"] = [{"type": "required_reviewers", "reviewers": []}]
        with self.assertRaises(ValueError):
            gate.validate(env, "refs/heads/main", "true")

    def test_branch_policy_cannot_allow_arbitrary_dispatch(self):
        for policy in [None, {}, {"protected_branches": False}, {"protected_branches": True, "custom_branch_policies": True}]:
            env = self.environment()
            env["deployment_branch_policy"] = policy
            with self.subTest(policy=policy), self.assertRaises(ValueError):
                gate.validate(env, "refs/heads/main", "true")


class ReleaseDestinationTests(unittest.TestCase):
    approved = "europe-west1-docker.pkg.dev/approved-project/rori"

    def test_exact_protected_destination(self):
        self.assertEqual(gate.validate_image_repository(self.approved, self.approved), self.approved)

    def test_dispatch_cannot_select_another_destination(self):
        for requested in ["", "europe-west1-docker.pkg.dev/other-project/rori",
                          self.approved + "/nested", self.approved + ":tag",
                          self.approved + "@sha256:" + "a"*64,
                          "https://" + self.approved, self.approved + "\nimage=attacker",
                          "europe-west1-docker.pkg.dev.evil.test/approved-project/rori"]:
            with self.subTest(requested=requested), self.assertRaises(ValueError):
                gate.validate_image_repository(requested, self.approved)

    def test_unconfigured_or_invalid_approval_fails_closed(self):
        for approved in [None, "", "   ", "docker.io/user/repo",
                         self.approved + "/nested", self.approved + "/../other",
                         self.approved + "\n", "europe-west4-docker.pkg.dev/approved-project/rori"]:
            with self.subTest(approved=approved), self.assertRaises(ValueError):
                gate.validate_image_repository(approved, approved)

    def test_workflow_checks_destination_before_cloud_credentials(self):
        workflow = (Path(__file__).resolve().parents[2] / ".github/workflows/release-images.yml").read_text()
        self.assertLess(workflow.index("id: destination"), workflow.index("google-github-actions/auth@"))
        downstream = workflow[workflow.index("google-github-actions/auth@"):]
        self.assertNotIn("inputs.image", downstream)
        self.assertIn("steps.destination.outputs.image", downstream)


if __name__ == "__main__":
    unittest.main()
