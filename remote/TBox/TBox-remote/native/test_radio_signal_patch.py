"""Execute the actual AArch64 fallback offline; never connects to a vehicle."""
import tempfile, unittest, struct
from pathlib import Path
from radio_signal_patch import patch, SOURCE, RESULT
from sms_patch import patch as sms_patch
import hashlib
try:
 from unicorn import Uc, UC_ARCH_ARM64, UC_MODE_ARM, UC_HOOK_CODE
 from unicorn.arm64_const import UC_ARM64_REG_SP, UC_ARM64_REG_X0, UC_ARM64_REG_X4, UC_ARM64_REG_X5, UC_ARM64_REG_X6
except ImportError:
 Uc=None

class RadioSignalTests(unittest.TestCase):
 @classmethod
 def setUpClass(cls):
  source=Path(__file__).resolve().parents[1]/'build-inputs/sources/tbox-install-inputs/c-2.2.2/rild'
  if not source.exists(): raise unittest.SkipTest('Private firmware input unavailable')
  cls.source=sms_patch(source.read_bytes())
  with tempfile.TemporaryDirectory() as work: cls.output=patch(cls.source,work)
 def test_exact_input_and_output(self):
  self.assertEqual(hashlib.sha256(self.source).hexdigest(),SOURCE)
  self.assertEqual(hashlib.sha256(self.output).hexdigest(),RESULT)
  self.assertEqual(len(self.source),len(self.output))
  with tempfile.TemporaryDirectory() as work:
   with self.assertRaises(ValueError): patch(self.source[:-1]+bytes([self.source[-1]^1]),work)
 @unittest.skipIf(Uc is None,'unicorn emulator unavailable')
 def test_real_machine_code_paths(self):
  # Existing NR PLMN; valid LTE anchor; invalid/missing anchors; other RATs.
  for rat,nr,valid,lte,accepted in [(4,0x34,0,0,True),(4,0,3,0xf234,True),(4,0,0,0xf234,False),(4,0,1,0,False),(3,0,1,0xf234,False),(3,0x34,0,0,True)]:
   with self.subTest(rat=rat,nr=nr,valid=valid,lte=lte):
    u=Uc(UC_ARCH_ARM64,UC_MODE_ARM);u.mem_map(0,0x100000);u.mem_write(0,self.output[:0x60000])
    sp=0x80000;u.reg_write(UC_ARM64_REG_SP,sp);u.reg_write(UC_ARM64_REG_X0,nr);u.reg_write(UC_ARM64_REG_X4,rat)
    u.mem_write(sp+0x36d,bytes([valid]));u.mem_write(sp+0x374,struct.pack('<HB',lte,0x53))
    reached=[]
    def stop(uc,address,size,data):
     if address in (0x3cd00,0x3cd50): reached.append(address);uc.emu_stop()
    u.hook_add(UC_HOOK_CODE,stop);u.emu_start(0x3ccfc,0,count=30)
    self.assertEqual(reached,[0x3cd00 if accepted else 0x3cd50])
    self.assertEqual(u.reg_read(UC_ARM64_REG_X4),rat)
    self.assertEqual(u.reg_read(UC_ARM64_REG_SP),sp)
    if accepted and not nr:
     self.assertEqual(u.reg_read(UC_ARM64_REG_X5),0xf2)
     self.assertEqual(u.reg_read(UC_ARM64_REG_X6),0x53)
if __name__=='__main__':unittest.main()
