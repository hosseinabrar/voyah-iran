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
 def test_only_known_legacy_files_retired_and_original_retained(self):
  source=(pathlib.Path(__file__).resolve().parents[1]/'telemetry-payload/install.sh').read_text()
  block=source[source.index('for legacy in '):source.index('vi_replace manifest.json')]
  with tempfile.TemporaryDirectory() as d:
   root=pathlib.Path(d); b=root/'bin';b.mkdir()
   for name,value in [('vns-control.py','legacy'),('vns-control.py.old','original'),('r1','native'),('unknown.py','must-fail-inventory')]: (b/name).write_text(value)
   for _ in range(2): subprocess.run(['sh','-eu','-c','BASE="$1"\n'+block,'sh',d],check=True)
   self.assertFalse((b/'vns-control.py').exists())
   self.assertEqual((b/'vns-control.py.old').read_text(),'original')
   self.assertEqual((b/'r1').read_text(),'native')
   self.assertEqual((b/'unknown.py').read_text(),'must-fail-inventory')
if __name__=='__main__': unittest.main()
