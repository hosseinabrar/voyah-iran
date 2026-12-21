"""Simulate private bind mounts without privileges or a connected TBox."""
from pathlib import Path
import tempfile
import subprocess
import unittest

PAYLOAD = Path(__file__).resolve().parents[1] / 'telemetry-payload'
MOCK = """
sync() { :; }
stat() {
 # The mock mount is a copy. Model the identity of its source on re-entry.
 if [ -d "$3.covered" ]; then echo "$CODE/bin"; else echo "$3"; fi
}
mountpoint() {
 case "$2" in
  */hirain_extdata) test -d "$2" ;;
  *) test -d "$2.covered" ;;
 esac
}
mount() {
 if [ "$1" = --bind ]; then
  mv "$3" "$3.covered"
  cp -R "$2" "$3"
 elif [ "$1" != -o ]; then exit 2; fi
}
umount() { mv "$1" "$1.detached"; mv "$1.covered" "$1"; }
"""
class StorageMigration(unittest.TestCase):
    def exercise(self, version, failure=False):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp).resolve()
            base = root/'data/vi-remote'
            home = root/'boot'
            ext = root/'mnt/hirain_extdata'
            code = ext/('vi-remote-'+version)
            for d in (base/'bin', home, code/'bin'):
                d.mkdir(parents=True)
            (base/'pairing').write_bytes(b'paired phones')
            (base/'bin/r7').write_text('legacy')
            probe = code/'bin/r7'
            probe.write_text('#!/bin/sh\n'+('exit 1' if failure else 'echo '+version)+'\n')
            probe.chmod(0o700)
            bootstrap = (PAYLOAD/'bootstrap.sh').read_text()
            for src,dst in [('/mnt/',str(root)+'/mnt/'),('/data/',str(root)+'/data/'),
                            ('/usr/local/lib/vi-remote',str(home))]:
                bootstrap = bootstrap.replace(src,dst)
            (root/'bootstrap.sh').write_text(MOCK+bootstrap)
            script = MOCK+f"""
. "{PAYLOAD}/install-files.sh"
BASE="{base}"
CODE="{code}"
HOME_BASE="{home}"
versions=unused
version={version}
export CODE
vi_activate_code
"""
            result = subprocess.run(['sh','-eu','-c',script],cwd=root,capture_output=True)
            self.assertEqual((base/'pairing').read_bytes(),b'paired phones')
            if failure:
                self.assertNotEqual(result.returncode,0)
                self.assertFalse((home/'bin-storage').exists())
                self.assertEqual((base/'bin/r7').read_text(),'legacy')
                return
            self.assertEqual(result.returncode,0,result.stderr)
            self.assertEqual((home/'bin-storage').read_text().strip(),str(code/'bin'))
            again = subprocess.run(['sh','-eu','-c',script],cwd=root,capture_output=True)
            self.assertEqual(again.returncode,0,again.stderr)
            self.assertEqual((base/'bin.covered/r7').read_text(),'legacy')
            def reboot():
                (base/'bin').rename(base/'last')
                (base/'bin.covered').rename(base/'bin')
            def start():
                return subprocess.run(['sh',str(home/'bootstrap.sh'),'--mount-only'],cwd=root)
            reboot()
            ext.rename(root/'offline')
            self.assertNotEqual(start().returncode,0)
            (root/'offline').rename(ext)
            self.assertEqual(start().returncode,0)
            self.assertEqual((base/'bin/r7').read_bytes(),probe.read_bytes())
            self.assertEqual((base/'pairing').read_bytes(),b'paired phones')

    def test_both_firmware_versions(self):
        for version in ('2.0.7','2.2.2'):
            for failure in (False,True):
                with self.subTest(version=version, failure=failure):
                    self.exercise(version,failure)

    def test_retire_covered_bin_only(self):
        with tempfile.TemporaryDirectory() as tmp:
            root=Path(tmp)
            for name in ('base/bin','covered/bin'):
                (root/name).mkdir(parents=True)
            sentinels={'base/bin/r7':'active','covered/bin/custom':'keep',
                       'covered/paired':'phones','covered/settings':'prefs'}
            for name,content in sentinels.items():
                (root/name).write_text(content)
            (root/'covered/bin/r7').write_text('legacy')
            helpers=(PAYLOAD/'install-files.sh').read_text().replace('/run/vi-remote-legacy.',tmp+'/vi-remote-legacy.')
            cmd=helpers+'''
BASE=base
mountpoint() { test "$2" = base/bin; }
mount() { mv covered/bin "$3/bin"; }
umount() { mv "$1/bin" covered/bin; }
stat() { echo "$3"; }
vi_retire_bin r7 r1
vi_retire_bin r7 r1
'''
            subprocess.run(['sh','-eu','-c',cmd],cwd=root,check=True)
            self.assertFalse((root/'covered/bin/r7').exists())
            for name,content in sentinels.items():
                self.assertEqual((root/name).read_text(),content)
