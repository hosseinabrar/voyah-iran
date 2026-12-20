"""Exercise the startup/install gate with both native and legacy output."""
from pathlib import Path
import subprocess,tempfile,unittest
SCRIPT=Path(__file__).resolve().parents[1]/'telemetry-payload/native-check.sh'
class NativeCheckTests(unittest.TestCase):
 def test_output_formats_and_fail_closed(self):
  for output,code,ok in [('VI_RESULT {"abi":"archive","status":"ready"}',0,True),('VI_RESULT {"status": "ready", "abi": "archive"}',0,True),('VI_RESULT {"status":"failed"}',0,False),('VI_RESULT {"status":"ready-ish"}',0,False),('VI_RESULT {"status":"ready"}',1,False),('diagnostic ready',0,False)]:
   with self.subTest(output=output,code=code),tempfile.TemporaryDirectory() as d:
    base=Path(d);(base/'bin').mkdir();helper=base/'bin/r4'
    helper.write_text("#!/bin/sh\nprintf '%s\\n' '"+output+"'\nexit "+str(code)+"\n");helper.chmod(0o700)
    script=SCRIPT.read_text().replace('BASE=/data/vi-remote','BASE='+d)
    (base/'native-ready').touch()
    r=subprocess.run(['sh','-c',script],capture_output=True)
    self.assertEqual(r.returncode==0,ok,r.stderr)
    self.assertEqual((base/'native-ready').exists(),ok)
if __name__=='__main__':unittest.main()
