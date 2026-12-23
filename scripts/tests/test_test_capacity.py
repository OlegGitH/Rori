import importlib.util
from pathlib import Path
import unittest
from unittest.mock import patch
from collections import namedtuple
spec = importlib.util.spec_from_file_location("test_capacity", Path(__file__).parents[1] / "check_test_capacity.py")
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)
Usage = namedtuple("Usage", "total used free")
class CapacityTests(unittest.TestCase):
    def test_a_build_with_insufficient_space_stops_before_provisioning(self):
        with patch.object(m.shutil, "disk_usage", return_value=Usage(100, 99, 3*1024**3)):
            with self.assertRaisesRegex(ValueError, "No stack was started"):
                m.require_capacity(Path.cwd(), 20)
    def test_exact_capacity_boundary_is_allowed(self):
        with patch.object(m.shutil, "disk_usage", return_value=Usage(100, 80, 20*1024**3)):
            self.assertEqual(m.require_capacity(Path.cwd(), 20), 20*1024**3)
    def test_prebuilt_runtime_checks_can_use_the_smaller_budget(self):
        with patch.object(m.shutil, "disk_usage", return_value=Usage(100, 80, 3*1024**3)):
            self.assertEqual(m.require_capacity(Path.cwd(), 2), 3*1024**3)
if __name__ == "__main__": unittest.main()
