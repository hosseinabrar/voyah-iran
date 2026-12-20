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

    def test_repeat_keeps_original_and_checks_new_content(self):
        with tempfile.TemporaryDirectory() as tmp:
            source, target = Path(tmp)/'source', Path(tmp)/'target'
            target.write_bytes(b'factory')
            for content in (b'version1', b'version2', b'version2'):
                source.write_bytes(content)
                self.assertEqual(self.run_copy(source,target).returncode,0)
                self.assertEqual(target.read_bytes(),content)
                self.assertEqual(Path(str(target)+'.old').read_bytes(),b'factory')
            self.assertEqual(sorted(p.name for p in Path(tmp).iterdir()),['source','target','target.old'])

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
