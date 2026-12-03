import json,sys,unittest
from pathlib import Path
payload=Path(__file__).resolve().parents[1]/'telemetry-payload';sys.path.insert(0,str(payload))
from climate_commands import command,activation_atom,battery_status,battery_percent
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
 def test_scheduled_defrost_uses_explicit_glass_atoms(self):
  p=dict(temperature=28,driverHeat=0,driverVent=0,passengerHeat=0,passengerVent=0,defrost=1)
  self.assertIn('windshield_open_result',self.names(1,p))
  p['defrost']=0
  self.assertIn('windshield_close_result',self.names(1,p))
 def test_off_is_independent(self):
  for n in [0,3,10,20,30,40]:
   names=self.names(n);self.assertFalse(any('power_off' in s or 'win_close' in s for s in names))
 def test_levels_and_exclusivity(self):
  for g,seat,kind in [(1,'Dr','Heat'),(2,'Dr','Vent'),(3,'Pass','Heat'),(4,'Pass','Vent')]:
   for level in [1,2,3]:
    names=self.names(g*10+level);self.assertEqual(names[-1],seat+'Seat'+kind+'_lv'+str(level));self.assertEqual(names[-2],seat+'Seat'+('Heat' if kind=='Vent' else 'Vent')+('_close4' if seat=='Pass' and kind=='Heat' else '_close'))
 def test_one_touch_transitions_skip_already_target_state(self):
  for code,params in [(1,{'temperature':24}),(1,{'temperature':28}),(4,{}),(5,{}),(6,{}),(9,{})]:
   recipe=command(self.p,'900:'+str(code),params)
   if code in (1,4):self.assertNotIn('ac_ctrl',[s['name'] for s in recipe['steps']])
   for step in recipe['steps']:
    name=step['name']
    if name in ('cool_stop','heat_stop','cool_start','heat_start'):
     self.assertEqual(step['only_if_signal'],'AC_OneTouch'+('Cool' if 'cool' in name else 'Heat')+'Sts')
     self.assertEqual(step['only_if_value'],0 if name.endswith('start') else 1)
 def test_one_touch_cooling(self):
  self.assertEqual(self.names(6),['power_on','cool_start'])
  self.assertEqual(self.names(5),['cool_stop'])
 def test_start_uses_temperature_threshold_and_preserves_seat_enums(self):
  for temp,mode in [(24,'cool_start'),(24.5,'heat_start')]:
   params=dict(temperature=temp,driverHeat=3,driverVent=0,passengerHeat=0,passengerVent=2)
   c=command(self.p,'900:1',params);names=[s['name'] for s in c['steps']]
   self.assertLess(names.index('heat_stop' if temp<=24 else 'cool_stop'),names.index('power_on'));self.assertLess(names.index('power_on'),names.index(mode));self.assertIn(mode,names);self.assertNotIn('ac_ctrl',names);self.assertIn('DrSeatHeat_lv3',names);self.assertIn('PassSeatVent_lv2',names)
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
class OfficialClimateTests(ClimateTests):
 def setUp(self):self.p=next(p for p in json.loads((payload/'control-plans.json').read_text()) if p['name']=='Official-C-2.2.2')
 def test_all_recipes_match_tweaks(self):
  vt=next(p for p in json.loads((payload/'control-plans.json').read_text()) if p['name']=='VT-C')
  for code in [0,1,2,3,4,5,6,8,9]+list(range(10,14))+list(range(20,24))+list(range(30,34))+list(range(40,44)):
   params={'temperature':23.5} if code in (1,2,4) else {}
   recipe=command(self.p,'900:'+str(code),params)
   self.assertIsNotNone(recipe,code)
   self.assertEqual(recipe,command(vt,'900:'+str(code),params))
   for step in recipe['steps']:
    self.assertEqual(self.p['atoms'][step['name']],vt['atoms'][step['name']])
 def test_ventilation_wire_values(self):
  for seat,shift,mask in [('Dr',0,7),('Pass',3,56)]:
   for level in (1,2,3):
    frame=self.p['atoms'][seat+'SeatVent_lv'+str(level)]['frames'][0]
    self.assertEqual(frame['id'],0x68)
    self.assertEqual(frame['data'],[(level+1)<<shift]+[0]*7)
    self.assertEqual(frame['mask'],[mask]+[0]*7)

class XClimateTests(unittest.TestCase):
 def test_scheduler_start_suspend_stop(self):
  for heat in (0,1):
   p=dict(heat=heat,driverHeat=3,driverVent=0,passengerHeat=1,passengerVent=0)
   c=command(self.p,'900:1',p)
   names=[s['name'] for s in c['steps']]
   self.assertIn('x_climate_'+('heat' if heat else 'cool')+'_start',names)
   self.assertIn('DrSeatHeat_lv3',names)
   self.assertIn('PassSeatHeat_lv1',names)
   self.assertNotIn('ac_ctrl',names)
   self.assertTrue(c['require_zero'])
  for code in (8,9):
   names=[s['name'] for s in command(self.p,'900:'+str(code),{})['steps']]
   self.assertIn('DrSeatHeat_close',names)
   self.assertFalse(any('power_on' in n for n in names))
   if code==9:self.assertIn('cool_stop',names);self.assertIn('heat_stop',names)

 def setUp(self):self.p=next(p for p in json.loads((payload/'control-plans.json').read_text()) if p['name']=='Original-X')
 def test_one_touch_has_no_temperature_or_seat_bundle(self):
  for code,mode,opposite in [(50,'cool_start','heat_stop'),(51,'heat_start','cool_stop')]:
   c=command(self.p,'900:'+str(code),{})
   self.assertEqual([s['name'] for s in c['steps']],['x_climate_power_on',opposite,'x_climate_'+mode])
   self.assertIsNone(command(self.p,'900:'+str(code),{'temperature':23}))
   self.assertTrue(all(f['id']==0x58 for st in c['steps'] for f in self.p['atoms'][st['name']]['frames']))
 def test_heat_is_independent_and_refuses_unstoppable_opposite_mode(self):
  for base,seat,signal in [(10,'Dr','dr'),(30,'Pass','pass')]:
   for level in range(4):
    c=command(self.p,'900:'+str(base+level),{})
    self.assertEqual(c['steps'],([{'name':'x_climate_power_on'}] if level else [])+[{'name':seat+'SeatHeat_'+('lv'+str(level) if level else 'close')}])
    self.assertEqual(c['require_zero'],['dscu_fsvh_'+signal+'SeatVentSts'] if level else [])
  for code in [1,2,4,21,41]:self.assertIsNone(command(self.p,'900:'+str(code),{}))
 def test_x_one_touch_stop_never_powers_on_or_activates_seats(self):
  for code,name in [(52,'cool_stop'),(53,'heat_stop')]:
   c=command(self.p,'900:'+str(code),{})
   self.assertEqual([s['name'] for s in c['steps']],[name])
   self.assertEqual(c['steps'][0]['only_if_value'],1)
   self.assertFalse(activation_atom(name,{}))
 def test_adapted_power_preserves_remote_and_hv_guards(self):
  a=self.p['atoms']['x_climate_power_on']
  conditions=[i for c in a['pre'] for i in c['items']]
  self.assertIn(dict(signal='bcm_remoteMode',relation='equal',value='2'),conditions)
  result=[i for c in a['result'] if c['value']=='pass' for i in c['items']]
  self.assertIn(dict(signal='vcu_hvState',relation='equal',value='1'),result)
  self.assertIn(dict(signal='bcm_pepsPowerMode',relation='equal',value='2'),result)
  self.assertEqual(a['frames'],self.p['atoms']['power_on']['frames'])
  self.assertTrue(activation_atom('x_climate_cool_start',{}))
  self.assertTrue(activation_atom('x_climate_heat_start',{}))
 def test_soc_units_do_not_change_c_or_allow_invalid_x(self):
  for raw,status in [(199,'battery_low'),(200,''),(678,''),(1023,'data_unavailable')]:
   self.assertEqual(battery_status(battery_percent('Original-X',raw)),status)
  self.assertEqual(battery_percent('VT-C',67.8),67.8)
  self.assertEqual(battery_status(battery_percent('Original-X',None)),'data_unavailable')

if __name__=='__main__':unittest.main()
