import tempfile,unittest,gzip
from pathlib import Path
from unittest.mock import patch
from lib import mcu
from lib.common import firmware,Stop
from test_flash import FakeLog,FakeProbe,FakeLink

class SavedLink(FakeLink):
 def word(self,a):return 0x511001
 def set_map(self,value):raise AssertionError('unexpected remap')

class SeparateTests(unittest.TestCase):
 def context(self,probe):
  from contextlib import ExitStack
  stack=ExitStack()
  stack.enter_context(patch.object(mcu,'ensure',return_value=probe))
  stack.enter_context(patch.object(mcu,'Link',SavedLink))
  stack.enter_context(patch.object(mcu.time,'sleep'))
  return stack
 def test_backup_then_new_session_flash(self):
  manifest,folder=firmware();probe=FakeProbe()
  with tempfile.TemporaryDirectory() as d,self.context(probe):
   log=FakeLog(Path(d));mcu.backup_only(log,manifest)
   self.assertFalse(probe.begun);self.assertFalse(probe.reset)
   self.assertEqual(log.state['status'],'backup-complete')
   # A fresh host session loads only the completed on-disk snapshot.
   with patch.object(SavedLink,'stable100',side_effect=AssertionError('timed test')):
    mcu.flash(FakeLog(Path(d)),manifest,folder,read_test=False,saved_backup=True)
   self.assertTrue(probe.begun);self.assertTrue(probe.reset)
 def test_no_backup_never_opens_probe(self):
  manifest,folder=firmware()
  with tempfile.TemporaryDirectory() as d,patch.object(mcu,'ensure') as opened:
   with self.assertRaises(Stop):mcu.flash(FakeLog(Path(d)),manifest,folder,False,True)
   opened.assert_not_called()
 def test_different_device_no_flash(self):
  manifest,folder=firmware();probe=FakeProbe()
  with tempfile.TemporaryDirectory() as d,self.context(probe):
   log=FakeLog(Path(d));mcu.backup_only(log,manifest)
   probe.mem[0x17000800]=b'x'*0x800
   with self.assertRaisesRegex(Stop,'differs'):mcu.flash(log,manifest,folder,False,True)
   self.assertFalse(probe.begun)
 def test_corrupt_backup_no_probe(self):
  manifest,folder=firmware();probe=FakeProbe()
  with tempfile.TemporaryDirectory() as d,self.context(probe):
   log=FakeLog(Path(d));mcu.backup_only(log,manifest)
   (log.backup_path/'mcu-session/code0.private.gz').write_bytes(b'bad')
   with patch.object(mcu,'ensure') as opened:
    with self.assertRaises(Stop):mcu.flash(log,manifest,folder,False,True)
    opened.assert_not_called()
 def test_interrupted_backup_not_usable(self):
  manifest,folder=firmware();probe=FakeProbe()
  with tempfile.TemporaryDirectory() as d,self.context(probe):
   log=FakeLog(Path(d))
   with patch.object(SavedLink,'read',side_effect=Stop('disconnect')):
    with self.assertRaises(Stop):mcu.backup_only(log,manifest)
   with self.assertRaises(Stop):mcu.load_snapshot(log,manifest)
   self.assertFalse(probe.begun)

 def test_work_changes_are_not_read_or_written(self):
  manifest,folder=firmware();probe=FakeProbe()
  original_read=SavedLink.read
  def guarded_read(link,address,size):
   if 0x14000000<=address<0x14020000:raise AssertionError('Work read is not a trusted backup')
   return original_read(link,address,size)
  with tempfile.TemporaryDirectory() as d,self.context(probe),patch.object(SavedLink,'read',guarded_read):
   log=FakeLog(Path(d));mcu.backup_only(log,manifest)
   probe.mem[0x14000000]=b'x'*0x20000
   mcu.flash(log,manifest,folder,False,True)
   self.assertTrue(probe.reset)
   self.assertEqual(probe.mem[0x14000000],b'x'*0x20000)
   self.assertTrue(all(0x10000000<=a<0x10108000 for a,b in probe.pending))

 def test_recover_unreadable_target_preserves_identity(self):
  manifest,folder=firmware();probe=FakeProbe();read=SavedLink.read
  with tempfile.TemporaryDirectory() as d,self.context(probe):
   log=FakeLog(Path(d));mcu.backup_only(log,manifest)
   before=dict(probe.mem)
   bank=bytearray(probe.mem[0x10000000]);bank[:0x8000]=b'\xff'*0x8000;probe.mem[0x10000000]=bytes(bank)
   def guarded(link,a,n):
    if not probe.begun and a<0x10030000 and a+n>0x10028000:raise Stop('target ECC unreadable')
    return read(link,a,n)
   with patch.object(SavedLink,'read',guarded):mcu.flash(log,manifest,folder,False,True,recovery=True)
   self.assertEqual(log.state['status'],'success')
   for name,a,n in mcu.FLASH_REGIONS:
    if name!='code0':self.assertEqual(probe.mem[a],before[a])
