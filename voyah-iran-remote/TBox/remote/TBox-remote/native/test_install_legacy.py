import pathlib, subprocess, tempfile, unittest

class LegacyUpgradeTest(unittest.TestCase):
 def test_version_probe_after_transfer_without_execute_permission(self):
  source=(pathlib.Path(__file__).resolve().parents[1]/'telemetry-payload/install.sh').read_text()
  block=source[source.index('chmod 700 ./r7'):source.index('case "$version" in')]
  with tempfile.TemporaryDirectory() as d:
   helper=pathlib.Path(d)/'r7';helper.write_text('#!/bin/sh\necho 2.2.2\n');helper.chmod(0o644)
   result=subprocess.run(['sh','-eu','-c','versions=unused\n'+block+'printf "%s" "$version"'],cwd=d,text=True,capture_output=True,check=True)
   self.assertEqual(result.stdout,'2.2.2')
   helper.write_text('#!/bin/sh\nexit 1\n')
   failed=subprocess.run(['sh','-eu','-c','versions=unused\n'+block],cwd=d,text=True,capture_output=True)
   self.assertNotEqual(failed.returncode,0)
   self.assertIn('ERROR: I103',failed.stdout)
 def test_only_known_legacy_files_and_backups_retired(self):
  source=(pathlib.Path(__file__).resolve().parents[1]/'telemetry-payload/install.sh').read_text()
  block=source[source.index("legacy_files="):source.index('step_error=\nvi_check_space')]
  with tempfile.TemporaryDirectory() as d:
   root=pathlib.Path(d); b=root/'bin';b.mkdir()
   for name,value in [('vns-control.py','legacy'),('vns-control.py.old','original'),('r1','native'),('r1.old','previous'),('r2.new','partial'),('vi-remote-agent.old','obsolete'),('unknown.old','keep'),('unknown.py','must-fail-inventory')]: (b/name).write_text(value)
   for _ in range(2): subprocess.run(['sh','-eu','-c','BASE="$1"; . "$2"; programs="r1 r2"; resources=\n'+block,'sh',d,str(pathlib.Path(__file__).resolve().parents[1]/'telemetry-payload/install-files.sh')],check=True)
   self.assertEqual((b/'vns-control.py').read_text(),'legacy')  # retained until successful cutover
   self.assertFalse((b/'vns-control.py.old').exists())
   for name in ('r1.old','r2.new','vi-remote-agent.old'):
    self.assertFalse((b/name).exists())
   self.assertEqual((b/'unknown.old').read_text(),'keep')
   self.assertEqual((b/'r1').read_text(),'native')
   self.assertEqual((b/'unknown.py').read_text(),'must-fail-inventory')
if __name__=='__main__': unittest.main()
