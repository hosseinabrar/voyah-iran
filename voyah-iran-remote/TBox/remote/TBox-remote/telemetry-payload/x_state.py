"""Hash-guarded X shared-signal adapter, not a raw CAN timestamp source.

Freshness is witnessed by changing OEM rolling counters in each shared group.
Polling a cached value alone NEVER refreshes its age. This proves group delivery,
not the independent age of every originating CAN frame. Group 0 uses the
changing gateway VIN frame index (1/2/3), never the VIN contents.
"""
import time
from control_engine import Failure

from x_signal_tables import SIGNALS, PUBLIC_SIGNALS, MARKERS, PUBLIC_BOUNDS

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
