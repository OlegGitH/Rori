import importlib.util
from pathlib import Path
import unittest
spec=importlib.util.spec_from_file_location('quality',Path(__file__).parents[1]/'check_quality.py');m=importlib.util.module_from_spec(spec);spec.loader.exec_module(m)
class QualityGateTests(unittest.TestCase):
 def test_missing_and_undercovered_go_packages_fail(self):
  self.assertTrue(m.check_go('mode: set\n'))
  profile='mode: set\n'+'\n'.join('paro/'+p+'/file.go:1.1,2.2 10 1' for p in ['cmd/jarvisd','internal/durable','internal/identity','internal/egress','internal/ratelimit','internal/providercontrol','internal/redisconfig','internal/databaseconfig'])
  self.assertEqual(m.check_go(profile),[]);self.assertTrue(m.check_go(profile.replace('10 1','10 0')))
 def test_other_packages_cannot_hide_undercovered_network_guard(self):
  packages=['cmd/jarvisd','internal/durable','internal/identity','internal/egress','internal/ratelimit','internal/providercontrol','internal/redisconfig','internal/databaseconfig']
  profile='mode: set\n'+'\n'.join('paro/'+p+'/file.go:1.1,2.2 10 '+('0' if p=='internal/egress' else '1') for p in packages)
  self.assertTrue(any('internal/egress' in error for error in m.check_go(profile)))
 def test_high_service_only_coverage_cannot_claim_whole_web(self):
  summary={'total':{name:{'pct':100} for name in ['statements','branches','functions']},'/repo/src/services/api.ts':{}}
  self.assertTrue(m.check_web(summary))
  for area in ['features','hooks','stores','lib']:summary['/repo/src/'+area+'/fixture.ts']={}
  self.assertEqual(m.check_web(summary),[]);summary['total']['branches']['pct']=74;self.assertTrue(m.check_web(summary))
if __name__=='__main__':unittest.main()
