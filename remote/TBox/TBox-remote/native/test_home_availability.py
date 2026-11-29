import sys,json,time
from pathlib import Path
root=Path(__file__).resolve().parents[4];sys.path.insert(0,str(root/'remote/TBox/TBox-remote/telemetry-payload'))
import control_engine as e
p=next(p for p in json.loads((root/'remote/TBox/TBox-remote/telemetry-payload/control-plans.json').read_text()) if p['name']=='VT-C')
now=int(time.time()*1000)
raw={'BCM_ShieldKeyDetection':0,'vcu_ready':0,'vcu_gear':0,'bcm_pepsPowerMode':1,'bcm_remoteMode':0,'bcm_doorFLLockSts':0,'bcm_hazardLightSts':0,'pot_tailgateOpenSts':1,'bcm_sunroofSts':3,'vcu_hvState':0}
for s in ['LF','RF','LR','RR']:raw['bcm_window'+s+'Sts']=2
for s in ['FL','FR','RL','RR']:raw['BCM_'+s+'WindowHorizontalSts']=0
def snapshot(**overrides):
 r=dict(raw,**overrides);return {'lastCANAt':now,'raw':r,'rawTimes':{k:now for k in r}}
def availability(**kwargs):return e.availability(p,snapshot(**kwargs))['commands']
a=availability();assert a['5:1']['available'] and a['1:2']['available'] and a['56:0']['available'];assert a['10:1']['reason']=='already'
assert availability(bcm_doorFLLockSts=1)['1:2']['reason']=='lock_required'
a=availability(bcm_pepsPowerMode=2,bcm_remoteMode=0);assert a['5:1']['reason']=='power_mode' and a['1:2']['reason']=='power_mode';assert a['8:2']['available']
assert availability(bcm_pepsPowerMode=2,bcm_remoteMode=2)['5:1']['available']
assert all(a['reason']=='park_required' for a in availability(vcu_gear=1).values())
assert all(a['reason']=='ready_off_required' for a in availability(vcu_ready=1).values())
s=snapshot();s['rawTimes']['vcu_gear']=now-3001;assert all(a['reason']=='data_unavailable' for a in e.availability(p,s)['commands'].values())
# Ordered OR branches: a missing remote-mode signal is irrelevant when power is off.
s=snapshot();del s['raw']['bcm_remoteMode'];assert e.availability(p,s)['commands']['5:1']['available']
# Read-only projection agrees with the interpreter for the selected OEM preconditions.
for power in [0,1,2,3]:
 for mode in [0,2]:
  s=snapshot(bcm_pepsPowerMode=power,bcm_remoteMode=mode)
  for cid in e.HOME_COMMANDS:
   c=next(c for c in p['commands'] if c['id']==cid)
   try:
    changed=False
    for step in c['steps']:
     atom=p['atoms'][step['name']];e.check(atom['pre'],s,step['name'],'pre');changed=e.check(atom['execute'],s,step['name'],'execute') or changed
    expected=changed
   except e.Failure:expected=False
   assert e.availability(p,s)['commands'][cid]['available']==expected,(cid,power,mode)
print('PASS VT-C availability: power/remote/lock/P/READY/freshness and OEM branch parity')
