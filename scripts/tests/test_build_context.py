import unittest
from pathlib import Path
ROOT=Path(__file__).resolve().parents[2]
class BuildContext(unittest.TestCase):
 def test_nested_candidates_and_keys_stay_out_of_web_build_context(self):
  rules=(ROOT/'web/.dockerignore').read_text().splitlines()
  for rule in ['**/.next-build-*','**/node_modules','.env*']:
   self.assertIn(rule,rules)
 def test_rollback_bundles_are_ignored_without_ignoring_source(self):
  self.assertIn('**/.next-build-*/',(ROOT/'.gitignore').read_text().splitlines())
  self.assertNotIn('/web/src/',(ROOT/'.gitignore').read_text().splitlines())
