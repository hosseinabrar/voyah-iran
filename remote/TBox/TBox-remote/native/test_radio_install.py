import importlib.util
from pathlib import Path
import unittest
p=Path(__file__).resolve().parents[1]/'telemetry-payload/radio-apply.py'
spec=importlib.util.spec_from_file_location('radio_apply',p);module=importlib.util.module_from_spec(spec);spec.loader.exec_module(module)
class RadioPlanTests(unittest.TestCase):
 def test_slot_is_partition_name_not_flash_sleep(self):
  text='mtd17: 02800000 00020000 "md1img"\nmtd18: 00a00000 00020000 "md1dsp"\nmtd28: 02800000 00020000 "md1img_b"\nmtd29: 00a00000 00020000 "md1dsp_b"\nmtd33: 04000000 00020000 "system"\nmtd37: 04000000 00020000 "system_b"'
  self.assertEqual([p[1] for p in module.partitions(text,'33\n')],['md1img','md1dsp'])
  self.assertEqual([p[1] for p in module.partitions(text,'37')],['md1img_b','md1dsp_b'])
  with self.assertRaises(ValueError):module.partitions(text,'17')
  with self.assertRaises(ValueError):module.partitions(text.replace('md1dsp_b','other'),'37')
if __name__=='__main__':unittest.main()
