"""Hash-guarded X shared-signal adapter, not a raw CAN timestamp source.

Freshness is witnessed by changing OEM rolling counters in each shared group.
Polling a cached value alone NEVER refreshes its age. This proves group delivery,
not the independent age of every originating CAN frame. Group 0 uses the
changing gateway VIN frame index (1/2/3), never the VIN contents.
"""
import time
from control_engine import Failure

SIGNALS={
 'vcu_hvState':('vcu_hvState_0x441_1',1),
 'bcm_remoteMode':('bcm_remoteMode_0x2C1_1',3),
 'pot_tailgateOpenSts':('pot_tailgateOpenSts_0x394_1',1),
 'vcu_gear':('vcu_gear_0x111_1',3),
 'vcu_ready':('vcu_ready_0x3A1_1',1),
 'vcu_driveReady':('vcu_driveReady_0x441_1',1),
 'bcm_pepsPowerMode':('bcm_pepsPowerMode_0x2C1_1',3),
 'bcm_remoteForbidden':('bcm_remoteForbidden_0x3C1_1',1),
}
SIGNALS.update({'AC_OneTouchCoolSts': ('AC_OneTouchCoolSts_0x2F1_1', 1),
 'AC_OneTouchHeatSts': ('AC_OneTouchHeatSts_0x2F1_1', 1),
 'BCM_FLWindowHorizontalSts': ('BCM_FLWindowHorizontalSts_0x3D2_1', 1),
 'BCM_FRWindowHorizontalSts': ('BCM_FRWindowHorizontalSts_0x3D2_1', 1),
 'BCM_RLWindowHorizontalSts': ('BCM_RLWindowHorizontalSts_0x3D2_1', 1),
 'BCM_RRWindowHorizontalSts': ('BCM_RRWindowHorizontalSts_0x3D2_1', 1),
 'ac_systemOnOffSts': ('ac_systemOnOffSts_0x3B6_1', 1),
 'bcm_HornSts': ('bcm_HornSts_0x2A1_1', 3),
 'bcm_doorFLLockSts': ('bcm_doorFLLockSts_0x2A1_1', 3),
 'bcm_doorFLSts': ('bcm_doorFLSts_0x2A1_1', 3),
 'bcm_doorFRSts': ('bcm_doorFRSts_0x2A1_1', 3),
 'bcm_doorRLSts': ('bcm_doorRLSts_0x2A1_1', 3),
 'bcm_doorRRSts': ('bcm_doorRRSts_0x2A1_1', 3),
 'bcm_failCode': ('bcm_failCode_0x51_1', 3),
 'bcm_hazardLightSts': ('bcm_hazardLightSts_0x2A1_1', 3),
 'bcm_highBeamSts': ('bcm_highBeamSts_0x3C1_1', 1),
 'bcm_hoodSts': ('bcm_hoodSts_0x2A1_1', 3),
 'bcm_leftTurnLampSts': ('bcm_leftTurnLampSts_0x2A1_1', 3),
 'bcm_lowBeamSts': ('bcm_lowBeamSts_0x3C1_1', 1),
 'bcm_pepsPowerMode': ('bcm_pepsPowerMode_0x2C1_1', 3),
 'bcm_remoteForbidden': ('bcm_remoteForbidden_0x3C1_1', 1),
 'bcm_rightTurnLampSts': ('bcm_rightTurnLampSts_0x2A1_1', 3),
 'bcm_sunroofSts': ('bcm_sunroofSts_0x3C1_1', 1),
 'bcm_sunshadeSts': ('bcm_sunshadeSts_0x3C1_1', 1),
 'bcm_windowLFSts': ('bcm_windowLFSts_0x3C1_1', 1),
 'bcm_windowLRSts': ('bcm_windowLRSts_0x3C1_1', 1),
 'bcm_windowRFSts': ('bcm_windowRFSts_0x3C1_1', 1),
 'bcm_windowRRSts': ('bcm_windowRRSts_0x3C1_1', 1),
 'dscu_SteerWheelHeatgSts': ('dscu_SteerWheelHeatgSts_0x3D5_1', 1),
 'dscu_RLseatHeatSts': ('dscu_RLseatHeatSts_0x3D5_1', 1),
 'dscu_RRseatHeatSts': ('dscu_RRseatHeatSts_0x3D5_1', 1),
 'dscu_fsvh_drSeatHeatSts': ('dscu_fsvh_drSeatHeatSts_0x3D5_1', 1),
 'dscu_fsvh_drSeatVentSts': ('dscu_fsvh_drSeatVentSts_0x3D5_1', 1),
 'dscu_fsvh_passSeatHeatSts': ('dscu_fsvh_passSeatHeatSts_0x3D5_1', 1),
 'dscu_fsvh_passSeatVentSts': ('dscu_fsvh_passSeatVentSts_0x3D5_1', 1),
 'ivi_tspUploadSts': ('ivi_tspUploadSts_0x105_1', 1),
 'pot_tailgateOpenSts': ('pot_tailgateOpenSts_0x394_1', 1),
 'vcu_driveReady': ('vcu_driveReady_0x441_1', 1)})
for side,oem in [('FL','LF'),('FR','RF'),('RL','LR'),('RR','RR')]:
 SIGNALS['bcm_window'+oem+'Sts']=('bcm_window'+oem+'Sts_0x3C1_1',1)
 SIGNALS['BCM_'+side+'WindowHorizontalSts']=('BCM_'+side+'WindowHorizontalSts_0x3D2_1',1)
# Physical scaling from the hash-guarded X OEM can-in.xml; getter returns raw integers.
PUBLIC_SIGNALS = {'AC_OneTouchHeatSts': ('AC_OneTouchHeatSts_0x2F1_1',1,'hvacHeat',1.0,0.0,1),'AC_OneTouchCoolSts': ('AC_OneTouchCoolSts_0x2F1_1', 1, 'hvacCool', 1.0, 0.0, 1),
 'IC_OilRemainingMileage': ('IC_OilRemainingMileage_0x482_1', 1, 'fuelRange', 1.0, 0.0, 10),
 'ac_ambientTemp': ('ac_ambientTemp_0x396_1', 1, 'outside', 0.5, -40.0, 8),
 'ac_cabinTemp': ('ac_cabinTemp_0x396_1', 1, 'cabin', 0.5, -40.0, 8),
 'ac_systemOnOffSts': ('ac_systemOnOffSts_0x3B6_1', 1, 'hvacOn', 1.0, 0.0, 1),
 'bcm_12VBatterySOC': ('bcm_12VBatterySOC_0x2C1_1', 3, 'auxSOC', 1.0, 0.0, 8),
 'bcm_chrgCapSts': ('bcm_chrgCapSts_0x2A1_1', 3, 'chargeFlap', 1.0, 0.0, 1),
 'bcm_doorFLSts': ('bcm_doorFLSts_0x2A1_1', 3, 'doorFL', 1.0, 0.0, 1),
 'bcm_doorFRSts': ('bcm_doorFRSts_0x2A1_1', 3, 'doorFR', 1.0, 0.0, 1),
 'bcm_doorRLSts': ('bcm_doorRLSts_0x2A1_1', 3, 'doorRL', 1.0, 0.0, 1),
 'bcm_doorRRSts': ('bcm_doorRRSts_0x2A1_1', 3, 'doorRR', 1.0, 0.0, 1),
 'bcm_ebs_U_BATT': ('bcm_ebs_U_BATT_0x2AC_1', 1, 'auxVoltage', 0.1, 0.0, 8),
 'bcm_hoodSts': ('bcm_hoodSts_0x2A1_1', 3, 'hood', 1.0, 0.0, 1),
 'bcm_pepsKeyInCarInd': ('bcm_pepsKeyInCarInd_0x2C1_1', 3, 'keyInCar', 1.0, 0.0, 1),
 'bcm_tyreLFPressure': ('bcm_tyreLFPressure_0x411_1', 1, 'tireFLPsi', 0.1, 0.0, 8),
 'bcm_tyreLFTemp': ('bcm_tyreLFTemp_0x411_1', 1, 'tireFLC', 1.0, -61.0, 8),
 'bcm_tyreLRPressure': ('bcm_tyreLRPressure_0x421_1', 1, 'tireRLPsi', 0.1, 0.0, 8),
 'bcm_tyreLRTemp': ('bcm_tyreLRTemp_0x421_1', 1, 'tireRLC', 1.0, -61.0, 8),
 'bcm_tyreRFPressure': ('bcm_tyreRFPressure_0x411_1', 1, 'tireFRPsi', 0.1, 0.0, 8),
 'bcm_tyreRFTemp': ('bcm_tyreRFTemp_0x411_1', 1, 'tireFRC', 1.0, -61.0, 8),
 'bcm_tyreRRPressure': ('bcm_tyreRRPressure_0x421_1', 1, 'tireRRPsi', 0.1, 0.0, 8),
 'bcm_tyreRRTemp': ('bcm_tyreRRTemp_0x421_1', 1, 'tireRRC', 1.0, -61.0, 8),
 'bms_SOC': ('bms_SOC_0x514_1', 0, 'battery', 0.1, 0.0, 10),
 'bms_SOH': ('bms_SOH_0x514_1', 0, 'batteryHealth', 0.1, 0.0, 10),
 'bms_acChargeConnection': ('bms_acChargeConnection_0x114_1', 1, '_acConnected', 1.0, 0.0, 1),
 'bms_dcChargeConnection': ('bms_dcChargeConnection_0x114_1', 1, '_dcConnected', 1.0, 0.0, 1),
 'bms_acChargeState': ('bms_acChargeState_0x114_1', 1, 'chargeAcState', 1.0, 0.0, 3),
 'bms_dcChargeState': ('bms_dcChargeState_0x114_1', 1, 'chargeDcState', 1.0, 0.0, 3),
 'bms_iPack': ('bms_iPack_0x30E_1', 3, 'batteryCurrent', 0.2, -600.0, 14),
 'bms_maxACChargeAllowedCurrent': ('bms_maxACChargeAllowedCurrent_0x514_1',
                                   0,
                                   'chargeCurrentLimit',
                                   1.0,
                                   5.0,
                                   6),
 'bms_maxChargeSOC': ('bms_maxChargeSOC_0x514_1', 0, 'chargeLimit', 1.0, 0.0, 7),
 'bms_packTempAvg': ('bms_packTempAvg_0x304_1', 1, 'batteryTemperature', 0.5, -40.0, 9),
 'bms_state': ('bms_state_0x114_1', 1, 'chargeBmsState', 1.0, 0.0, 4),
 'bms_vPackBms': ('bms_vPackBms_0x30E_1', 3, 'batteryVoltage', 0.05, 0.0, 14),
 'bms_vehicleChargingSts': ('bms_vehicleChargingSts_0x574_1', 0, '_chargeState', 1.0, 0.0, 3),
 'dscu_fsvh_drSeatHeatSts': ('dscu_fsvh_drSeatHeatSts_0x3D5_1', 1, 'driverHeat', 1.0, 0.0, 3),
 'dscu_fsvh_drSeatVentSts': ('dscu_fsvh_drSeatVentSts_0x3D5_1', 1, 'driverVent', 1.0, 0.0, 3),
 'dscu_fsvh_passSeatHeatSts': ('dscu_fsvh_passSeatHeatSts_0x3D5_1', 1, 'passengerHeat', 1.0, 0.0, 3),
 'dscu_fsvh_passSeatVentSts': ('dscu_fsvh_passSeatVentSts_0x3D5_1', 1, 'passengerVent', 1.0, 0.0, 3),
 'ic_oilPercent': ('ic_oilPercent_0x482_1', 1, 'fuel', 1.0, 0.0, 8),
 'ivi_ChargeEndTimeHalfDay': ('ivi_ChargeEndTimeHalfDay_0xA5_1', 1, '_chargeEndHalfDay', 1.0, 0.0, 1),
 'ivi_ChargeEndTimeHour': ('ivi_ChargeEndTimeHour_0xA5_1', 1, '_chargeEndHour', 1.0, 0.0, 4),
 'ivi_ChargeEndTimeMinute': ('ivi_ChargeEndTimeMinute_0xA5_1', 1, '_chargeEndMinute', 1.0, 0.0, 6),
 'ivi_ChargeStartTimeHalfDay': ('ivi_ChargeStartTimeHalfDay_0xA5_1',
                                1,
                                '_chargeStartHalfDay',
                                1.0,
                                0.0,
                                1),
 'ivi_ChargeStartTimeHour': ('ivi_ChargeStartTimeHour_0xA5_1', 1, '_chargeStartHour', 1.0, 0.0, 4),
 'ivi_ChargeStartTimeMinute': ('ivi_ChargeStartTimeMinute_0xA5_1', 1, '_chargeStartMinute', 1.0, 0.0, 6),
 'ivi_chargeFormSet': ('ivi_chargeFormSet_0xA5_1', 1, 'chargeForm', 1.0, 0.0, 2),
 'vcu_chargePortIsConnected': ('vcu_chargePortIsConnected_0x111_1', 3, 'chargeConnected', 1.0, 0.0, 1),
 'vcu_remainingMileage': ('vcu_remainingMileage_0x561_1', 0, 'batteryRange', 1.0, 0.0, 10),
 'vcu_remainingMileageReal': ('vcu_remainingMileageReal_0x330_1', 1, 'batteryRangeReal', 1.0, 0.0, 10)}
# X temperature feedback is AC driver setpoint, not VT remote-command echo.
PUBLIC_SIGNALS.update({
 'ac_driverTempC':('ac_driverTempC_0x3B6_1',1,'hvacTemperature',0.5,15.5,5),
 'BCM_GlassHeatSta':('BCM_GlassHeatSta_0x3C1_1',1,'hvacDefrost',1.0,0.0,1),
})
for key,(name,group,ui,factor,offset,bits) in PUBLIC_SIGNALS.items():
 SIGNALS[key]=(name,group)
MARKERS={0:('gw_vin_frame_0x4FA_1',),3:('vcu_111_RollingCounter_0x111_1',),
         1:('bms_114_Rollingcounter_0x114_1','BMS_3A4_RollingCounter_0x3A4_1')}

# Same validated physical ranges as the shared C collector.
PUBLIC_BOUNDS = {'batteryVoltage':(0,800),'batteryCurrent':(-600,1000),
 'batteryTemperature':(-40,150),'batteryHealth':(0,100),'chargeLimit':(50,100),
 'chargeCurrentLimit':(5,68),'chargeBmsState':(0,9),'chargeAcState':(0,7),
 'chargeDcState':(0,7),'auxVoltage':(0,25),'auxSOC':(0,100),'chargeForm':(0,3)}

class State(object):
 def __init__(self,read,lookup,clock,wall=time.time):
  self.read=read;self.clock=clock;self.wall=wall
  self.previous={};self.updated={};self.observed={};self.cached={};self.deliveries=0
  for name,group in list(SIGNALS.values())+[(name,g) for g,names in MARKERS.items() for name in names]:
   if lookup(name)!=group:raise Failure('profile_unavailable')
 def marker(self,group):
  result=tuple(self.read(n) for n in MARKERS[group])
  if any(v is None or not 0<=v<=15 for v in result):raise Failure('data_unavailable')
  return result
 def snapshot(self):
  for group in MARKERS:
   try:before=self.marker(group)
   except Failure:
    if group==0:continue
    raise
   values={key:self.read(name) for key,(name,g) in SIGNALS.items() if g==group}
   after=self.marker(group)
   if before!=after:continue # Don't mix two group updates in one snapshot.
   if any(v is None for v in values.values()):raise Failure('data_unavailable')
   previous=self.previous.get(group);self.previous[group]=after
   if previous is not None and previous!=after:
    self.deliveries+=1
    self.updated[group]=self.clock();self.observed[group]=int(self.wall()*1000)
    self.cached.update(values)
  if any(g not in self.updated or not 0<=self.clock()-self.updated[g]<2 for g in (1,3)):
   raise Failure('data_unavailable')
  if any(self.cached['bcm_window'+side+'Sts'] not in (0,1,2,3,4,5) for side in ('LF','RF','LR','RR')):
   raise Failure('data_unavailable')
  if any(not 0<=self.cached['BCM_'+side+'WindowHorizontalSts']<=100 for side in ('FL','FR','RL','RR')):
   raise Failure('data_unavailable')
  return {'source':'x-oem-shared-groups','lastCANAt':min(self.observed[g] for g in (1,3)),
          'raw':{k:v for k,v in self.cached.items() if SIGNALS[k][1] in self.updated and self.clock()-self.updated[SIGNALS[k][1]]<2 and not (k=='bcm_failCode' and v==255)},
          'rawTimes':{key:self.observed[group] for key,(name,group) in SIGNALS.items() if group in self.observed}}

 def control_snapshot(self):
  q=self.snapshot()
  if q['raw']['bcm_remoteForbidden']!=0:raise Failure('state_blocked')
  return q
 def public_snapshot(self):
  q=self.snapshot();raw=q['raw'];times=q['rawTimes'];values={'climateMode':'one-touch-x'};field_times={'climateMode':q['lastCANAt']}
  boolean_fields={'keyInCar','chargeConnected','chargeFlap','hvacDefrost','hvacCool','hvacHeat','hvacOn','hood','doorFL','doorFR','doorRL','doorRR'}
  for key,(name,group,ui,factor,offset,bits) in PUBLIC_SIGNALS.items():
   # Virgin X reports zero here while the cluster reports 141 km. No
   # originating 0x330 delivery has been verified; do not publish cached zero.
   if ui=='batteryRangeReal':
    values[ui]=None;field_times[ui]=q['lastCANAt']
    continue
   v=raw.get(key)
   if v is None or not 0<=v<(1<<bits):continue
   if (ui.startswith('tire') or ui in ('battery','fuel','batteryRange','batteryRangeReal','fuelRange','outside','cabin')) and v==(1<<bits)-1:continue
   physical=v*factor+offset
   if ui in boolean_fields:
    if v not in (0,1):continue
    physical=bool(v)
   if ui.endswith('Psi'):physical*=14.5037738
   if ui=='battery' and not 0<=physical<=100:continue
   if ui in PUBLIC_BOUNDS and not PUBLIC_BOUNDS[ui][0]<=physical<=PUBLIC_BOUNDS[ui][1]:continue
   values[ui]=physical;field_times[ui]=times[key]
  if values.get('chargeForm') in (1,2):
   values['chargeScheduled']=values['chargeForm']==2
   field_times['chargeScheduled']=field_times['chargeForm']
  for part in ('Start','End'):
   keys=['_charge'+part+unit for unit in ('Hour','Minute','HalfDay')]
   h,m,half=[values.pop(key,None) for key in keys]
   at=[field_times.pop(key,None) for key in keys]
   if None not in (h,m,half) and 1<=h<=12 and 0<=m<=59 and half in (0,1):
    values['charge'+part]='%02d:%02d'%(int(h)%12+int(half)*12,int(m))
    field_times['charge'+part]=min(at)
  ac=values.pop('_acConnected',None);dc=values.pop('_dcConnected',None)
  ac_at=field_times.pop('_acConnected',None);dc_at=field_times.pop('_dcConnected',None)
  if ac==1 or dc==1:
   values['chargeConnected']=True
   field_times['chargeConnected']=ac_at if ac==1 else dc_at
  elif ac==0 and dc==0:
   values['chargeConnected']=False
   field_times['chargeConnected']=min(ac_at,dc_at)
  charging=values.pop('_chargeState',None);charging_at=field_times.pop('_chargeState',None)
  if charging in (1,2,3,4,5) and 'chargeConnected' in values:
   for key,value in [('charging',values['chargeConnected'] and charging in (1,2)),('chargeComplete',values['chargeConnected'] and charging==4)]:
    values[key]=value;field_times[key]=min(charging_at,field_times['chargeConnected'])
  if 'bcm_lowBeamSts' in raw and 'bcm_highBeamSts' in raw:
   values['lights']=raw['bcm_lowBeamSts']==1 or raw['bcm_highBeamSts']==1
   field_times['lights']=min(times['bcm_lowBeamSts'],times['bcm_highBeamSts'])
  for side,oem in [('FL','LF'),('FR','RF'),('RL','LR'),('RR','RR')]:
   key='BCM_'+side+'WindowHorizontalSts';position=raw[key]
   if 0<=position<=100:
    values['window'+side]='closed' if position==0 else ('vent' if position==10 else 'open')
    field_times['window'+side]=times[key]
  for ui,key in [('trunk','pot_tailgateOpenSts'),('locked','bcm_doorFLLockSts')]:
   if raw.get(key) in (0,1):values[ui]=raw[key]==0;field_times[ui]=times[key]
  if raw.get('bcm_sunroofSts') in range(7):
   v=raw['bcm_sunroofSts'];values['sunroof']='closed' if v==3 else ('vent' if v==0 else 'open')
   field_times['sunroof']=times['bcm_sunroofSts']
  values['power']='ready' if raw['vcu_ready']==1 else ('sleep' if raw['bcm_pepsPowerMode']==1 else 'on')
  field_times['power']=min(times['vcu_ready'],times['bcm_pepsPowerMode'])
  q.update(values=values,fieldTimes=field_times,observedAt=int(self.wall()*1000),canMessages=self.deliveries)
  return q
