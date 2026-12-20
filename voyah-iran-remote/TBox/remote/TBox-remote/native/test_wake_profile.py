import runpy, sys, unittest
from pathlib import Path
from unittest.mock import patch
payload = Path(__file__).resolve().parents[1] / 'telemetry-payload'
sys.path.insert(0, str(payload))
import control_engine
helper = runpy.run_path(str(payload / 'vns-control.py'))

class WakeProfileTests(unittest.TestCase):
 def test_profiles_without_can_or_native_library(self):
  for name, kind in [('Original-X', 2), ('Official-C-2.2.2', 3), ('C', 3), ('VT-C', 3), ('Russian-X', 2)]:
   with self.subTest(profile=name), patch.object(sys, 'argv', ['vns-control', '--wake-profile']), patch.object(control_engine, 'profile', return_value={'name': name}), patch('ctypes.CDLL', side_effect=AssertionError('Must not open VNS to resolve wake')):
    result = helper['run']()
    self.assertEqual(result, dict(status='ok', profile=name, vehicleWakeKind=kind))
 def test_unrecognized_profile_fails_closed(self):
  with patch.object(sys, 'argv', ['vns-control', '--wake-profile']), patch.object(control_engine, 'profile', side_effect=control_engine.Failure('profile_unavailable')):
   with self.assertRaises(control_engine.Failure): helper['run']()

if __name__ == '__main__': unittest.main()
