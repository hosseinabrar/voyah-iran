"""Offline regression vectors. No device access or native imports; run explicitly."""
import importlib.util,json,math,pathlib,unittest
payload=pathlib.Path(__file__).resolve().parents[1]/'telemetry-payload'
spec=importlib.util.spec_from_file_location('parameters',payload/'control_parameters.py')
mod=importlib.util.module_from_spec(spec);spec.loader.exec_module(mod)
plan=next(p for p in json.loads((payload/'control-plans.json').read_text()) if p['name']=='VT-C')
class ParameterTests(unittest.TestCase):
 def test_multi_parameter_golden_vector(self):
  values=dict(temperature=22,duration=10,power=1,cool=1,heat=2,glass=2,driverHeat=3,driverVent=2,passengerHeat=4,passengerVent=1)
  result=mod.frames(plan['atoms']['ac_ctrl'],mod.validate(values),{})
  self.assertEqual([(f['id'],f['channel'],f['count'],f['interval'],f['data']) for f in result],[(0x91,1,3,2,[0x29,0x69,0x29,0x88,2,0,0,0])])
 def test_oem_omitted_parameter_sentinels(self):
  self.assertEqual(mod.frames(plan['atoms']['ac_ctrl'],{}, {})[0]['data'],[248,31,0,0,0,0,0,0])
  self.assertEqual(mod.frames(plan['atoms']['travel_set'],{}, {})[0]['data'],[0,0,31,0,0,0,0,0])
 def test_invalid_input_never_encodes(self):
  for v in ({'temperature':22.1},{'temperature':float('nan')},{'duration':61},{'duration':True},{'power':3},{'canID':88},{'duration':'10'}):
   with self.subTest(value=v):
    with self.assertRaises(ValueError):mod.validate(v)
 def test_shared_frame_requires_fresh_baseline(self):
  with self.assertRaisesRegex(ValueError,'shared_frame_unavailable'):mod.frames(plan['atoms']['eng_start'],{}, {})
 def test_shared_frame_does_not_replay_other_actions(self):
  import time
  s={'rawFrames':{'126':[255]*8},'frameTimes':{'126':time.time()*1000}}
  f=mod.frames(plan['atoms']['eng_start'],{},s)[0]
  # Engine request is bit60; charge limit is bits49..55; warm/forbid commands clear.
  self.assertEqual(f['data'][7]&8,8)
  self.assertEqual(f['data'][6]&127,127)
  self.assertEqual(f['data'][0]&0x18,0)
  self.assertEqual(f['data'][2]&0x60,0)
if __name__=='__main__':unittest.main()
