"""Read-only differential oracle from the retained, previously tested Python code."""
import sys,json,random,importlib.util,struct,time
from pathlib import Path
root=Path(__file__).resolve().parents[1]/'telemetry-payload'
sys.path.insert(0,str(root))
import control_parameters as parameters,climate_commands as climate,mpu_auth as auth,control_engine as engine,x_state
plans=json.loads((root/'control-plans.json').read_text())
def load(name):
 spec=importlib.util.spec_from_file_location(name,root/(name+'.py'));m=importlib.util.module_from_spec(spec);spec.loader.exec_module(m);return m
battery=load('vns-battery');sms=load('sms-pdu');location=load('location-read')
random.seed(77)
vectors={k:[] for k in ('auth','frames','climate','match','schedule','pdu','public')}
for i in range(100):
 key=bytes(random.randrange(256) for _ in range(16));challenge=bytes(random.randrange(256) for _ in range(8))
 vectors['auth'].append(dict(key=key.hex(),challenge=challenge.hex(),answer=auth.response(key,challenge).hex()))
params=[{},dict(temperature=17.5),dict(temperature=23.5),dict(temperature=32.5),dict(power=1,cool=1,driverHeat=3,driverVent=0,passengerHeat=0,passengerVent=2,duration=15)]
engine.time.time=lambda:1000
# Same module instance for control_parameters local time import.
for p in plans:
 for name,a in p['atoms'].items():
  for param in params:
   s=dict(rawFrames={'126':[255,99,47,83,129,201,60,18]},frameTimes={'126':1000000})
   try:out=parameters.frames(a,param,s);error=False
   except ValueError:out=None;error=True
   vectors['frames'].append(dict(profile=p['name'],atom=name,params=param,snapshot=s,out=out,error=error))
  for c in a['pre']+a['execute']+a['result']:
   for value in (0,1,2,255,None):
    s={'raw':{},'rawTimes':{}}
    for item in c['items']:
     if value is not None:s['raw'][item['signal']]=value;s['rawTimes'][item['signal']]=1000000
    vectors['match'].append(dict(condition=c,snapshot=s,out=engine.match(c,s)))
 for code in range(60):
  for param in params+[dict(heat=h,driverHeat=d,driverVent=0,passengerHeat=2,passengerVent=0) for h in (0,1) for d in range(4)]+[dict(temperature=23.5,defrost=1,driverHeat=2,driverVent=0,passengerHeat=0,passengerVent=1)]:
   c=climate.command(p,'900:'+str(code),param)
   if c:
    c={k:c[k] for k in ('id','climate_parameters','steps','require_zero') if k in c}
    if not c.get('require_zero'):c.pop('require_zero',None)
    for step in c['steps']:
     for k in list(step):
      if not step[k] and k!='only_if_value':step.pop(k)
   vectors['climate'].append(dict(profile=p['name'],id='900:'+str(code),params=param,out=c))
for enabled in (False,True,None):
 for start,end in [('00:00','23:59'),('12:01','00:01'),('23:00','07:00'),('24:00','01:00'),('01:00','01:00'),(None,None)]:
  for preserve in (False,True):
   q=dict(enabled=enabled,start=start,end=end)
   try:changes,expected=battery.schedule_plan(q,preserve);out=dict(changes=changes,expected=expected);error=False
   except (ValueError,TypeError):out=None;error=True
   vectors['schedule'].append(dict(request=q,preserve=preserve,out=out,error=error))
def pdu(body,header=b''):
 data=(bytes([len(header)])+header if header else b'')+body.encode('utf-16-be')
 return b'\0'+bytes([64 if header else 0])+bytes.fromhex('04912143000862110221436500')+bytes([len(data)])+data
valid=pdu('سلام تست ۱۲۳ 😀')
for b in [valid]+[valid[:n] for n in range(len(valid))]+[pdu('تست',bytes([0,3,7,2,1])),pdu('الف',bytes([8,4,0,9,2,2]))]+[bytes(random.randrange(256) for _ in range(random.randrange(0,200))) for _ in range(300)]:
 try:s,bod,stamp,part=sms.decode(b);out=dict(sender=s,body=bod,stamp=stamp,part=part);error=False
 except (ValueError,IndexError,UnicodeError,OverflowError):out=None;error=True
 vectors['pdu'].append(dict(raw=b.hex(),out=out,error=error))
for i in range(30):
 raw={k:random.choice([0,1,2,3,5,10,20,100,255,1023]) for k in x_state.SIGNALS}
 for side in ('FL','FR','RL','RR'):raw['BCM_'+side+'WindowHorizontalSts']=random.choice([0,10,50,100])
 q=dict(lastCANAt=1000000,raw=raw,rawTimes={k:1000000 for k in raw})
 obj=object.__new__(x_state.State);obj.snapshot=lambda:q.copy();obj.wall=lambda:1000;obj.deliveries=2
 out=obj.public_snapshot()
 vectors['public'].append(dict(snapshot=q,values=out['values'],times=out['fieldTimes']))
print(json.dumps(vectors,separators=(',',':')))
