import importlib.util
from pathlib import Path
import unittest

spec = importlib.util.spec_from_file_location("reviewed", Path(__file__).parents[1] / "check_reviewed_run.py")
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


class ReviewedRunTests(unittest.TestCase):
    work = {"id": "one", "ref": "JOB-001", "status": "completed", "assigned_role": "research", "parent_job_id": None, "result_id": "r1"}
    critic = {"id": "two", "ref": "JOB-002", "status": "completed", "assigned_role": "critic", "parent_job_id": "one", "result_id": "r2"}

    def test_completed_and_reviewed_work_passes(self):
        self.assertIsNone(module.problem([self.critic, self.work]))

    def test_missing_failed_or_unreviewed_work_is_reported(self):
        for jobs in [[], [self.critic], [self.work], [dict(self.work, status="failed"), self.critic],
                     [self.work, dict(self.critic, status="failed")], [self.work, dict(self.critic, parent_job_id="other")]]:
            with self.subTest(jobs=jobs):
                self.assertIsNotNone(module.problem(jobs))


if __name__ == "__main__":
    unittest.main()
