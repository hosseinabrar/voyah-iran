"""A transport timeout alone must never confirm an X climate action."""
import io,json,sys,tempfile,unittest
from pathlib import Path
from unittest.mock import patch
sys.path.insert(0,str(Path(__file__).resolve().parents[1]/'telemetry-payload'))
import control_engine as engine
from mpu_auth import AuthError
class FeedbackTests(unittest.TestCase):
 def run_case(self,applied,reason):
  now=[100.];sent=[False]
  p=next(x for x in json.loads((Path(engine.__file__).parent/'control-plans.json').read_text()) if x['name']=='Original-X')
  def state():
   raw={'vcu_gear':0,'vcu_ready':0,'dscu_fsvh_drSeatHeatSts':0 if sent[0] and applied else 1}
   return {'raw':raw,'rawTimes':{k:now[0]*1000 for k in raw}}
  def send(frames,auth):
   sent[0]=True
   raise AuthError(reason)
  def sleep(seconds):now[0]+=seconds
  with tempfile.TemporaryDirectory() as folder,open(folder+'/vehicle-command.lock','a') as lock,patch.object(engine,'open',return_value=lock,create=True),patch.object(engine,'BASE',folder),patch.object(engine,'profile',return_value=p),patch.object(engine.sys,'stdin',io.StringIO(json.dumps({'command':'900:10','parameters':{},'deadline':140000}))),patch.object(engine.time,'time',side_effect=lambda:now[0]),patch.object(engine.time,'sleep',side_effect=sleep):
   return engine.execute(send,snapshot_reader=state)
 def test_no_new_challenge_with_fresh_target_feedback(self):
  self.assertEqual(self.run_case(True,'fresh_challenge_timeout')['status'],'confirmed')
 def test_no_new_challenge_without_target_feedback(self):
  self.assertEqual(self.run_case(False,'fresh_challenge_timeout')['status'],'unconfirmed')
 def test_other_transport_failures_are_not_swallowed(self):
  self.assertEqual(self.run_case(True,'device_key_unavailable')['status'],'failed')
if __name__=='__main__':unittest.main()
