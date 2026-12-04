import pathlib, subprocess, tempfile, unittest

class LegacyUpgradeTest(unittest.TestCase):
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
