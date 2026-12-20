"""Offline C-radio fix: use valid LTE anchor PLMN when NR PLMN is absent.
Only the OEM signal-information validation fallback changes. Network type,
signal strength, registration checks and all modem settings remain OEM.
"""
from pathlib import Path
import struct, io, subprocess, hashlib
from elftools.elf.elffile import ELFFile
SOURCE='053284b31f47e7616e1509c9afac28b7015aaa5698f12b8a5d9a2bd96d163f43'
RESULT='601446dc76b5c16fb7ecc6197095d7112abad53dd15f25cd8ea91c344b85a9ca'

def patch(data, work):
 if hashlib.sha256(data).hexdigest()!=SOURCE:
  raise ValueError('Unrecognized offline C radio source')
 e=ELFFile(io.BytesIO(data));segs=list(e.iter_segments());i,rx=next((i,s) for i,s in enumerate(segs) if s['p_type']=='PT_LOAD' and s['p_flags']==5);start=(rx['p_filesz']+15)&~15
 assert rx['p_offset']==rx['p_vaddr']==0
 asm=Path(work)/'radio-fallback.S';obj=asm.with_suffix('.o')
 asm.write_text('''.text
 cbnz w0,ok
 cmp w4,#4
 b.ne bad
 ldrb w0,[sp,#0x36d]
 cbz w0,bad
 ldrh w5,[sp,#0x374]
 ldrb w6,[sp,#0x376]
 and w0,w5,#0xff
 ubfx x5,x5,#8,#8
 cbz w0,bad
 ok: b accepted
 bad: b rejected
 ''')
 subprocess.run(['clang','-target','aarch64-linux-gnu','-c',str(asm),'-o',str(obj)],check=True)
 with obj.open('rb') as f:
  o=ELFFile(f);code=bytearray(o.get_section_by_name('.text').data());sym=o.get_section_by_name('.symtab')
  for r in o.get_section_by_name('.rela.text').iter_relocations():
   assert r['r_info_type']==282
   off=r['r_offset'];target={'accepted':0x3cd00,'rejected':0x3cd50}[sym.get_symbol(r['r_info_sym']).name]
   struct.pack_into('<I',code,off,0x14000000|(((target-start-off)//4)&0x3ffffff))
 limit=min(s['p_offset'] for s in segs if s['p_type']=='PT_LOAD' and s['p_offset']>start)
 assert start+len(code)<limit and not any(data[start:start+len(code)])
 b=bytearray(data);assert b[0x3ccfc:0x3cd00]==bytes.fromhex('a0020034');b[start:start+len(code)]=code
 struct.pack_into('<I',b,0x3ccfc,0x14000000|(((start-0x3ccfc)//4)&0x3ffffff))
 struct.pack_into('<QQ',b,e['e_phoff']+i*e['e_phentsize']+32,start+len(code),start+len(code))
 result=bytes(b)
 if hashlib.sha256(result).hexdigest()!=RESULT: raise ValueError("Radio fallback output mismatch")
 return result
