import json,sys,unittest
from pathlib import Path
payload=Path(__file__).resolve().parents[1]/'telemetry-payload';sys.path.insert(0,str(payload))
from climate_commands import command,activation_atom,battery_status
from control_parameters import frames
class ClimateTests(unittest.TestCase):
 def setUp(self):self.p=next(p for p in json.loads((payload/'control-plans.json').read_text()) if p['name']=='VT-C')
 def names(self,n,params={}):return [s['name'] for s in command(self.p,'900:'+str(n),params)['steps']]
 def test_battery_boundaries_and_all_recipe_routes(self):
  for soc in [0,19,19.99]:self.assertEqual(battery_status(soc),'battery_low')
  for soc in [20,20.1,100]:self.assertEqual(battery_status(soc),'')
  for soc in [None,-1,101,float('nan')]:self.assertEqual(battery_status(soc),'data_unavailable')
  params=dict(temperature=24,driverHeat=0,driverVent=0,passengerHeat=0,passengerVent=0)
  for n in [1,4,6,11,13,21,23,31,33,41,43]:self.assertTrue(any(activation_atom(a,{}) for a in self.names(n,params if n in (1,4) else {})),n)
  for n in [0,3,5,8,9,10,20,30,40]:self.assertFalse(any(activation_atom(a,{}) for a in self.names(n)),n)
  self.assertFalse(activation_atom('ac_ctrl',{'temperature':24}))
 def test_off_is_independent(self):
  for n in [0,3,10,20,30,40]:
   names=self.names(n);self.assertFalse(any('power_off' in s or 'win_close' in s for s in names))
 def test_levels_and_exclusivity(self):
  for g,seat,kind in [(1,'Dr','Heat'),(2,'Dr','Vent'),(3,'Pass','Heat'),(4,'Pass','Vent')]:
   for level in [1,2,3]:
    names=self.names(g*10+level);self.assertEqual(names[-1],seat+'Seat'+kind+'_lv'+str(level));self.assertEqual(names[-2],seat+'Seat'+('Heat' if kind=='Vent' else 'Vent')+('_close4' if seat=='Pass' and kind=='Heat' else '_close'))
 def test_one_touch_cooling(self):
  self.assertEqual(self.names(6),['power_on','cool_start'])
  self.assertEqual(self.names(5),['cool_stop'])
 def test_start_uses_temperature_threshold_and_preserves_seat_enums(self):
  for temp,mode in [(24,'cool_start'),(24.5,'heat_start')]:
   params=dict(temperature=temp,driverHeat=3,driverVent=0,passengerHeat=0,passengerVent=2)
   c=command(self.p,'900:1',params);names=[s['name'] for s in c['steps']]
   self.assertIn(mode,names);self.assertIn('ac_ctrl',names);self.assertIn('DrSeatHeat_lv3',names);self.assertIn('PassSeatVent_lv2',names)
   self.assertTrue(c['climate_parameters'])
 def test_defrost_starts_without_cooling_and_timer_stops_all(self):
  names=self.names(4,dict(temperature=24,driverHeat=0,driverVent=0,passengerHeat=0,passengerVent=0))
  self.assertIn('ac_start_appointment',names);self.assertIn('cool_stop',names);self.assertNotIn('cool_start',names)
  for atom in ['DrSeatHeat_close','PassSeatVent_close4','ac_stop_nocheck']:self.assertIn(atom,self.names(9))
 def test_profile_and_parameters(self):
  self.assertIsNone(command(dict(self.p,name='X'),'900:1',{}))
  self.assertIsNone(command(self.p,'900:2',{'power':2}))
  self.assertIsNone(command(self.p,'900:14',{}))
 def test_temperature_does_not_toggle_seats_power_or_duration(self):
  self.assertEqual(self.names(2,{'temperature':23.5}),['ac_ctrl'])
  f=frames(self.p['atoms']['ac_ctrl'],{'temperature':23.5},{})[0];bits=int.from_bytes(bytes(f['data']),'little')
  for d in self.p['atoms']['ac_ctrl']['dynamic']:
   value=(bits>>d['start'])&((1<<d['bits'])-1)
   expected=12 if d['name']=='TBOX_RemTemp_Req' else 62 if d['name']=='TBOX_RemRunTime_Req' else 0
   self.assertEqual(value,expected,d['name'])
if __name__=='__main__':unittest.main()
