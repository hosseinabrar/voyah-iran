import hashlib,json,sys,tempfile,unittest,subprocess
from pathlib import Path
sys.path.insert(0,str(Path(__file__).resolve().parents[1]))
from lib.common import ROOT,Stop,parse_mtd,target_plan,firmware
from lib.mcu import blocks_from_backup
from lib.mpu import job_script,key_from_xml
class FlashTests(unittest.TestCase):
 @classmethod
 def setUpClass(cls):
  cls.m,cls.folder=firmware()
  cls.layout={}
  for i,x in enumerate(cls.m['mpu']):
   cls.layout[x['partition']]={'index':i+9,'size':256*1024*1024}
   cls.layout[x['partition']+'_b']={'index':i+20,'size':256*1024*1024}
  cls.layout['system']['index']=33;cls.layout['system_b']['index']=37
 def test_opposite_bank_a(self):
  bank,plan=target_plan(self.layout,37,self.m['mpu']);self.assertEqual(bank,0);self.assertTrue(all(not x['target'].endswith('_b') for x in plan))
 def test_opposite_bank_b(self):
  bank,plan=target_plan(self.layout,33,self.m['mpu']);self.assertEqual(bank,1);self.assertTrue(all(x['target'].endswith('_b') for x in plan))
 def test_unknown_root(self):
  with self.assertRaises(Stop):target_plan(self.layout,35,self.m['mpu'])
 def test_identity_write_rejected(self):
  bad=[dict(x) for x in self.m['mpu']];bad[0]['partition']='hsm_bl'
  with self.assertRaises(Stop):target_plan(self.layout,33,bad)
 def test_missing_image_rejected(self):
  with self.assertRaises(Stop):target_plan(self.layout,33,self.m['mpu'][:-1])
 def test_small_partition(self):
  layout={k:dict(v) for k,v in self.layout.items()};layout['appfwk_b']['size']=32
  with self.assertRaises(Stop):target_plan(layout,33,self.m['mpu'])
 def test_mcu_preserves_outside_images(self):
  base=bytes((i%251 for i in range(0x108000)));expected,blocks=blocks_from_backup(base,self.m['mcu'],self.folder)
  touched=set()
  for x in self.m['mcu']:
   off=int(x['address'],16)-0x10000000;touched.update(range(off,off+x['size']))
  self.assertTrue(all(expected[i]==base[i] for i in range(len(base)) if i not in touched))
  self.assertEqual([len(x[1]) for x in blocks],[0x8000,0x58000])
  for a,data in blocks:self.assertEqual(data,expected[a-0x10000000:a-0x10000000+len(data)])
 def test_changed_mcu_image_refused(self):
  bad=[dict(x) for x in self.m['mcu']];bad[0]['sha256']='0'*64
  with self.assertRaises(Stop):blocks_from_backup(bytes(0x108000),bad,self.folder)
 def test_mtd_parse(self):
  self.assertEqual(parse_mtd('mtd33: 05a00000 00040000 "system"')['system']['index'],33)
 def test_job_never_switches_bank(self):
  _,plan=target_plan(self.layout,33,self.m['mpu']);s=job_script(plan,33,'test-boot')
  self.assertNotIn('fotainfo',s);self.assertNotIn('reboot',s)
  self.assertEqual(s.count('mtdimg --flash'),14);self.assertEqual(s.count('mtdimg -n'),14)
  self.assertEqual(s.count('hold.sh check'),15)
  self.assertGreater(s.index('touch ALL_14_VERIFIED'),s.rindex('VERIFIED_appfwk_b'))
  with tempfile.NamedTemporaryFile(mode='w',suffix='.sh') as f:
   f.write(s);f.flush();subprocess.run(['sh','-n',f.name],check=True)
 def test_xml_key_consensus(self):
  import base64
  with tempfile.TemporaryDirectory() as d:
   paths=[Path(d)/str(i) for i in range(2)]
   for p in paths:p.write_text('<config><key name="Securitykey">'+base64.b64encode(b'a'*16).decode()+'</key></config>')
   self.assertEqual(key_from_xml(paths),b'a'*16)
   paths[1].write_text('<config><key name="Securitykey">'+base64.b64encode(b'b'*16).decode()+'</key></config>')
   with self.assertRaises(Stop):key_from_xml(paths)
 def test_single_xml_not_enough(self):
  with self.assertRaises(Stop):key_from_xml([])
 def test_launchers_match(self):
  for mode in ('mcu','mpu'):
   for ext in ('cmd','command'):self.assertIn('flash.py '+mode,(ROOT/('flash_'+mode+'.'+ext)).read_text())


# Flash sequencing exercised with an in-memory probe, never attached hardware.
from unittest.mock import patch
from lib import mcu
class FakeLog:
 def __init__(self,path):self.path=path;self.backup_path=path/'backup';self.state={};self.events=[]
 def say(self,s):self.events.append(s)
 def phase(self,s,**kw):self.state.update(status=s,**kw)
class FakeProbe:
 def __init__(self):self.begun=False;self.reset=False;self.pending=[];self.mem={a:bytes([i])*n for i,(_,a,n) in enumerate(mcu.REGIONS)};self.corrupt=False
 def JLINKARM_SetSpeed(self,n):pass
 def JLINKARM_BeginDownload(self,n):self.begun=True
 def JLINKARM_WriteMem(self,a,n,p):
  import ctypes
  self.pending.append((a,ctypes.string_at(p,n)));return n
 def JLINKARM_EndDownload(self):
  bank=bytearray(self.mem[0x10000000])
  for a,b in self.pending:bank[a-0x10000000:a-0x10000000+len(b)]=b
  if self.corrupt:bank[-1]^=1
  self.mem[0x10000000]=bytes(bank);return sum(len(b) for _,b in self.pending)
 def JLINKARM_Close(self):pass
 def JLINKARM_Open(self):return None
 def JLINKARM_SetResetType(self,x):pass
 def JLINKARM_Reset(self):self.reset=True;return 0
 def JLINKARM_Go(self):pass
 def JLINKARM_IsHalted(self):return 0
class FakeLink:
 fail_stable=False
 def __init__(self,j,log):self.j=j
 def select(self,*a,**kw):pass
 def identity(self,allow_reset=False):pass
 def prepare_program(self):pass
 def normalize_map(self):pass
 def restore_map(self):pass
 def stable100(self):
  if self.fail_stable:raise Stop('unstable')
 def voltage(self):return 3050
 def cmd(self,s):pass
 def read(self,a,n):
  for base,data in self.j.mem.items():
   if base<=a and a+n<=base+len(data):return data[a-base:a-base+n]
  raise Stop('unmapped fake memory')
class SequencingTests(unittest.TestCase):
 def test_explicit_skip_omits_timed_tests_but_verifies(self):
  manifest,folder=firmware();probe=FakeProbe()
  with tempfile.TemporaryDirectory() as d,patch.object(mcu,'ensure',return_value=probe),patch.object(mcu,'Link',FakeLink),patch.object(FakeLink,'stable100',side_effect=AssertionError('timed test called')),patch.object(mcu.time,'sleep'):
   mcu.flash(FakeLog(Path(d)),manifest,folder,read_test=False)
  self.assertTrue(probe.begun);self.assertTrue(probe.reset)
 def invoke(self,probe,unstable=False):
  manifest,folder=firmware()
  with tempfile.TemporaryDirectory() as d,patch.object(mcu,'ensure',return_value=probe),patch.object(mcu,'Link',FakeLink),patch.object(mcu.time,'sleep'):
   FakeLink.fail_stable=unstable
   try:mcu.flash(FakeLog(Path(d)),manifest,folder)
   finally:FakeLink.fail_stable=False
 def test_no_write_on_read_test_failure(self):
  p=FakeProbe()
  with self.assertRaises(Stop):self.invoke(p,True)
  self.assertFalse(p.begun);self.assertFalse(p.reset)
 def test_no_resume_on_verification_failure(self):
  p=FakeProbe();p.corrupt=True
  with self.assertRaises(Stop):self.invoke(p)
  self.assertTrue(p.begun);self.assertFalse(p.reset)
 def test_success_only_after_verification(self):
  p=FakeProbe();self.invoke(p);self.assertTrue(p.reset)

class MPUJobTests(unittest.TestCase):
 def exercise(self,corrupt=False):
  import os,time
  with tempfile.TemporaryDirectory() as d:
   root=Path(d);images=root/'images';images.mkdir();guard=root/'guard';guard.mkdir();bin=root/'bin';bin.mkdir()
   (guard/'heartbeat').write_text(str(int(time.time())))
   (root/'hold.sh').write_text('#!/bin/sh\nexit 0\n')
   plan=[]
   for i in range(14):
    b=bytes([i])*32;name='image%s.bin'%i;(images/name).write_bytes(b)
    plan.append(dict(target='part%s_b'%i,file=name,size=len(b),sha256=hashlib.sha256(b).hexdigest()))
   # Small fake flash backend: isolated ordinary files only, no /dev access.
   tool=bin/'mtdimg';tool.write_text('#!'+sys.executable+'\nimport sys,shutil\nfrom pathlib import Path\na=sys.argv[1:]\nif a[0]=="--flash":shutil.copyfile(a[2],"stored-"+a[1])\nelse:\n b=Path("stored-"+a[3]).read_bytes()\n if Path("corrupt").exists() and a[3]=="part5_b":b=b"x"+b[1:]\n Path(a[4]).write_bytes(b)\n');tool.chmod(0o755)
   checksum=bin/'sha256sum';checksum.write_text('#!'+sys.executable+'\nimport sys,hashlib\nfrom pathlib import Path\nprint(hashlib.sha256(Path(sys.argv[1]).read_bytes()).hexdigest()+"  "+sys.argv[1])\n');checksum.chmod(0o755)
   if corrupt:(root/'corrupt').touch()
   script=job_script(plan,33,'boot-test').replace('/mnt/ota/vi-c-flash',d).replace('/run/vi-c-flash-guard',str(guard)).replace('$(cat /proc/sys/kernel/random/boot_id)','boot-test').replace('$(cat /sys/class/ubi/ubi0/mtd_num)','33').replace('sleep 10','sleep 0.01')
   file=root/'job.sh';file.write_text(script)
   result=subprocess.run(['sh',str(file)],capture_output=True,timeout=30,env=dict(os.environ,PATH=str(bin)+os.pathsep+os.environ['PATH']))
   return result.returncode,(root/'ALL_14_VERIFIED').exists(),result.stdout.decode(),len(list(root.glob('stored-*')))
 def test_all_images_verified(self):
  code,verified,out,written=self.exercise();self.assertEqual(code,0);self.assertTrue(verified);self.assertEqual(written,14)
 def test_corrupt_readback_stops_remaining_writes(self):
  code,verified,out,written=self.exercise(True);self.assertNotEqual(code,0);self.assertFalse(verified);self.assertEqual(written,6)

from lib.backup import Backup,normalize_vin
class BackupTests(unittest.TestCase):
 def test_vin_validation(self):
  self.assertEqual(normalize_vin(' l1234567890123456 '),'L1234567890123456')
  for bad in ('','../other','A'*16,'I'*17,'Q'*17,'O'*17):
   with self.assertRaises(Stop):normalize_vin(bad)
 def test_original_compressed_once_and_corruption_detected(self):
  with tempfile.TemporaryDirectory() as d:
   store=Backup(d,'unit-a');store.bytes('nvram',b'a'*10000)
   file=Path(d)/'nvram.private.gz';before=file.read_bytes()
   store.bytes('nvram',b'b'*10000);self.assertEqual(file.read_bytes(),before)
   self.assertLess(file.stat().st_size,1000)
   file.write_bytes(before[:-1]+b'x')
   with self.assertRaises(Stop):store.existing('nvram')
 def test_same_vin_cannot_mix_mpu_identity(self):
  with tempfile.TemporaryDirectory() as d:
   Backup(d,'unit-a')
   with self.assertRaises(Stop):Backup(d,'unit-b')
 def test_only_identity_partitions(self):
  from lib.mpu import IDENTITY
  self.assertEqual(set(IDENTITY),{'nvdata','nvram','protect','protect_b','secdata','rawpersist'})


class FirmwareIdentityOriginalTests(unittest.TestCase):
 def test_masked_c_uses_original(self):
  from lib.mpu import firmware_identity
  xml='<versions><Item name="OEM_Software_Version" value="H97X3630812AF"/><Item name="TBOX_Software_Version" value="2.0.7"/><Item name="OEM_Software_Version_orig" value="H97C3630812BP"/><Item name="TBOX_Software_Version_orig" value="2.2.2"/></versions>'
  self.assertEqual(firmware_identity(xml),('H97C3630812BP','2.2.2'))
 def test_unmasked_x_fallback(self):
  from lib.mpu import firmware_identity
  self.assertEqual(firmware_identity('<versions><Item name="OEM_Software_Version" value="H97X3630812AF"/><Item name="TBOX_Software_Version" value="2.0.7"/></versions>'),('H97X3630812AF','2.0.7'))

if __name__=='__main__':unittest.main()

class BCMBackupGateTests(unittest.TestCase):
 def test_valid_backup_and_invalid_inputs(self):
  from lib.mpu import validate_bcm_backup
  with tempfile.TemporaryDirectory() as d:
   p=Path(d)/'bcm.private.bin'
   with self.assertRaises(Stop):validate_bcm_backup(p)
   for data in (b'',bytes(16),b'x'*15,b'x'*17,b'\xff'*16):
    p.write_bytes(data)
    with self.assertRaises(Stop):validate_bcm_backup(p)
   p.write_bytes(b'a'*16);self.assertEqual(validate_bcm_backup(p),b'a'*16)

class StableDeviceIdentityTests(unittest.TestCase):
 def test_valid_and_invalid_cid(self):
  from lib.mpu import device_identity
  from unittest.mock import Mock
  a=Mock()
  a.shell.return_value='13'+'ab'*15
  self.assertEqual(device_identity(a),'emmc:'+'13'+'ab'*15)
  for value in ('','0'*32,'g'*32,'ab'*15):
   a.shell.return_value=value
   with self.assertRaises(Stop):device_identity(a)
 def test_bad_runtime_never_uploaded(self):
  from lib.mpu import prepare_python
  from unittest.mock import Mock,patch
  a=Mock()
  with tempfile.TemporaryDirectory() as d,patch('lib.mpu.ROOT',Path(d)):
   with self.assertRaises(Stop):prepare_python(a,upload=True)
   a.push.assert_not_called()
