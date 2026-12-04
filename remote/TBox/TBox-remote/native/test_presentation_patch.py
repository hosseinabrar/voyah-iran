import unittest,tempfile,struct
from pathlib import Path
from unicorn import Uc,UC_ARCH_ARM64,UC_MODE_ARM,UC_HOOK_INTR
from unicorn.arm64_const import *
from presentation_patch import patch,PROFILES
ROOT=Path(__file__).resolve().parents[5]
class GateTest(unittest.TestCase):
 def test_packets_registers_and_failure_open(self):
  sources={'2.0.7':ROOT/'work/tbox-signal-live-20261204/ivi-x','2.2.2':ROOT/'work/charge-live-20261127/ivi'}
  for version,path in sources.items():
   with tempfile.TemporaryDirectory() as work:data,hooks=patch(path.read_bytes(),version,work)
   for name,address in hooks.items():
    for result in (0,-2,-13):
     u=Uc(UC_ARCH_ARM64,UC_MODE_ARM);u.mem_map(0,0x100000);u.mem_write(0,data[:min(len(data),0x80000)])
     packet=b'\x11\x02\x04'+(b'\x02\x05' if name=='strength' else b'\x01\x0d\x02\x01')
     u.mem_write(0x90000,struct.pack('<QQ',0x90100,len(packet)));u.mem_write(0x90100,packet)
     regs=[UC_ARM64_REG_X0+i for i in range(29)]
     for i,r in enumerate(regs):u.reg_write(r,0x100+i)
     u.reg_write(regs[PROFILES[version]['reg']],0x90000);u.reg_write(UC_ARM64_REG_SP,0xf0000);u.reg_write(UC_ARM64_REG_LR,0x80000);u.reg_write(UC_ARM64_REG_NZCV,0xa0000000)
     before=[u.reg_read(r) for r in regs]
     def syscall(uc,n,_):
      self.assertEqual(uc.reg_read(UC_ARM64_REG_X8),48)
      uc.reg_write(UC_ARM64_REG_X0,result&((1<<64)-1))
     u.hook_add(UC_HOOK_INTR,syscall);u.emu_start(address,0x80000,count=150)
     wanted=bytearray(packet)
     if result==0:
      wanted[4]=0
      if name=='network':wanted[5]=0
     self.assertEqual(bytes(u.mem_read(0x90100,len(packet))),bytes(wanted))
     for i,r in enumerate(regs):self.assertEqual(u.reg_read(r),0x90000 if i==1 else before[i])
     self.assertEqual(u.reg_read(UC_ARM64_REG_SP),0xf0000);self.assertEqual(u.reg_read(UC_ARM64_REG_NZCV),0xa0000000)
if __name__=='__main__':unittest.main()
