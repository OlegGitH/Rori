import gzip,os,subprocess,tempfile,unittest
from pathlib import Path
ROOT=Path(__file__).resolve().parents[2]
class RestoreSafety(unittest.TestCase):
 def setUp(self):
  self.temp=tempfile.TemporaryDirectory();self.root=Path(self.temp.name)
  for name in ['scripts','.backup','.paro','bin']:(self.root/name).mkdir()
  (self.root/'scripts/restore.sh').write_text((ROOT/'scripts/restore.sh').read_text())
  with gzip.open(self.root/'.backup/source.sql.gz','wb') as f:f.write(b'SELECT 1;\n')
  self.log=self.root/'calls'
  fake=self.root/'bin/docker';fake.write_text('''#!/bin/sh
printf '%s\\n' "$*" >> "$RESTORE_TEST_LOG"
case "$*" in
 'compose ps --status running --services') printf 'api\\npostgres\\n';;
 *'psql '*) cat >> "$RESTORE_TEST_LOG"; exit "${RESTORE_TEST_EXIT:-0}";;
esac
''');fake.chmod(0o700)
  self.env=dict(os.environ,PATH=str(self.root/'bin')+os.pathsep+os.environ['PATH'],RESTORE_TEST_LOG=str(self.log))
 def tearDown(self):self.temp.cleanup()
 def run_restore(self):return subprocess.run(['sh',str(self.root/'scripts/restore.sh'),'.backup/source.sql.gz'],env=self.env,capture_output=True,text=True)
 def test_native_writer_blocks_before_docker_or_sql(self):
  (self.root/'.paro/api.pid').write_text(str(os.getpid()))
  result=self.run_restore();self.assertEqual(result.returncode,2);self.assertIn('native api is still running',result.stderr);self.assertFalse(self.log.exists())
 def test_corrupt_archive_never_touches_the_database(self):
  (self.root/'.backup/source.sql.gz').write_bytes(b'not a gzip archive')
  self.assertNotEqual(self.run_restore().returncode,0);self.assertFalse(self.log.exists());self.assertEqual(list((self.root/'.backup').glob('.restore-*')),[])
 def test_sql_is_transactional_and_only_previously_running_services_restart(self):
  result=self.run_restore();self.assertEqual(result.returncode,0,result.stderr);calls=self.log.read_text();self.assertIn('--single-transaction',calls);self.assertIn('SELECT 1;',calls);self.assertIn('compose start api',calls);self.assertNotIn('compose start worker',calls)
 def test_failed_sql_is_not_reported_as_success(self):
  self.env['RESTORE_TEST_EXIT']='42';self.assertEqual(self.run_restore().returncode,42);self.assertIn('compose start api',self.log.read_text());self.assertEqual(list((self.root/'.backup').glob('.restore-*')),[])
