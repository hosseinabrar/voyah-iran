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
