import tempfile,unittest,subprocess
from pathlib import Path
from unittest.mock import patch
from lib.adb import Adb
from lib.common import Stop
from lib import mpu

class WindowsTransferTests(unittest.TestCase):
 def test_crlf_shell_normalized_but_original_preserved(self):
  with tempfile.TemporaryDirectory() as d:
   root=Path(d);source=root/'source.sh';source.write_bytes(b'#!/bin/sh\r\nset -eu\r\necho OK\r\n')
   a=Adb.__new__(Adb);a.log=type('Log',(),{'path':root})();seen=[]
   def command(args,timeout):
    p=Path(args[1]);seen.append(p)
    self.assertNotIn(b'\r',p.read_bytes())
    self.assertEqual(subprocess.check_output(['sh',str(p)]),b'OK\n')
   a.command=command;a.push(source,'/target/hold.sh')
   self.assertIn(b'\r',source.read_bytes());self.assertFalse(seen[0].exists())
 def test_binary_transfer_not_modified(self):
  a=Adb.__new__(Adb)
  with patch.object(a,'command') as command:
   a.push('image.bin','/images/image.bin')
   command.assert_called_once_with(['push','image.bin','/images/image.bin'],timeout=300)

class JobTests(unittest.TestCase):
 def test_outer_wrapper_records_early_shell_failure(self):
  with tempfile.TemporaryDirectory() as d,patch.object(mpu,'D',d):
   root=Path(d);(root/'flash-job.sh').write_bytes(b'#!/bin/sh\r\nset -eu\r\ntouch WRITE_STARTED\r\n')
   # Extract the exact wrapper from the launch command; run synchronously.
   import shlex
   wrapper=shlex.split(mpu.launch_job_command())[4]
   p=subprocess.run(['sh','-c',wrapper],capture_output=True,timeout=5)
   self.assertNotEqual(p.returncode,0)
   self.assertEqual((root/'job-exit').read_text().strip(),str(p.returncode))
   self.assertFalse((root/'WRITE_STARTED').exists())
 def test_early_failure_reported_without_waiting_timeout(self):
  class Device:
   def shell(self,code,log=False):
    if code.startswith('cat /proc'):return 'boot'
    if code.startswith('tail'):return 'set: invalid option'
    return '2'
  class Log:
   def say(self,s):pass
  with patch.object(mpu.time,'sleep') as sleep:
   with self.assertRaisesRegex(Stop,'invalid option'):mpu.wait_for_job(Device(),Log(),'boot')
   sleep.assert_called_once()
