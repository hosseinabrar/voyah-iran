"""The signed package installs the native helper, never loose command sources."""
from pathlib import Path
import re, unittest
class InstalledRuntime(unittest.TestCase):
 def test_runtime_contract(self):
  payload=Path(__file__).resolve().parents[1]/'telemetry-payload'
  script=(payload/'install.sh').read_text()
  files=re.search(r"^programs='([^']+)'",script,re.M).group(1).split()
  self.assertIn('for f in $programs; do\n vi_replace',script)
  self.assertLess(script.index('vi_check_space "$CODE"'),script.index('for f in $programs'))
  self.assertIn('r7',files)
  self.assertFalse(any(n.endswith('.py') or n=='control-plans.json' for n in files))
  self.assertIn('"$BASE/bin/r5" r00',script)
  self.assertIn('exec /data/vi-remote/bin/r7 "$@"',(payload/'python-runtime').read_text())

 def test_no_interpreter_dependency(self):
  box=Path(__file__).resolve().parents[1]
  build=(box/'build-release.py').read_text()
  payload=build.split('PAYLOAD = """',1)[1].split('"""',1)[0].split()
  self.assertNotIn('python-runtime.tar.gz',payload)
  self.assertIn("'telemetry-native'",build)
  self.assertNotIn("'telemetry-runtime'",build)
  self.assertNotIn('tar -xzf python-runtime.tar.gz',(box/'telemetry-payload/install.sh').read_text())
