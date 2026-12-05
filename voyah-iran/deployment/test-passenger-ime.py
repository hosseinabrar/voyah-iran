"""Exercise the shared installer's IME staging block without an Android device."""
import base64, hashlib, subprocess, tempfile, unittest
from pathlib import Path
SCRIPT = Path(__file__).with_name('install-bridge.sh').read_text()
BLOCK = SCRIPT.split('# H97A: prepare the verified one-label IME fix;',1)[1].split('setprop ctl.stop voyahiran_bridge',1)[0]
BLOCK = '# H97A: prepare the verified one-label IME fix;' + BLOCK
FIXED = base64.b64decode(SCRIPT.split("<<'VI_PASSENGER_IME_BASE64'\n",1)[1].split('\nVI_PASSENGER_IME_BASE64',1)[0])
ORIGINAL = FIXED.replace(b'input_method_ext                          u:object_r:input_method_service:s0', b'input_method_ext                          u:object_r:input_method_ext_service:s0')
class Staging(unittest.TestCase):
 def test_exact_prepared_change(self):
  self.assertEqual(hashlib.sha256(ORIGINAL).hexdigest(),'5857c40c8bdc6e325149a5c92be0c5b9ff93796ad449a5550b224d05e5594668')
  self.assertEqual(hashlib.sha256(FIXED).hexdigest(),'c9a724ddd2486f025260b80113fd24ef73956f5c6e6bdf54eab52486a48149c7')
  self.assertEqual(sum(a!=b for a,b in zip(ORIGINAL.splitlines(),FIXED.splitlines())),1)
 def test_profiles_repeat_and_backup(self):
  for sdk,source,prepared in [('30',ORIGINAL,False),('28',b'unknown',False),('28',FIXED,False),('28',ORIGINAL,True)]:
   with self.subTest(sdk=sdk,prepared=prepared),tempfile.TemporaryDirectory() as d:
    root=Path(d);(root/'selinux').mkdir();(root/'init').mkdir();target=root/'selinux/plat_service_contexts';target.write_bytes(source)
    code='set -eu\nexport LC_ALL=C\ngetprop() { case "$1" in ro.build.version.sdk) echo '+sdk+';; *) echo qti/f0506h/f0506h:9/test;; esac; }\nrestorecon() { :; }\nchown() { :; }\nsha256sum() { shasum -a 256 "$@"; }\n'+BLOCK.replace('/system/etc',d)
    for _ in range(2):subprocess.run(['sh','-c',code],check=True,capture_output=True)
    stage=root/'init/vi-passenger-ime-stage.rc';self.assertEqual(stage.exists(),prepared)
    self.assertEqual(target.read_bytes(),source) # protected inode only touched by init at reboot
    if prepared:
     self.assertEqual((root/'vi-passenger-ime/plat_service_contexts').read_bytes(),FIXED)
     self.assertEqual((root/'vi-passenger-ime/plat_service_contexts.old').read_bytes(),ORIGINAL)
     (root/'vi-passenger-ime/plat_service_contexts.old').write_bytes(b'wrong backup')
     self.assertEqual(subprocess.run(['sh','-c',code],capture_output=True).returncode,28)
if __name__=='__main__':unittest.main()
