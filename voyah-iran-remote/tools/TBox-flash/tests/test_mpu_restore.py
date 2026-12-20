import hashlib,tempfile,unittest
from pathlib import Path
from lib.mpu import restore_bcm
from lib.common import Stop
from test_flash import FakeLog

class KeyDevice:
 def __init__(self,key,status='ready',current=None):
  self.key=key;self.current=key if current is None else current;self.status=status;self.events=[];self.probes=0;self.probe_failures=0
 def shell(self,code,**kw):
  if code.startswith('sha256sum '):return hashlib.sha256(self.key).hexdigest()+' file'
  if code.endswith('key.py probe'):
   self.probes+=1
   if self.probes<=self.probe_failures:raise Stop('VNS session unavailable')
   return 'VI_RESULT {"status":"ready"}'
  if code.endswith('key.py restore'):
   self.events.append('restore');return 'VI_RESULT {"status":"'+self.status+'"}'
  if code.endswith('key.py read'):self.events.append('fresh-read');return 'VI_RESULT {"status":"ready"}'
  raise AssertionError(code)
 def pull(self,remote,local):self.events.append('pull');local.write_bytes(self.current)

class RestoreTests(unittest.TestCase):
 def run_case(self,device):
  with tempfile.TemporaryDirectory() as d:
   root=Path(d);original=root/'original';original.write_bytes(b'a'*16)
   try:restore_bcm(device,original,FakeLog(root))
   finally:self.assertFalse((root/'bcm-readback.private.bin').exists())
 def test_success_requires_independent_read(self):
  device=KeyDevice(b'a'*16);self.run_case(device)
  self.assertEqual(device.events,['restore','fresh-read','pull'])
 def test_wrong_payload_never_writes(self):
  device=KeyDevice(b'b'*16)
  with self.assertRaises(Stop):self.run_case(device)
  self.assertEqual(device.events,[])
 def test_failed_restore_is_not_success(self):
  device=KeyDevice(b'a'*16,status='failed')
  with self.assertRaises(Stop):self.run_case(device)
  self.assertEqual(device.events,['restore'])
 def test_ack_without_matching_readback_is_failure(self):
  device=KeyDevice(b'a'*16,current=b'b'*16)
  with self.assertRaises(Stop):self.run_case(device)

 def test_late_service_retries_only_readiness(self):
  from unittest.mock import patch
  device=KeyDevice(b'a'*16);device.probe_failures=2
  with patch('lib.mpu.time.sleep'):self.run_case(device)
  self.assertEqual(device.probes,3)
  self.assertEqual(device.events,['restore','fresh-read','pull'])
 def test_unavailable_service_never_restores(self):
  from unittest.mock import patch
  device=KeyDevice(b'a'*16);device.probe_failures=100
  with patch('lib.mpu.time.monotonic',side_effect=[0,61]):
   with self.assertRaises(Stop):self.run_case(device)
  self.assertEqual(device.events,[])
