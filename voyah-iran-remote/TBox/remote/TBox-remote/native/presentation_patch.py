"""Offline-only IVI packet presentation gate. Never changes modem state."""
from pathlib import Path
import hashlib, io, struct, subprocess, tempfile
from elftools.elf.elffile import ELFFile
PROFILES = {
 '2.0.7': dict(hash='816ab4c3ff5b5aee37b7489795b7533b6ac195d2e014df2193eb3ce3bba0de91', strength=0x18bc4, network=0x18da8, reg=20),
 '2.2.2': dict(hash='2bf6596b8a53b1b09236de8b9cd2adee45403fdc5784c07cba1962189812c193', strength=0x15604, network=0x156bc, reg=19, cyclic_strength=0x16ce4, cyclic_network=0x16ca4),
}
MARKER='/run/vi-r8-off'
def patch(data, version, work):
 p=PROFILES[version]
 if hashlib.sha256(data).hexdigest()!=p['hash']: raise ValueError('Unrecognized offline IVI source')
 elf=ELFFile(io.BytesIO(data)); segments=list(elf.iter_segments())
 index,rx=next((i,s) for i,s in enumerate(segments) if s['p_type']=='PT_LOAD' and s['p_flags']==5)
 assert rx['p_offset']==rx['p_vaddr']==0 and rx['p_filesz']==rx['p_memsz']
 start=(rx['p_filesz']+15)&~15
 limit=min(s['p_offset'] for s in segments if s['p_type']=='PT_LOAD' and s['p_offset']>start)
 text='.text\n'
 for label,offset in [('strength',4),('network',4)]:
  # Called only after OEM packet construction. Preserve every touched register,
  # flags and the original mov x1,packet; no libc calls or C++ stack frames.
  text+=f'''.global {label}
{label}:
sub sp,sp,#80
stp x0,x1,[sp]
stp x2,x3,[sp,#16]
stp x8,x9,[sp,#32]
stp x10,x30,[sp,#48]
mrs x9,nzcv
str x9,[sp,#64]
mov x0,#-100
adr x1,path
mov x2,#0
mov x3,#0
mov x8,#48
svc #0
cbnz x0,{label}_done
ldr x9,[x{p['reg']},#8]
cmp x9,#{5 if label=='strength' else 7}
b.ne {label}_done
ldr x9,[x{p['reg']}]
strb wzr,[x9,#{offset}]
'''
  if label=='network': text+='strb wzr,[x9,#5]\n' # no-service; SIM presence remains OEM
  text+=f'''{label}_done:
ldr x9,[sp,#64]
msr nzcv,x9
ldp x0,x1,[sp]
ldp x2,x3,[sp,#16]
ldp x8,x9,[sp,#32]
ldp x10,x30,[sp,#48]
add sp,sp,#80
mov x1,x{p['reg']}
ret
'''
 text+=f'path: .asciz "{MARKER}"\n'
 work=Path(work);work.mkdir(parents=True,exist_ok=True)
 asm=work/(version+'.S');obj=work/(version+'.o');asm.write_text(text)
 subprocess.run(['clang','-target','aarch64-linux-gnu','-c',str(asm),'-o',str(obj)],check=True)
 with obj.open('rb') as f:
  e=ELFFile(f);code=e.get_section_by_name('.text').data()
  assert e.get_section_by_name('.rela.text') is None
  symbols={s.name:s['st_value'] for s in e.get_section_by_name('.symtab').iter_symbols()}
 assert start+len(code)<limit and not any(data[start:start+len(code)])
 out=bytearray(data);out[start:start+len(code)]=code
 expected=0xaa0003e1|(p['reg']<<16) # mov x1,x19/x20
 for label in ('strength','network'):
  for address in [p[label]] + ([p['cyclic_'+label]] if 'cyclic_'+label in p else []):
   assert struct.unpack_from('<I',out,address)[0]==expected
   struct.pack_into('<I',out,address,0x94000000|(((start+symbols[label]-address)//4)&0x3ffffff))
 ph=elf['e_phoff']+index*elf['e_phentsize']
 struct.pack_into('<QQ',out,ph+32,start+len(code),start+len(code))
 return bytes(out),{label:start+symbols[label] for label in ('strength','network')}
