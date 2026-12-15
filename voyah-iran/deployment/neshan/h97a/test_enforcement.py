"""Simulate the device mode reader and restoration without changing the host."""
import pathlib
import subprocess
import unittest

ROOT = pathlib.Path(__file__).parent

class EnforcementTests(unittest.TestCase):
    def run_guard(self, initial, result='Enforcing', fail=0):
        template = (ROOT / 'install.template.sh').read_text()
        guard = template[template.index('    require_h97a_enforcing()'):template.index('    ns=')]
        actual = (ROOT.parents[1] / 'install-bridge.sh').read_text()
        self.assertIn(guard, actual)
        self.assertIn('    require_h97a_enforcing before_commit', actual)
        mock = """
mode=$1
after=$2
fail=$3
getenforce() { [ "$mode" != unreadable ] || return 1; echo "$mode"; }
setenforce() { echo "set:$1"; mode=$after; return "$fail"; }
"""
        return subprocess.run(['sh','-eu','-s','--',initial,result,str(fail)],
                              input=mock+guard, text=True, capture_output=True)

    def test_enforced_unchanged(self):
        r=self.run_guard('Enforcing')
        self.assertEqual(r.returncode,0)
        self.assertNotIn('set:',r.stdout)

    def test_repair_requires_readback(self):
        r=self.run_guard('Permissive')
        self.assertEqual(r.returncode,0)
        self.assertIn('set:1',r.stdout)
        self.assertIn('after restore: Enforcing',r.stdout)
        for mode,fail in [('Permissive',0),('unreadable',0),('Enforcing',1)]:
            self.assertEqual(self.run_guard('Permissive',mode,fail).returncode,65)

    def test_unknown_stops(self):
        for mode in ('Disabled','unreadable','','unexpected'):
            r=self.run_guard(mode)
            self.assertEqual(r.returncode,65)
            self.assertNotIn('set:',r.stdout)
