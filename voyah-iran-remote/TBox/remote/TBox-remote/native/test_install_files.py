"""Actual shell replacement behavior in a temporary directory; no device access."""
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

SCRIPT = Path(__file__).resolve().parents[1] / 'telemetry-payload/install-files.sh'

class ReplacementTests(unittest.TestCase):
    def run_copy(self, source, target):
        return subprocess.run(['sh', '-c', '. "$1"; vi_replace "$2" "$3" 700',
                               'test', str(SCRIPT), str(source), str(target)], capture_output=True)

    def test_upgrade_preflight_and_cleanup(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            target = root/'installed/bin/r1'
            target.parent.mkdir(parents=True)
            target.write_bytes(b'old')
            (root/'r1').write_bytes(b'x'*8192)
            def check(free):
                return subprocess.run(['sh','-eu','-c', """
                    . "$1"
                    df() { echo "disk 4096 0 $free 0% /data"; }
                    vi_check_space installed r1
                    vi_replace r1 installed/bin/r1 755
                """, 'sh',str(SCRIPT)],cwd=tmp,env={**os.environ,'free':free},text=True,capture_output=True)
            low=check('1031')
            self.assertNotEqual(low.returncode,0)
            self.assertIn('ERROR: I112',low.stdout)
            self.assertIn('storage_required_kib=1032',low.stdout)
            self.assertEqual(target.read_bytes(),b'old')
            self.assertIn('ERROR: I113',check('invalid').stdout)
            target.with_suffix('.old').write_bytes(b'original')
            self.assertEqual(check('1032').returncode,0)
            self.assertFalse(target.with_suffix('.old').exists())
            self.assertEqual(target.read_bytes(),(root/'r1').read_bytes())

    def test_repeat_checks_new_content_without_backup(self):
        with tempfile.TemporaryDirectory() as tmp:
            source, target = Path(tmp)/'source', Path(tmp)/'target'
            target.write_bytes(b'factory')
            for content in (b'version1', b'version2', b'version2'):
                source.write_bytes(content)
                self.assertEqual(self.run_copy(source,target).returncode,0)
                self.assertEqual(target.read_bytes(),content)
                self.assertFalse(Path(str(target)+'.old').exists())
            self.assertEqual(sorted(p.name for p in Path(tmp).iterdir()),['source','target'])

    def test_symlink_and_missing_source_do_not_touch_destination(self):
        with tempfile.TemporaryDirectory() as tmp:
            source,target,other = (Path(tmp)/n for n in ('source','target','other'))
            other.write_bytes(b'untouched'); target.symlink_to(other); source.write_bytes(b'new')
            self.assertNotEqual(self.run_copy(source,target).returncode,0)
            self.assertEqual(other.read_bytes(),b'untouched')
            target.unlink();target.write_bytes(b'original');source.unlink()
            self.assertNotEqual(self.run_copy(source,target).returncode,0)
            self.assertEqual(target.read_bytes(),b'original')

if __name__ == '__main__': unittest.main()

class StateVolumeTests(unittest.TestCase):
    def test_old_volume_after_cutover(self):
        install = (SCRIPT.parent/'install.sh').read_text()
        steps = ['vi_check_space "$CODE"', 'vi_activate_code', 'vi_retire_bin ',
                 'vi_retire_python', 'vi_check_space "$BASE"', 'vi_replace manifest.json']
        positions = [install.index(step) for step in steps]
        self.assertEqual(positions,sorted(positions))
        with tempfile.TemporaryDirectory() as tmp:
            root=Path(tmp)
            for name in ('manifest.json','manifest.sig'):
                (root/name).write_bytes(b'new')
            for free,ok in ((0,False),(35,False),(36,True),(512,True)):
                result=subprocess.run(['sh','-eu','-c','''
                  . "$1"
                  df() { echo "disk 93000 92000 $free 0% /data"; }
                  vi_check_space . manifest.json manifest.sig
                ''','test',str(SCRIPT)],cwd=tmp,env={**os.environ,'free':str(free)},capture_output=True)
                self.assertEqual(result.returncode==0,ok)
                self.assertIn(b'storage_required_kib=36',result.stdout)

    def test_retire_only_original_runtime(self):
        archive=SCRIPT.parent/'python-runtime.tar.gz'
        if not archive.exists():
            self.skipTest("Local archived Python runtime unavailable")
        with tempfile.TemporaryDirectory() as tmp:
            root=Path(tmp)
            runtime=root/'python'
            runtime.mkdir()
            subprocess.run(['tar','-xzf',str(archive),'-C',str(runtime)],check=True)
            pairing=root/'paired'
            pairing.write_bytes(b'phones')
            def retire():
                subprocess.run(['sh','-eu','-c','. "$1"; BASE="$2"; vi_retire_python',
                                'test',str(SCRIPT),str(root)],check=True)
            fn=runtime/'usr/bin/python2.7'
            extra=runtime/'usr/custom'
            extra.write_text('keep')
            retire()
            self.assertTrue(fn.exists())
            extra.unlink()
            retire()
            self.assertFalse(fn.exists())
            retire()
            self.assertEqual(pairing.read_bytes(),b'phones')
            self.assertTrue((runtime/'PYTHON-LICENSE.txt').exists())

class LowSpaceRetryTests(unittest.TestCase):
    def simulate(self,free,after,files):
        with tempfile.TemporaryDirectory() as d:
            root=Path(d)
            (root/'installed/bin').mkdir(parents=True)
            for name in files:
                (root/name).write_bytes(b'x'*4096)
                if name.startswith('r'):
                    (root/'installed/bin'/name).write_bytes(b'y'*4096)
            return subprocess.run(['sh','-eu','-c','''
                . "$1"; shift
                VI_ALLOW_PAUSE=1
                sync() { :; }
                df() { echo "disk 93000 92000 $available 0% /data"; }
                systemctl() {
                    case "$1" in
                      is-active) test "$3" = vi-remote-agent.service;;
                      stop) echo "stop $2"; available=$after;;
                      *) exit 99;;
                    esac
                }
                vi_check_space installed "$@"
            ''','test',str(SCRIPT),*files],cwd=d,text=True,capture_output=True,
                env={**os.environ,'available':str(free),'after':str(after)})

    def test_running_old_binary_releases_space(self):
        for free,after,success in [(0,40,True),(0,0,False),(40,40,True),('invalid',40,False)]:
            p=self.simulate(free,after,['manifest.json','manifest.sig'])
            self.assertEqual(p.returncode==0,success,p.stdout+p.stderr)
            self.assertEqual('stop vi-remote-agent.service' in p.stdout,free==0)
            self.assertEqual('ERROR: I112' in p.stdout,after==0)
            self.assertNotIn('stop vi-remote-collector',p.stdout)

    def test_peak_after_pause(self):
        result=self.simulate(1028,1028,['r1','r2'])
        self.assertEqual(result.returncode,0,result.stdout+result.stderr)
        self.assertIn('storage_required_kib=1032',result.stdout)
        self.assertIn('storage_required_kib=1028',result.stdout)
