# -*- coding: utf-8 -*-
"""OEM atom interpreter. Snapshot readback, not native receipts, confirms state."""
from __future__ import print_function
import hashlib,json,os,sys,time,operator,fcntl
from control_parameters import validate,frames
from climate_commands import command as climate_command,activation_atom,battery_status,battery_percent
BASE='/data/vi-remote'
class Failure(Exception):
 def __init__(self,status,atom='',code='',reason=''):
  self.status=status;self.atom=atom;self.code=code;self.reason=reason or status

def profile():
 with open(os.path.join(os.path.dirname(__file__),'control-plans.json')) as f:plans=json.load(f)
 paths={
  'control_command.xml':['/mnt/hirain_conf/app/remotecontrol/control_command.xml','/mnt/hirain_app/usr/etc/remotecontrol/control_command.xml','/mnt/hirain_app/etc/remotecontrol/control_command.xml','/usr/etc/remotecontrol/control_command.xml','/etc/remotecontrol/control_command.xml'],
  'control_atoms.xml':['/mnt/hirain_conf/app/remotecontrol/control_atoms.xml','/mnt/hirain_app/usr/etc/remotecontrol/control_atoms.xml','/mnt/hirain_app/etc/remotecontrol/control_atoms.xml','/usr/etc/remotecontrol/control_atoms.xml','/etc/remotecontrol/control_atoms.xml'],
  'can-in.xml':['/etc/vns/dbc/can-in.xml','/mnt/hirain_app/etc/vns/dbc/can-in.xml']}
 hashes={}
 for name,candidates in paths.items():
  for path in candidates:
   if os.path.isfile(path):
    with open(path,'rb') as f:hashes[name]=hashlib.sha256(f.read()).hexdigest()
    break
 for p in plans:
  if p['hashes']==hashes:return p
 raise Failure('profile_unavailable')

def snapshot():
 try:
  with open(BASE+'/snapshot.json') as f:q=json.load(f)
 except (IOError,ValueError):raise Failure('data_unavailable')
 now=time.time()*1000
 if not 0<=now-q.get('lastCANAt',0)<3000:raise Failure('data_unavailable',code='can_age_ms='+str(int(now-q.get('lastCANAt',0))))
 return q

def value(s,k,after=0):
 at=s.get('rawTimes',{}).get(k,0)
 if at<=after or not 0<=time.time()*1000-at<3000 or k not in s.get('raw',{}):return None
 return s['raw'][k]
OPS={'equal':operator.eq,'unequal':operator.ne,'greater':operator.gt,'less':operator.lt,'greater_equal':operator.ge,'less_equal':operator.le}
def match(c,s,after=0):
 results=[]
 for item in c['items']:
  v=value(s,item['signal'],after)
  results.append(None if v is None else OPS[item['relation']](v,float(item['value'])))
 if False in results:return False
 return None if None in results else True

def check(conditions,s,atom,phase):
 if not conditions:return True
 # OEM conditions are ordered OR branches, each branch is an AND.
 for c in conditions:
  m=match(c,s)
  if m is None:
   missing=[i['signal']+':'+str(int(time.time()*1000-s.get('rawTimes',{}).get(i['signal'],0))) for i in c['items'] if value(s,i['signal']) is None]
   raise Failure('data_unavailable',atom,'stale_ms='+','.join(missing))
  if m:
   if c['value']=='pass':return True
   if phase=='execute':return False
   raise Failure('state_blocked',atom,c.get('code',''),condition_reason(c['items']))
 raise Failure('state_blocked',atom,reason=condition_reason([i for c in conditions for i in c['items']]))

def condition_reason(items):
 signals=[i['signal'] for i in items]
 if any('window' in k.lower() for k in signals):return 'windows_open'
 if signals and all(k=='ac_ambientTemp' for k in signals):return 'ambient_warm'
 if any('LockSts' in k for k in signals) and not any('PowerMode' in k for k in signals):return 'lock_required'
 if any('PowerMode' in k or 'remoteMode' in k for k in signals):return 'power_mode'
 return 'state_blocked'

def stationary(s):
 ready=value(s,'vcu_ready');gear=value(s,'vcu_gear')
 if ready is None or gear is None:raise Failure('data_unavailable')
 if gear!=0:raise Failure('state_blocked',reason='park_required')
 if ready!=0:raise Failure('state_blocked',reason='ready_off_required')

def command_stationary(p,ident,s):
 if p['name'] in ('Original-X','VT-C','Official-C-2.2.2') and ident in ('10:0','10:1','5:1','1:2'):return
 stationary(s)

def execute(send,transport_deadline=None,snapshot_reader=None):
 read_snapshot=snapshot_reader or snapshot
 lock=open(BASE+'/vehicle-command.lock','a')
 try:fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
 except IOError:raise Failure('busy')
 q=json.loads(sys.stdin.readline(4096));p=profile()
 commands={c['id']:c for c in p['commands']}
 command=commands.get(q.get('command'))
 if not command:command=climate_command(p,q.get('command',''),q.get('parameters') or {})
 if not command:raise Failure('invalid')
 if command['unsupported']:raise Failure(command['unsupported'])
 try:params=validate(q.get('parameters') or {})
 except (ValueError,TypeError):raise Failure('invalid')
 if command.get('climate_parameters'):
  params={k:v for k,v in params.items() if k=='temperature'}
 steps=[]
 for item in command['steps']:
  step=dict(item)
  if step.get('name_optional'):
   key='option'+step['optional_position']
   if key not in params:raise Failure('invalid',step['name'])
   if params[key]==1:step['name']=step['name_optional']
  if step['name'] not in p['atoms'] or p['atoms'][step['name']]['unsupported']:raise Failure('profile_unavailable',step['name'])
  step.pop('name_optional',None);steps.append(step)
 if 'temperature' in params and q['command'].split(':')[0] in ('33','48','49','52'):
  if 'ac_ctrl' not in p['atoms'] or p['atoms']['ac_ctrl']['unsupported']:raise Failure('profile_unavailable','ac_ctrl')
  steps.append({'name':'ac_ctrl'})
 deadline=q.get('deadline',0)
 if not 0<deadline-time.time()*1000<=180000:raise Failure('expired')
 end=time.time()+min(170,(deadline-time.time()*1000)/1000)
 if transport_deadline is not None:transport_deadline(end)
 cleanup=[];sent=[];unverified=[];current=''
 wait=min(end,time.time()+30)
 while True:
  try:
   initial_snapshot=read_snapshot()
   if any(activation_atom(step['name'],params) for step in steps) and value(initial_snapshot,'bms_SOC') is None:raise Failure('data_unavailable',code='battery_not_fresh')
   break
  except Failure:
   if time.time()>=wait:raise
   time.sleep(.2)
 for key in command.get('require_zero',[]):
  actual=value(initial_snapshot,key)
  if actual is None:raise Failure('data_unavailable')
  if actual!=0:raise Failure('state_blocked',reason='opposite_seat_mode')
 def battery_guard(s):
  reason=battery_status(battery_percent(p['name'],value(s,'bms_SOC')))
  if reason:raise Failure('state_blocked' if reason=='battery_low' else reason,reason=reason)
 # Check before any recipe side effects, and again before each energizing atom.
 if any(activation_atom(step['name'],params) for step in steps):battery_guard(initial_snapshot)
 def atom(name,rollback=False):
  a=p['atoms'][name]
  if p['name']=='Original-X' and command.get('climate_parameters') and not a['result']:
   feedback={'cool_start':('AC_OneTouchCoolSts',1),'cool_stop':('AC_OneTouchCoolSts',0),'heat_start':('AC_OneTouchHeatSts',1),'heat_stop':('AC_OneTouchHeatSts',0),'DrSeatHeat_close':('dscu_fsvh_drSeatHeatSts',0),'PassSeatHeat_close':('dscu_fsvh_passSeatHeatSts',0)}.get(name.replace('x_climate_',''))
   if name in ('DrSeatHeat_lv2','PassSeatHeat_lv2'):
    feedback=('dscu_fsvh_'+('dr' if name.startswith('Dr') else 'pass')+'SeatHeatSts',2)
   if feedback:
    a=dict(a,timeout=10000,result=[dict(value='pass',items=[dict(signal=feedback[0],relation='equal',value=str(feedback[1]))])])
  if time.time()+a['timeout']/1000.0>=end:raise Failure('unconfirmed',name)
  s=read_snapshot();command_stationary(p,q.get('command'),s)
  if activation_atom(name,params):battery_guard(s)
  check(a['pre'],s,name,'pre')
  if not check(a['execute'],s,name,'execute'):return False
  since=time.time()*1000
  try:payload=frames(a,params,s)
  except ValueError as e:raise Failure('data_unavailable' if str(e)=='shared_frame_unavailable' else 'invalid',name)
  if payload:
   try:send(payload,a['auth'])
   except Exception as e:
    from mpu_auth import AuthError
    code=str(e) if isinstance(e,AuthError) and str(e) in ('device_key_unavailable','fresh_challenge_timeout','auth_deadline','request_rejected','response_rejected') else ''
    # BCM may execute during its existing authenticated window without a new
    # challenge. Never replay a response or resend: only fresh actual feedback
    # for this specific X climate atom may confirm it below.
    if not (p['name']=='Original-X' and command.get('climate_parameters') and code=='fresh_challenge_timeout' and a['result']):raise Failure('failed',name,code)
   sent.append(name)
  limit=min(end,time.time()+a['timeout']/1000.0)
  while time.time()<limit:
   time.sleep(.15)
   s=read_snapshot();command_stationary(p,q.get('command'),s)
   if not a['result']:continue
   for c in a['result']:
    if c['value']=='pass' and match(c,s,since) is True:return bool(payload)
   # State-mismatch error branches apply at timeout; not while a motor is moving.
   for c in a['result']:
    if c.get('code')=='signal' and match(c,s,since) is True:
     raise Failure('failed',name,str(value(s,'bcm_failCode',since)))
  if not a['result']:
   if payload:unverified.append(name)
   return bool(payload)
  raise Failure('unconfirmed',name)
 if any(step.get('only_if_hvac_off') for step in steps):
  initial_hvac=value(initial_snapshot,'ac_systemOnOffSts')
  if initial_hvac not in (0,1):raise Failure('data_unavailable')
 if q.get('command') in ('900:5','900:6') and value(initial_snapshot,'ac_systemOnOffSts')!=1:raise Failure('state_blocked',reason='climate_off')
 try:
  for step in steps:
   if step.get('only_if_signal'):
    actual=value(read_snapshot(),step['only_if_signal'])
    if actual not in (0,1):raise Failure('data_unavailable',step['name'])
    if actual!=step['only_if_value']:continue
   if step.get('only_if_hvac_off') and initial_hvac==1:continue
   current=step['name']
   if step.get('name_optional'):
    key='option'+step['optional_position']
    if key not in params:raise Failure('invalid',current)
    if params[key]==1:current=step['name_optional']
   changed=atom(current)
   if step.get('cancel')=='yes' and (changed or not p['atoms'][current]['frames']):cleanup.append(step['cancel_option'])
  status='confirmed' if sent else 'already'
  if unverified:status='accepted'
  return dict(status=status,profile=p['name'],atoms=sent)
 except Failure as e:
  # Only undo steps this request actually changed, with fresh OEM checks.
  undone=[]
  for name in reversed(cleanup):
   if name=='power_off' and 'power_on' not in sent:continue
   try:atom(name,True);undone.append(name)
   except Exception:break
  return dict(status=e.status,atom=e.atom,code=e.code,reason=e.reason,submitted=sent,cleanup=undone)

if __name__=='__main__':
 try:
  p=profile();result={'status':'ok','commands':[dict(id=c['id'],label=c['label'],available=not c['unsupported']) for c in p['commands']]}
 except Failure as e:result={'status':e.status,'commands':[]}
 print('VI_RESULT '+json.dumps(result))


HOME_COMMANDS=('5:1','1:2','10:0','10:1','11:1','11:0','8:2','8:0','9:2','9:0','56:0')
def availability(p,s):
 # Read-only: same ordered conditions and freshness as execute(), no native send.
 result={};commands={c['id']:c for c in p['commands']}
 for cid in HOME_COMMANDS:
  try:
   c=commands.get(cid)
   if not c:raise Failure('profile_unavailable')
   if c['unsupported']:raise Failure(c['unsupported'])
   if not 0<=time.time()*1000-s.get('lastCANAt',0)<3000:raise Failure('data_unavailable')
   command_stationary(p,cid,s);changed=False
   for step in c['steps']:
    a=p['atoms'][step['name']]
    if a['unsupported']:raise Failure(a['unsupported'])
    check(a['pre'],s,step['name'],'pre')
    if check(a['execute'],s,step['name'],'execute'):changed=True
   result[cid]={'available':changed,'reason':'' if changed else 'already'}
  except Failure as e:result[cid]={'available':False,'reason':e.reason}
 return {'observedAt':int(time.time()*1000),'commands':result}
