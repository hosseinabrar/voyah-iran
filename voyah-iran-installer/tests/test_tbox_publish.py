import importlib.util,json,os,tempfile,unittest,zipfile,subprocess
from pathlib import Path
from unittest.mock import patch
ROOT=Path(__file__).resolve().parents[2]
def module(name,path):
 spec=importlib.util.spec_from_file_location(name,path);m=importlib.util.module_from_spec(spec);spec.loader.exec_module(m);return m
p=module('prepare',ROOT/'voyah-iran-installer/build/prepare-tbox.py')
b=module('release',ROOT/'voyah-iran-remote/TBox/remote/TBox-remote/build-release.py')
class PublishTests(unittest.TestCase):
 def test_android_and_installer_use_same_release_bundle(self):
  self.assertEqual(p.BOX,b.BOX)
  bundle='../'+(p.BOX/'dist/headunit-payload.zip').relative_to(ROOT).as_posix()
  for script in ('voyah-iran/app/build.gradle.kts','voyah-iran-installer/build/Payload-Reuse.ps1'):
   with self.subTest(script=script):
    self.assertIn(bundle,(ROOT/script).read_text(encoding='utf-8-sig'))
 def test_no_key_no_build_or_old_bundle_fallback(self):
  with patch.object(p,'configuration',return_value=(None,None,Path('.'))),patch.object(p.subprocess,'run') as run:
   with self.assertRaisesRegex(RuntimeError,'EXISTING'):p.prepare()
   run.assert_not_called()
 def test_environment_overrides_local_paths(self):
  with tempfile.TemporaryDirectory() as d:
   root=Path(d).resolve();cfg=root/'config.json';cfg.write_text(json.dumps({'SigningKey':'key','InputsRoot':'inputs'}))
   with patch.object(p,'CONFIG',cfg),patch.dict(os.environ,{},clear=True):
    key,storage,inputs=p.configuration()
    self.assertEqual(key,root/'key');self.assertEqual(storage,root/'storage-root.key');self.assertEqual(inputs,root/'inputs')
   with patch.object(p,'CONFIG',cfg),patch.dict(os.environ,{'VI_TBOX_SIGNING_KEY':str(root/'override')},clear=True):self.assertEqual(p.configuration()[0],root/'override')
 def test_shell_bytes_are_same_for_windows_checkout(self):
  with tempfile.TemporaryDirectory() as d:
   path=Path(d)/'run-service';path.write_bytes(b'#!/bin/sh\r\nset -eu\r\n')
   self.assertEqual(b.release_bytes(path),b'#!/bin/sh\nset -eu\n')
   binary=Path(d)/'r1';binary.write_bytes(b'\x7fELF\r\n')
   self.assertEqual(b.release_bytes(binary),binary.read_bytes())
 def test_linux_configuration_line_endings_are_normalized(self):
  with tempfile.TemporaryDirectory() as d:
   for name in ('factory-domains.txt','no-network-reboot.xml','apns.tsv','runtime.service'):
    path=Path(d)/name;path.write_bytes(b'configuration\r\n')
    self.assertEqual(b.release_bytes(path),b'configuration\n')
 def test_build_failure_propagates_even_with_previous_zip(self):
  with tempfile.TemporaryDirectory() as d:
   root=Path(d);key=root/'key';key.write_bytes(b'k'*64);storage=root/'storage';storage.write_bytes(b's'*32)
   sources=['tbox-x-remote-runtime-20261117/manifest.json','tbox-enablement-20261108/radio-audit/binaries/hrild','tbox-install-inputs/c-2.2.2/rild','tbox-radio-repair-20261114/X-md1img.img.raw','tbox-radio-repair-20261114/X-md1dsp.img.raw','tbox-signal-live-20261204/ivi-x','charge-live-20261127/ivi']
   for name in sources:
    path=root/name;path.parent.mkdir(parents=True,exist_ok=True);path.touch()
   with patch.object(p,'BOX',root),patch.object(p,'configuration',return_value=(key,storage,root)),patch.object(p.shutil,'which',return_value='tool'),patch.dict('sys.modules',{'elftools':object()}),patch.object(p.subprocess,'run',side_effect=subprocess.CalledProcessError(1,'build')):
    with self.assertRaises(subprocess.CalledProcessError):p.prepare()
 def test_both_pipelines_build_tbox_before_android_or_cache(self):
  win=(ROOT/'voyah-iran-installer/build/Publish-Android.ps1').read_text(encoding='utf-8-sig')
  self.assertLess(win.index("'prepare-tbox.py'"),win.index('Get-VoyahPayloadFingerprint'))
  self.assertLess(win.index('TBox build failed;'),win.index(':app:assembleRelease'))
  mac=(ROOT/'voyah-iran-installer-osx/build/publish.py').read_text()
  self.assertLess(mac.index('"build/prepare-tbox.py"'),mac.index('":app:assembleRelease"'))

class ToolBootstrapTests(unittest.TestCase):
 def test_windows_installs_before_python_build_and_keeps_interpreter(self):
  win=(ROOT/'voyah-iran-installer/build/Publish-Android.ps1').read_text(encoding='utf-8-sig')
  self.assertLess(win.index('$PythonExe=Ensure-TBoxTools'),win.index('& $PythonExe $tboxBuilder'))
  tools=(ROOT/'voyah-iran-installer/build/Ensure-TBoxTools.ps1').read_text()
  for package in ('Python.Python.3.12','GoLang.Go','LLVM.LLVM','Git.Git'):
   self.assertIn(package,tools)
  self.assertIn('if ($LASTEXITCODE -ne 0)',tools)
  self.assertIn('Update-TBoxToolPath',tools)
 def test_mac_bootstraps_before_loading_python(self):
  entry=(ROOT/'voyah-iran-installer-osx/Publish.command').read_text()
  self.assertIn('ensure-tbox-tools.sh --python build/launch.py',entry)
  subprocess.run(['/bin/bash','-n',str(ROOT/'voyah-iran-installer/build/ensure-tbox-tools.sh')],check=True)

class ReuseTests(unittest.TestCase):
 def test_reuse_requires_same_inputs_intact_outputs_and_recent_success(self):
  with tempfile.TemporaryDirectory() as d:
   root=Path(d);receipt=root/'receipt';a=root/'a.zip';b=root/'b.zip'
   a.write_bytes(b'one');b.write_bytes(b'two');outputs=[a,b]
   self.assertFalse(p.reusable_build(receipt,'inputs',outputs))
   p.record_build(receipt,'inputs',outputs)
   self.assertTrue(p.reusable_build(receipt,'inputs',outputs))
   self.assertFalse(p.reusable_build(receipt,'edited source',outputs))
   a.write_bytes(b'bad')
   self.assertFalse(p.reusable_build(receipt,'inputs',outputs))
   a.write_bytes(b'one')
   with patch.object(p.time,'time',return_value=p.time.time()+601):
    self.assertFalse(p.reusable_build(receipt,'inputs',outputs))
   b.unlink();self.assertFalse(p.reusable_build(receipt,'inputs',outputs))
 def test_fingerprint_detects_content_change_even_with_same_size(self):
  with tempfile.TemporaryDirectory() as d:
   root=Path(d);source=root/'voyah-iran-remote/main.go';source.parent.mkdir();source.write_bytes(b'one')
   inputs=root/'inputs';inputs.mkdir();key=root/'key';key.write_bytes(b'key')
   def output(args,**kw):return b'voyah-iran-remote/main.go\0' if args[1]=='ls-files' else b'version'
   with patch.object(p,'REPO',root),patch.object(p.subprocess,'check_output',side_effect=output):
    before=p.input_fingerprint(key,key,inputs);source.write_bytes(b'two')
    self.assertNotEqual(before,p.input_fingerprint(key,key,inputs))

class CompilerPreflightTests(unittest.TestCase):
 def test_missing_git_fails_before_any_compiler_work(self):
  with patch.object(b.shutil,'which',side_effect=lambda name:None if name=='git' else name),patch.object(b,'run') as run:
   with self.assertRaisesRegex(RuntimeError,'git'):b.preflight('garble')
   run.assert_not_called()
 def test_preflight_exercises_all_release_targets(self):
  with tempfile.TemporaryDirectory() as d,patch.object(b,'BOX',Path(d)),patch.object(b.shutil,'which',return_value='tool'),patch.object(b,'run') as run:
   b.preflight('garble')
   self.assertEqual(run.call_args_list[0].args[0],'clang')
   calls=run.call_args_list[1:]
   self.assertEqual([(c.kwargs['env']['GOOS'],c.kwargs['env']['GOARCH']) for c in calls],[('linux','arm64'),*b.TARGETS])
   for call in calls:
    if call.kwargs['env']['GOOS']=='linux':
     self.assertIn('-tiny',call.args);self.assertEqual(call.args[0],'garble')
    else:
     self.assertEqual(call.args[:2],('go','build'));self.assertNotIn('-tiny',call.args)
     self.assertNotIn('-ldflags=-s -w',call.args)
    self.assertEqual(call.kwargs['env']['CGO_ENABLED'],'0')
 def test_broken_linker_stops_preflight(self):
  with tempfile.TemporaryDirectory() as d,patch.object(b,'BOX',Path(d)),patch.object(b.shutil,'which',return_value='tool'),patch.object(b,'run',side_effect=[None,subprocess.CalledProcessError(1,'garble')]):
   with self.assertRaises(subprocess.CalledProcessError):b.preflight('garble')

class NativeTableTests(unittest.TestCase):
 def test_table_packaging_does_not_import_vehicle_runtime(self):
  # Simulate Windows lacking fcntl, and forbid importing the runtime at all.
  script=ROOT/'voyah-iran-remote/TBox/remote/TBox-remote/native/package-native-data.py'
  code="""import builtins,runpy,sys
original=builtins.__import__
def guarded(name,*args,**kwargs):
 if name in ('fcntl','control_engine','x_state'):raise ImportError('Runtime import forbidden: '+name)
 return original(name,*args,**kwargs)
builtins.__import__=guarded
runpy.run_path(sys.argv[1])
"""
  import sys
  subprocess.run([sys.executable,'-c',code,str(script)],check=True)
 def test_runtime_and_packager_share_tables(self):
  import runpy,sys
  payload=ROOT/'voyah-iran-remote/TBox/remote/TBox-remote/telemetry-payload'
  tables=runpy.run_path(str(payload/'x_signal_tables.py'))
  with patch.dict('sys.modules',{'control_engine':type('Engine',(),{'Failure':RuntimeError})}),patch.object(sys,'path',[str(payload),*sys.path]):
   runtime=runpy.run_path(str(payload/'x_state.py'))
  for name in ('SIGNALS','PUBLIC_SIGNALS','MARKERS','PUBLIC_BOUNDS'):
   self.assertEqual(runtime[name],tables[name])

class PrivateKeyTests(unittest.TestCase):
 def test_posix_rejects_shared_or_symlink_key(self):
  private=module('private_build',ROOT/'voyah-iran-remote/TBox/remote/TBox-remote/native/private_build_file.py')
  with tempfile.TemporaryDirectory() as d:
   key=Path(d)/'key';key.write_bytes(b'k'*32);key.chmod(0o600)
   private.require_private(key)
   key.chmod(0o644)
   with self.assertRaises(ValueError):private.require_private(key)
 def test_checkout_key_acl_only_changes_dacl(self):
  # Capture the exact Windows script without changing pathlib's host platform.
  from types import SimpleNamespace
  with patch.object(p,'os',SimpleNamespace(name='nt',environ=os.environ)),patch.object(p.subprocess,'run') as run:
   p.secure_checkout_keys(p.BOX/'build-inputs/keys/authority.key',p.BOX/'build-inputs/keys/storage-root.key')
   self.assertEqual(run.call_count,2)
   script=run.call_args.args[0][-1]
   self.assertIn('New-Object Security.AccessControl.FileSecurity',script)
   self.assertIn('[IO.File]::SetAccessControl($path,$acl)',script)
   self.assertIn('AccessControlSections]::Access',script)
   self.assertNotIn('Set-Acl -LiteralPath',script)
   self.assertIn('AreAccessRulesProtected',script)
 @unittest.skipUnless(os.name=='nt','Windows ACL integration requires Windows')
 def test_windows_acl_repeated_setup_preserves_bytes_and_privacy(self):
  private=module('private_build_integration',ROOT/'voyah-iran-remote/TBox/remote/TBox-remote/native/private_build_file.py')
  with tempfile.TemporaryDirectory() as d:
   box=Path(d);keys=box/'build-inputs/keys';keys.mkdir(parents=True)
   authority=keys/'authority.key';storage=keys/'storage-root.key'
   authority.write_bytes(b'a'*64);storage.write_bytes(b's'*32)
   with patch.object(p,'BOX',box):
    for _ in range(2):
     p.secure_checkout_keys(authority,storage)
     private.require_private(authority);private.require_private(storage)
   self.assertEqual(authority.read_bytes(),b'a'*64)
   self.assertEqual(storage.read_bytes(),b's'*32)
 def test_windows_uses_acl_not_posix_mode(self):
  private=module('private_build_win',ROOT/'voyah-iran-remote/TBox/remote/TBox-remote/native/private_build_file.py')
  with tempfile.TemporaryDirectory() as d:
   key=Path(d)/'key';key.write_bytes(b'k'*32)
   with patch.object(private.os,'name','nt'),patch.object(private.subprocess,'run') as run:
    private.require_private(key)
    self.assertTrue(run.call_args.kwargs['check'])
    self.assertIn('Get-Acl',run.call_args.args[0][-1])

class RadioCheckoutTests(unittest.TestCase):
 def test_only_hash_matching_line_ending_conversion_is_accepted(self):
  import hashlib
  radio=module('radio',ROOT/'voyah-iran-remote/TBox/remote/TBox-remote/native/package-radio-prebuilt.py')
  expected=hashlib.sha256(b'line\n').hexdigest()
  self.assertEqual(radio.checked_bytes(b'line\r\n',expected,'file'),b'line\n')
  with self.assertRaises(ValueError):radio.checked_bytes(b'changed\r\n',expected,'file')
class RepositoryInputsTests(unittest.TestCase):
 def test_no_local_config_uses_checkout_inputs(self):
  with tempfile.TemporaryDirectory() as d,patch.object(p,'CONFIG',Path(d)/'absent.json'),patch.dict(os.environ,{},clear=True):
   authority,storage,inputs=p.configuration()
   self.assertEqual(authority,p.BOX/'build-inputs/keys/authority.key')
   self.assertEqual(storage,p.BOX/'build-inputs/keys/storage-root.key')
   self.assertEqual(inputs,p.BOX/'build-inputs/sources')
   self.assertEqual(authority.stat().st_size,64);self.assertEqual(storage.stat().st_size,32)
 def test_same_checkout_concurrent_build_is_rejected(self):
  with tempfile.TemporaryDirectory() as d,patch.object(p,'BOX',Path(d)):
   with p.build_lock():
    with self.assertRaisesRegex(RuntimeError,'Another TBox'): 
     with p.build_lock():pass
if __name__=='__main__':unittest.main()
