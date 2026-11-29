#!/usr/bin/env python
# Python 2.7/3 compatible. Native VNS ABI from the X and C direct-command probes.
from __future__ import print_function
import ctypes as C, os, sys, json, hashlib, struct, time, threading, subprocess, fcntl
P=C.c_void_p; I=C.c_int; B=C.c_ubyte
PROFILES={
 ('c12b887d5981052f1b44f3c583e5e60953d674596676b45e6b78f6f49d75729c','543c6fdb1b70921bc17ac71ad7738e4d5772d187d29cdd5abd0565354b2c3b72'):(32,False),
 ('193d4f764c952c7e177f4afae92634402ae237a439ae1d5693c0ba6b5f3a1420','920d73326a61c10faf218783595b18120a5f182daaecdf2c5ceb31254be33828'):(24,True)}
def digest(p):
 with open(p,'rb') as f:return hashlib.sha256(f.read()).hexdigest()
_charge_names=None
def charge_signal_name(name):
 global _charge_names
 if _charge_names is None:
  # Use the installed service's exact signal literals, not the marketing ROM name.
  with open('/mnt/hirain_app/usr/bin/reservecontrol','rb') as f:
   literals=set(f.read().split(b'\0'))
  _charge_names=literals
 for candidate in (name,name+'_0x7E_1'):
  if candidate.encode('ascii') in _charge_names:return candidate
 raise RuntimeError('OEM charge signal unavailable: '+name)
def reserve_call(method,*args):
 if method in ('get_charge_signal','send_can_signal'):
  args=(args[0],charge_signal_name(args[1]))+args[2:]
 address=os.environ.get('VI_OEM_BUS_ADDRESS')
 if not address:raise RuntimeError('OEM bus unavailable')
 process=subprocess.Popen(['busctl','--timeout=500ms','--address='+address,'call',
  'gdbus.app.reservecontrol','/gdbus/app/reservecontrol','gdbus.app.reservecontrol',method]+list(args),stdout=subprocess.PIPE,stderr=subprocess.PIPE)
 # Also bound process lifetime if busctl itself stalls outside its D-Bus timeout.
 def kill():
  try:process.kill()
  except OSError:pass
 timer=threading.Timer(.8,kill);timer.daemon=True;timer.start()
 try:
  out,err=process.communicate()
  if process.returncode:raise RuntimeError('OEM charge service failed or timed out')
  return out.decode('ascii').strip()
 finally:timer.cancel()
def charge_time(value):
 if not isinstance(value,str):
  try:value=value.encode('ascii')
  except Exception:raise ValueError('invalid charge time')
 if len(value)!=5 or value[2]!=':' or not (value[:2]+value[3:]).isdigit():raise ValueError('invalid charge time')
 h,m=int(value[:2]),int(value[3:])
 if not 0<=h<=23 or not 0<=m<=59:raise ValueError('invalid charge time')
 return h,m
def reserve_limit(q):
 target=q.get('percent')
 if type(target)!=int or not 60<=target<=100 or target%5:raise ValueError('invalid charge limit')
 settings=q.get('settings',{})
 enabled=settings.get('chargeScheduled')
 if type(enabled)!=bool:raise ValueError('missing existing schedule')
 preserve=dict(q,enabled=enabled,start=settings.get('chargeStart'),end=settings.get('chargeEnd'))
 changes,expected=schedule_plan(preserve,preserve_times=True)
 expected['chargeLimit']=target
 # OEM syncMaxSoc can rebuild outputs from its older local configuration.
 # Wait for that feedback, then restore the complete previously observed schedule.
 reserve_apply(q,[('tbox_MaxChargeSOCSet',target)],{'chargeLimit':target})
 return reserve_apply(q,changes,expected)
def schedule_plan(q,preserve_times=False):
 enabled=q.get('enabled')
 if type(enabled)!=bool:raise ValueError('invalid charge schedule')
 changes=[];expected={'chargeScheduled':enabled,'chargeForm':2 if enabled else 1}
 if enabled or preserve_times and q.get('start') and q.get('end'):
  start,end=q.get('start'),q.get('end')
  if start==end:raise ValueError('empty charge interval')
  for part,value in [('Start',start),('End',end)]:
   h,m=charge_time(value)
   for suffix,n in [('HalfDay',h//12),('Hour',(h+11)%12+1),('Minute',m),('Valid',1)]:
    changes.append(('tbox_Charge'+part+'Time'+suffix,n))
   expected['charge'+part]=value
 # OEM setupOutputSignals: form2 means scheduled, form1 immediate.
 # reservationChargeMode is repeat, NOT the active schedule selector.
 changes += [('tbox_reservationChargeMode',1 if enabled else 0),('tbox_ChargeFormSet',2 if enabled else 1)]
 return changes,expected
def reserve_schedule(q):
 changes,expected=schedule_plan(q)
 return reserve_apply(q,changes,expected)
def reserve_apply(q,changes,expected):
 # Same OEM service contract attempted on all ROMs; never infer success from i0.
 lock=open('/data/vi-remote/vehicle-command.lock','a')
 try:fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
 except Exception:lock.close();raise
 def set_signal(name,value):
  if reserve_call('send_can_signal','sd',name,str(value))!='i 0':raise RuntimeError('OEM charge write rejected')
 def observed(since):
  try:
   with open('/data/vi-remote/snapshot.json') as f:snap=json.load(f)
   return all(since<=snap.get('fieldTimes',{}).get(k,0)<=time.time()*1000+1000 and snap.get('values',{}).get(k)==v for k,v in expected.items())
  except (IOError,ValueError):return False
 try:
  if reserve_call('get_charge_signal','s','tbox_ChargeSetEnable')!='d 0':raise RuntimeError('OEM charge settings busy')
  for name,value in changes:
   if q['deadline']-time.time()*1000<2200:raise RuntimeError('insufficient command lifetime')
   set_signal(name,value)
  started=time.time()*1000
  try:
   set_signal('tbox_ChargeSetEnable',1)
   until=min(started+2500,q['deadline']-2000)
   while time.time()*1000<until and not observed(started):time.sleep(.1)
  finally:
   try:set_signal('tbox_ChargeSetEnable',0)
   except Exception:set_signal('tbox_ChargeSetEnable',0)
  while time.time()*1000<q['deadline']-250:
   if observed(started):return {'status':'confirmed','path':'reservecontrol','observed':expected}
   time.sleep(.1)
  raise RuntimeError('charge settings not confirmed by fresh vehicle telemetry')
 finally:
  fcntl.flock(lock,fcntl.LOCK_UN);lock.close()
def run():
 base=os.environ.get('VI_VNS_LIB','/mnt/hirain_app/usr/lib')
 q=None
 if '--probe' not in sys.argv:
  q=json.loads(sys.stdin.readline(4096))
  if not 0<q.get('deadline',0)-time.time()*1000<=7000:raise ValueError('expired command')
  if q.get('action')=='limit':return reserve_limit(q)
  if q.get('action')=='schedule':return reserve_schedule(q)
 offset,old=PROFILES[(digest(base+'/libvns.so'),digest(base+'/libhcore.so'))]
 v=C.CDLL(base+'/libvns.so',mode=C.RTLD_GLOBAL)
 core=C.CDLL(base+'/libhcore.so',mode=C.RTLD_GLOBAL)
 def fn(lib,n,args,ret=I):
  f=getattr(lib,n);f.argtypes=args;f.restype=ret;return f
 obj=C.create_string_buffer(256)
 fn(v,'_ZN8ProxyLib8VnsProxyC1Ev',[P],None)(obj)
 h=fn(v,'_ZN8ProxyLib8VnsProxy7vnsOpenEv',[P],P)(obj)
 if not h:raise RuntimeError('vnsOpen failed')
 connected=threading.Event();receipt=threading.Event();result=[];request=(os.getpid()%60000)+1
 M=C.CFUNCTYPE(I,P,P,I)
 @M
 def manager(dst,src,op):
  if op==2:C.memmove(dst,src,16)
  return 0
 D=C.CFUNCTYPE(None,P,P,P,P,P)
 @D
 def data(a,s,t,p,u):
  if not old and C.cast(t,C.POINTER(I))[0]==21:
   rid,status,error=struct.unpack('<HBB',C.string_at(p+0x148,4))
   if rid==request:result[:]=[status,error];receipt.set()
 O=C.CFUNCTYPE(None,P,P,P)
 @O
 def opened(a,s,u):connected.set()
 E=C.CFUNCTYPE(None,P,P,P,P,P)
 @E
 def error(a,s,c,msg,u):pass
 def function(inv):
  a=(P*4)();a[2]=C.cast(manager,P).value;a[3]=C.cast(inv,P).value;return a
 fs=[function(data),function(opened),function(error)]
 name=C.create_string_buffer(('VIBattery'+str(os.getpid())).encode('ascii'))
 st=(C.c_ulonglong*4)(C.addressof(name),len(name.value),len(name.value),0)
 session=fn(v,'_ZN8ProxyLib8VnsProxy14vnsSessionOpenEPvRKNSt7__cxx1112basic_stringIcSt11char_traitsIcESaIcEEESt8functionIFvS1_14_vns_data_typeR18_vns_data_package_S1_EESA_IFvS1_S1_EESA_IFvS1_iPKcS1_EES1_',[P,P,P,P,P,P,P],P)(obj,h,st,fs[0],fs[1],fs[2],None)
 if not session or not connected.wait(2):raise RuntimeError('VNS session unavailable')
 fn(v,'_ZN8ProxyLib8VnsProxy14vnsSendCanDataEPvRK12__can_data__',[P,P,P],B)
 if '--probe' in sys.argv:return {'status':'ready','abi':'archive' if old else 'X'}
 if q.get('canID')!=126 or len(q.get('data',[]))!=8 or any(type(x)!=int or not 0<=x<=255 for x in q['data']):raise ValueError('invalid battery frame')
 if not 0<q.get('deadline',0)-time.time()*1000<=7000:raise ValueError('expired command')
 # The charge frame is a settings CAN message, not a BCM remote-auth command.
 # CANDataHeader is 16 bytes; __can_data__ contains the data pointer at +16.
 payload=C.create_string_buffer(struct.pack('8B',*q['data']))
 packet=C.create_string_buffer(struct.pack('<IIIHHQ',126,0,0,1,8,C.addressof(payload)))
 if time.time()*1000>=q['deadline']:raise ValueError('expired command')
 send=fn(v,'_ZN8ProxyLib8VnsProxy14vnsSendCanDataEPvRK12__can_data__',[P,P,P],B)
 # Audited installed archive ABI returns TerminalSession::sendCANData boolean.
 # Keep the other profile unchanged until its implementation is independently checked.
 result=send(obj,session,packet)
 return {'status':'accepted' if (result==1 if old else result==0) else 'failed','nativeCode':int(result)}

if __name__=='__main__':
 try:r=run()
 except Exception as e:r={'status':'failed','detail':str(e)}
 print('VI_RESULT '+json.dumps(r));sys.stdout.flush()
 # Native callback objects live until process exit (no ctypes teardown race).
 os._exit(0 if r['status'] in ('ready','accepted','confirmed') else 1)
