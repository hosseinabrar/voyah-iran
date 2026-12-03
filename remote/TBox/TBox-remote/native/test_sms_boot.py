import os
from pathlib import Path
import subprocess
import tempfile
import unittest
ROOT=Path(__file__).resolve().parents[1]
class SMSBootTest(unittest.TestCase):
 def exercise(self,bus_fail=False,helper_fail=False):
  with tempfile.TemporaryDirectory(dir=ROOT/'native') as directory:
   b=Path(directory);(b/'bin').mkdir()
   script=(ROOT/'telemetry-payload/run-service').read_text().replace('/data/vi-remote',str(b))
   (b/'run').write_text(script)
   (b/'bin/oem-env.sh').write_text(':\n')
   commands={'sleep':':','busctl':"n=$(cat \"$TEST_ROOT/bus-count\" 2>/dev/null || echo 0); n=$((n+1)); echo $n > \"$TEST_ROOT/bus-count\"; "+('exit 1' if bus_fail else '[ "$n" -ge 3 ]'), 'r5':"n=$(cat \"$TEST_ROOT/helper-count\" 2>/dev/null || echo 0); n=$((n+1)); echo $n > \"$TEST_ROOT/helper-count\"; "+('exit 1' if helper_fail else '[ "$n" -ge 2 ]')}
   for name,body in commands.items():
    p=b/'bin'/name;p.write_text('#!/bin/sh\n'+body+'\n');p.chmod(0o700)
   r=subprocess.run(['/bin/sh',str(b/'run'),'sms'],env=dict(os.environ,PATH=str(b/'bin')+':'+os.environ['PATH'],TEST_ROOT=str(b)),capture_output=True,timeout=10)
   self.assertEqual(r.returncode==0,not bus_fail and not helper_fail)
   if bus_fail:self.assertFalse((b/'helper-count').exists())
   else:self.assertEqual((b/'helper-count').read_text().strip(),'3' if helper_fail else '2')
 def test_late_bus_and_transient_initialization(self):self.exercise()
 def test_no_bus_is_bounded(self):self.exercise(bus_fail=True)
 def test_persistent_failure_is_bounded(self):self.exercise(helper_fail=True)
if __name__=='__main__':unittest.main()
