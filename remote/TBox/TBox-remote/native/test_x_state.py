import sys, unittest
from pathlib import Path
sys.path.insert(0,str(Path(__file__).resolve().parents[1]/'telemetry-payload'))
from x_state import State,SIGNALS,MARKERS
from control_engine import Failure,stationary

class StateTests(unittest.TestCase):
 def setUp(self):
  self.now=100.;self.data={name:0 for name,g in SIGNALS.values()}
  self.groups={name:g for name,g in SIGNALS.values()}
  for group,names in MARKERS.items():
   for name in names:self.groups[name]=group;self.data[name]=0
  for name in self.data:
   if name.startswith('bcm_window'):self.data[name]=2
  self.data['bcm_pepsPowerMode_0x2C1_1']=2
  self.state=State(self.data.get,self.groups.get,lambda:self.now,lambda:self.now)
 def prime(self):
  with self.assertRaises(Failure):self.state.snapshot()
  for names in MARKERS.values():
   for name in names:self.data[name]+=1
  return self.state.snapshot()
 def test_bms_connector_overrides_vcu(self):
  for ac,dc,vcu,expected in [(1,0,0,True),(0,1,0,True),(0,0,1,False)]:
   with self.subTest(ac=ac,dc=dc):
    self.setUp()
    self.data['bms_acChargeConnection_0x114_1']=ac
    self.data['bms_dcChargeConnection_0x114_1']=dc
    self.data['vcu_chargePortIsConnected_0x111_1']=vcu
    self.prime()
    self.assertIs(self.state.public_snapshot()['values']['chargeConnected'],expected)
 def test_json_timestamp_contract(self):
  self.prime();q=self.state.public_snapshot()
  self.assertIs(type(q["lastCANAt"]),int)
  self.assertIs(type(q["observedAt"]),int)
  for field in ("rawTimes","fieldTimes"):
   self.assertTrue(all(type(v) is int for v in q[field].values()))
 def test_home_physical_scaling_and_full_seat_level(self):
  self.data['bms_SOC_0x514_1']=727
  self.data['ac_cabinTemp_0x396_1']=135
  self.data['bcm_tyreLFPressure_0x411_1']=26
  self.data['dscu_fsvh_drSeatHeatSts_0x3D5_1']=3
  self.data['ac_systemOnOffSts_0x3B6_1']=1
  self.prime();v=self.state.public_snapshot()['values']
  self.assertAlmostEqual(v['battery'],72.7)
  self.assertEqual(v['cabin'],27.5)
  self.assertAlmostEqual(v['tireFLPsi'],37.70981188)
  self.assertEqual(v['driverHeat'],3)
  self.assertIs(v['hvacOn'],True)
  self.assertIsNone(v['batteryRangeReal'])
 def test_optional_group_expiry_does_not_stall_windows(self):
  self.prime();self.now+=3
  for group in (1,3):
   for name in MARKERS[group]:self.data[name]+=1
  q=self.state.public_snapshot()
  self.assertNotIn('battery',q['values'])
  self.assertEqual(q['values']['windowFR'],'closed')
  self.assertEqual(q['lastCANAt'],103000)
 def test_battery_units_and_schedule_feedback(self):
  samples={'bms_vPackBms_0x30E_1':7902,'bms_iPack_0x30E_1':3008,
   'bms_packTempAvg_0x304_1':118,'bms_SOH_0x514_1':1000,
   'bcm_ebs_U_BATT_0x2AC_1':143,'bcm_12VBatterySOC_0x2C1_1':97,
   'bms_maxChargeSOC_0x514_1':90,'bms_maxACChargeAllowedCurrent_0x514_1':62,
   'ivi_chargeFormSet_0xA5_1':2,'ivi_ChargeStartTimeHour_0xA5_1':12,
   'ivi_ChargeStartTimeMinute_0xA5_1':5,'ivi_ChargeStartTimeHalfDay_0xA5_1':0,
   'ivi_ChargeEndTimeHour_0xA5_1':12,'ivi_ChargeEndTimeMinute_0xA5_1':30,
   'ivi_ChargeEndTimeHalfDay_0xA5_1':1}
  self.data.update(samples);self.prime();v=self.state.public_snapshot()['values']
  for key,expected in {'batteryVoltage':395.1,'batteryCurrent':1.6,
   'batteryTemperature':19,'batteryHealth':100,'auxVoltage':14.3,
   'auxSOC':97,'chargeLimit':90,'chargeCurrentLimit':67}.items():
   self.assertAlmostEqual(v[key],expected)
  self.assertIs(v['chargeScheduled'],True)
  self.assertEqual(v['chargeStart'],'00:05');self.assertEqual(v['chargeEnd'],'12:30')
 def test_invalid_battery_readings_not_published(self):
  self.data['bms_vPackBms_0x30E_1']=16383
  self.data['bms_SOH_0x514_1']=1023
  self.data['ivi_ChargeStartTimeHour_0xA5_1']=0
  self.prime();v=self.state.public_snapshot()['values']
  for key in ('batteryVoltage','batteryHealth','chargeStart'):self.assertNotIn(key,v)
 def test_x_climate_feedback(self):
  self.data['ac_driverTempC_0x3B6_1']=16
  self.data['BCM_GlassHeatSta_0x3C1_1']=1
  self.prime();q=self.state.public_snapshot()
  self.assertEqual(q['values']['hvacTemperature'],23.5)
  self.assertEqual(q['values']['climateMode'],'one-touch-x')
  self.assertIs(q['values']['hvacHeat'],False)
  self.assertIs(q['values']['hvacDefrost'],True)
  self.assertGreater(q['fieldTimes']['hvacTemperature'],0)
 def test_first_read_is_not_fresh(self):
  with self.assertRaises(Failure):self.state.snapshot()
 def test_unchanged_cache_expires(self):
  q=self.prime();self.now+=1
  self.assertEqual(q['rawTimes'],self.state.snapshot()['rawTimes'])
  self.now+=2
  with self.assertRaises(Failure):self.state.snapshot()
 def test_one_group_does_not_refresh_other(self):
  self.prime();self.now+=3;self.data[MARKERS[3][0]]+=1
  with self.assertRaises(Failure):self.state.snapshot()
 def test_gear_ready_guards_remain(self):
  q=self.prime()
  for key in ('vcu_gear','vcu_ready'):
   changed=dict(q,raw=dict(q['raw']));changed['raw'][key]=1
   # Test safety independently from wall time in value().
   import time
   changed['rawTimes']={name:time.time()*1000 for name in q['raw']}
   with self.assertRaises(Failure):stationary(changed)
 def test_forbidden_rejects_control_but_keeps_telemetry(self):
  self.data['bcm_remoteForbidden_0x3C1_1']=1;self.prime()
  with self.assertRaises(Failure):self.state.control_snapshot()
  self.assertEqual(self.state.public_snapshot()['values']['windowFR'],'closed')
 def test_schema_mismatch_rejected(self):
  with self.assertRaises(Failure):State(self.data.get,lambda name:99,lambda:self.now)

if __name__=='__main__':unittest.main()
