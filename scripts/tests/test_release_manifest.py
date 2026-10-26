import importlib.util
from pathlib import Path
import subprocess
import tempfile
import unittest
spec=importlib.util.spec_from_file_location('release_manifest',Path(__file__).parents[1]/'release_manifest.py');module=importlib.util.module_from_spec(spec);spec.loader.exec_module(module)
class ReleaseManifestTests(unittest.TestCase):
 def test_frozen_revision_and_schema_reject_dirty_source(self):
  with tempfile.TemporaryDirectory() as directory:
   root=Path(directory);migration=root/'internal/state/migrations';migration.mkdir(parents=True);(migration/'00041_fixture.sql').write_text('-- fixture\n')
   for args in [['init','-q'],['add','.'],['-c','user.name=Fixture','-c','user.email=fixture@localhost','commit','-qm','fixture']]:subprocess.run(['git',*args],cwd=root,check=True,stdout=subprocess.DEVNULL)
   result=module.manifest(root);self.assertEqual(result['schema_version'],41);self.assertEqual(len(result['source_tree']),40);self.assertFalse(result['release_certified']);self.assertEqual(len(result['migrations'][0]['sha256']),64)
   (root/'unreviewed.txt').write_text('uncommitted change')
   with self.assertRaises(ValueError):module.manifest(root)
if __name__=='__main__':unittest.main()
