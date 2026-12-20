import ctypes as C
import os,tempfile,unittest
from pathlib import Path
from unittest.mock import patch
from lib.common import Stop
from lib.jlink_setup import locate,ensure
from lib.mcu import Link,validate_map,REGIONS

class SetupTests(unittest.TestCase):
 def test_custom_vendor_directory(self):
  with tempfile.TemporaryDirectory() as d,patch.dict(os.environ,{'JLINK_PATH':d}):
   name='JLink_x64.dll' if os.name=='nt' else 'libjlinkarm.dylib'
   p=Path(d)/name;p.touch();self.assertIn(p,locate())
 def test_html_response_never_executed(self):
  from io import BytesIO
  class Response(BytesIO):headers={'Content-Type':'text/html'}
  class Log:
   def say(self,s):pass
  with tempfile.TemporaryDirectory() as d,patch('lib.jlink_setup.ROOT',Path(d)),patch('lib.jlink_setup.locate',return_value=[]),patch('lib.jlink_setup.urllib.request.urlopen',return_value=Response(b'<html>')),patch('lib.jlink_setup.run') as run:
   with self.assertRaisesRegex(Stop,'download/license'):ensure(Log())
   run.assert_not_called();self.assertEqual(list((Path(d)/'.cache').iterdir()),[])

class MapTests(unittest.TestCase):
 def test_only_audited_maps(self):
  for v in (0x511001,0x511101):self.assertEqual(validate_map(v),v)
  for v in (0,0x110000,0x513001,0x511201):
   with self.assertRaises(Stop):validate_map(v)
 def test_work_backup_covers_entire_single_bank(self):
  self.assertEqual([x for x in REGIONS if x[0].startswith('work')],[('work',0x14000000,0x20000)])
 def test_mapping_b_swaps_and_restores_without_flash(self):
  class Probe:
   value=0x511101
   def JLINKARM_IsHalted(self):return 1
   def JLINKARM_WriteMem(self,a,n,p):
    if a==0x40240000:self.value=C.cast(p,C.POINTER(C.c_uint32)).contents.value
    elif a!=0x40240008:raise AssertionError('unexpected memory write')
    return n
  class Log:
   def say(self,s):pass
  link=Link.__new__(Link);link.j=Probe();link.log=Log()
  link.word=lambda a: link.j.value if a==0x40240000 else 0
  link.read=lambda a,n: bytes([1 if (a==0x10000000)==(link.j.value==0x511001) else 2])*n
  link.normalize_map();self.assertEqual(link.j.value,0x511001)
  link.restore_map();self.assertEqual(link.j.value,0x511101)

class LoaderPreparationTests(unittest.TestCase):
 def test_reset_halt_then_map_without_flash(self):
  class Probe:
   def __init__(self):self.reset_type=None
   def JLINKARM_SetResetType(self,value):self.reset_type=value
   def JLINKARM_Reset(self):return 0
   def JLINKARM_IsHalted(self):return 1
  class Log:
   def say(self,s):pass
  link=Link.__new__(Link);link.j=Probe();link.log=Log()
  with patch.object(link,'word',side_effect=[0x511101,0x110000]),patch.object(link,'set_map') as mapping:
   link.prepare_program()
   self.assertEqual(link.j.reset_type,8)
   self.assertEqual(link.original_map,0x511101)
   mapping.assert_called_once_with(0x511001,allow_reset=True)
 def test_wrong_reset_state_never_remaps(self):
  class Probe:
   def JLINKARM_SetResetType(self,value):pass
   def JLINKARM_Reset(self):return 0
   def JLINKARM_IsHalted(self):return 0
  class Log:
   def say(self,s):pass
  link=Link.__new__(Link);link.j=Probe();link.log=Log()
  with patch.object(link,'word',return_value=0x511101),patch.object(link,'set_map') as mapping:
   with self.assertRaises(Stop):link.prepare_program()
   mapping.assert_not_called()

class RecoveryTests(unittest.TestCase):
 def test_partial_erase_skipped_only_in_target_sectors(self):
  from lib.mcu import read_saved_region,validate_saved_region
  saved=b'x'*64;blocks=[(0x10000000,b'y'*8),(0x10000020,b'y'*16)]
  class Reader:
   def __init__(self):self.calls=[]
   def read(self,a,n):
    self.calls.append((a,n));return b'x'*n
  r=Reader();actual=read_saved_region(r,0x10000000,saved,'code0',blocks,True)
  self.assertEqual(r.calls,[(0x10000008,24),(0x10000030,16)])
  validate_saved_region(actual,saved,'code0',blocks,True)
  bad=bytearray(actual);bad[20]=0
  with self.assertRaises(Stop):validate_saved_region(bad,saved,'code0',blocks,True)
 def test_identity_and_other_bank_never_relaxed(self):
  from lib.mcu import validate_saved_region
  for region in ('nar','toc2','user_sflash','protection','code1'):
   with self.assertRaises(Stop):validate_saved_region(b'a'*8,b'b'*8,region,[(0x10000000,b'c'*8)],True)
 def test_normal_flash_requires_exact_backup(self):
  from lib.mcu import validate_saved_region
  with self.assertRaises(Stop):validate_saved_region(b'a'*8,b'b'*8,'code0',[(0x10000000,b'c'*8)],False)

class WindowsLoaderTests(unittest.TestCase):
 def test_directory_handle_lives_with_library(self):
  from lib.jlink_setup import load_library
  from unittest.mock import Mock
  handle=Mock();library=Mock()
  with patch('lib.jlink_setup.os.add_dll_directory',create=True,return_value=handle),patch('lib.jlink_setup.ctypes.CDLL',return_value=library):
   self.assertIs(load_library(Path('vendor/JLink_x64.dll'),windows=True),library)
   self.assertIs(library._dll_directory_handle,handle);handle.close.assert_not_called()
 def test_failed_load_closes_directory_handle(self):
  from lib.jlink_setup import load_library
  from unittest.mock import Mock
  handle=Mock()
  with patch('lib.jlink_setup.os.add_dll_directory',create=True,return_value=handle),patch('lib.jlink_setup.ctypes.CDLL',side_effect=OSError('bad dll')):
   with self.assertRaises(OSError):load_library(Path('vendor/JLink_x64.dll'),windows=True)
   handle.close.assert_called_once()
 def test_explicit_version_beats_other_installations(self):
  from lib.jlink_setup import ordered_paths
  with tempfile.TemporaryDirectory() as d,patch.dict(os.environ,{'JLINK_PATH':d}):
   preferred=Path(d)/'JLink_x64.dll'
   self.assertEqual(ordered_paths([Path('/zzz/vendor/JLink_x64.dll'),preferred])[0],preferred)
