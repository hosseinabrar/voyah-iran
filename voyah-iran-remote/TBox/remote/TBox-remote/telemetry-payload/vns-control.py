#!/usr/bin/env python
# Python 2.7/3 compatible. Native VNS ABI from the X and C direct-command probes.
from __future__ import print_function
import ctypes as C, os, sys, json, hashlib, struct, time, threading
P=C.c_void_p; I=C.c_int; B=C.c_ubyte
PROFILES={
 ('c12b887d5981052f1b44f3c583e5e60953d674596676b45e6b78f6f49d75729c','543c6fdb1b70921bc17ac71ad7738e4d5772d187d29cdd5abd0565354b2c3b72'):(32,False),
 ('193d4f764c952c7e177f4afae92634402ae237a439ae1d5693c0ba6b5f3a1420','920d73326a61c10faf218783595b18120a5f182daaecdf2c5ceb31254be33828'):(24,True)}
def digest(p):
 with open(p,'rb') as f:return hashlib.sha256(f.read()).hexdigest()
def run():
 if '--wake-profile' in sys.argv:
  from control_engine import profile
  p=profile()
  return dict(status='ok',profile=p['name'],vehicleWakeKind=2 if p['name'] in ('Original-X','Russian-X') else 3)
 base=os.environ.get('VI_VNS_LIB','/mnt/hirain_app/usr/lib')
 key=(digest(base+'/libvns.so'),digest(base+'/libhcore.so'))
 if key not in PROFILES:
  from control_engine import Failure
  raise Failure('profile_unavailable')
 offset,old=PROFILES[key]
 if '--availability' in sys.argv:
  from control_engine import profile,snapshot,availability
  return dict(status='ok',availability=availability(profile(),snapshot()))
 if '--catalog' in sys.argv:
  from control_engine import profile
  p=profile()
  return {'status':'ok','commands':[dict(id=c['id'],label=c['label'],available=True,parameters=c.get('parameters',False)) for c in p['commands']]}
 v=C.CDLL(base+'/libvns.so',mode=C.RTLD_GLOBAL)
 core=C.CDLL(base+'/libhcore.so',mode=C.RTLD_GLOBAL)
 def fn(lib,n,args,ret=I):
  f=getattr(lib,n);f.argtypes=args;f.restype=ret;return f
 obj=C.create_string_buffer(256)
 fn(v,'_ZN8ProxyLib8VnsProxyC1Ev',[P],None)(obj)
 h=fn(v,'_ZN8ProxyLib8VnsProxy7vnsOpenEv',[P],P)(obj)
 if not h:raise RuntimeError('vnsOpen failed')
 connected=threading.Event()
 did_event=threading.Event();did_result=[];did_pending=[False]
 M=C.CFUNCTYPE(I,P,P,I)
 @M
 def manager(dst,src,op):
  if op==2:C.memmove(dst,src,16)
  return 0
 D=C.CFUNCTYPE(None,P,P,P,P,P)
 @D
 def data(a,s,t,p,u):
  # Original-X public callback: event43, package+0x228, result/error/DID, ByteArray+16.
  # Verified live; the decoder internal package offset is NOT the callback ABI.
  # Copy inside callback; the native package owns the pointer beyond this call.
  if not old and did_pending[0] and C.cast(t,C.POINTER(I))[0]==43:
   try:
    record=p+0x228
    success=C.c_ubyte.from_address(record).value
    error_code=C.c_ushort.from_address(record+2).value
    did=C.c_uint.from_address(record+4).value
    pointer=C.c_void_p.from_address(record+16).value
    if did!=0xf1a0:return
    if success!=1 or error_code!=0 or not pointer:raise ValueError('DID rejected')
    length=fn(core,'_ZNK6hirain9ByteArray4sizeEv',[P],I)(pointer)
    if length!=16:raise ValueError('DID length')
    address=fn(core,'_ZN6hirain9ByteArray4dataEv',[P],P)(pointer)
    if not address:raise ValueError('DID pointer')
    did_result[:]=[C.string_at(address,16)]
   except Exception:did_result[:]=[None]
   did_pending[0]=False;did_event.set()
  # Receipts are not physical confirmation; engine uses fresh CAN readback.
 O=C.CFUNCTYPE(None,P,P,P)
 @O
 def opened(a,s,u):connected.set()
 E=C.CFUNCTYPE(None,P,P,P,P,P)
 @E
 def error(a,s,c,msg,u):pass
 def function(inv):
  a=(P*4)();a[2]=C.cast(manager,P).value;a[3]=C.cast(inv,P).value;return a
 fs=[function(data),function(opened),function(error)]
 name=C.create_string_buffer(('VIControl'+str(os.getpid())).encode('ascii'))
 st=(C.c_ulonglong*4)(C.addressof(name),len(name.value),len(name.value),0)
 session=fn(v,'_ZN8ProxyLib8VnsProxy14vnsSessionOpenEPvRKNSt7__cxx1112basic_stringIcSt11char_traitsIcESaIcEEESt8functionIFvS1_14_vns_data_typeR18_vns_data_package_S1_EESA_IFvS1_S1_EESA_IFvS1_iPKcS1_EES1_',[P,P,P,P,P,P,P],P)(obj,h,st,fs[0],fs[1],fs[2],None)
 if not session or not connected.wait(2):raise RuntimeError('VNS session unavailable')
 mask=(C.c_ulonglong*8)(0x7ff,0x1f,0x7f,0xfe,0x7fff,7,1,15) if not old else (C.c_ulonglong*7)(0,0,0xffff,0,0,0,0)
 fn(v,'_ZN8ProxyLib8VnsProxy26vnsSetSubscribeMcuDataMaskEPvRK17__mcu_data_mask__',[P,P,P],B)(obj,session,mask)
 keep=[obj,fs,name,st,data,opened,error,manager]
 def send(frames,auth):
  libc=C.CDLL(None);libc.malloc.argtypes=[C.c_size_t];libc.malloc.restype=P
  head=(C.c_ulonglong*3)();nodes=[]
  for frame in frames:
   ba=libc.malloc(offset+16)
   if not ba:raise RuntimeError('allocation failed')
   payload=C.create_string_buffer(struct.pack('8B',*frame['data']))
   if old:fn(core,'_ZN6hirain9ByteArrayC1EPKcib',[P,P,I,B],None)(ba,payload,8,1)
   else:fn(core,'_ZN6hirain9ByteArrayC1EPKci',[P,P,I],None)(ba,payload,8)
   fn(core,'_ZNK6hirain7RefBase9incStrongEPKv',[P,P],None)(ba+offset,ba)
   pointer=fn(core,'_ZN6hirain9ByteArray4dataEv',[P],P)(ba)
   if C.string_at(pointer,8)!=payload.raw[:8]:raise RuntimeError('native payload mismatch')
   node=C.create_string_buffer(32);nodes.append(node);keep.extend([ba,payload,node])
  for i,(node,frame) in enumerate(zip(nodes,frames)):
   nxt=C.addressof(nodes[i+1]) if i+1<len(nodes) else C.addressof(head)
   prev=C.addressof(nodes[i-1]) if i else C.addressof(head)
   ba=keep[-3*(len(nodes)-i)]
   C.memmove(node,struct.pack('<QQIBBBBQ',nxt,prev,frame['id'],frame['channel'],frame['count'],frame['interval'],0,ba),32)
  if not nodes:return
  head[0]=C.addressof(nodes[0]);head[1]=C.addressof(nodes[-1]);head[2]=len(nodes);keep.append(head)
  rid=(int(time.time()*1000)+os.getpid())%65534+1
  accepted=fn(v,'_ZN8ProxyLib8VnsProxy16vnsRemoteControlEPvthbRKNSt7__cxx114listI22__remote_control_item_SaIS4_EEE',[P,P,C.c_ushort,B,B,P],B)(obj,session,rid,5,int(auth),head)
  if not accepted:raise RuntimeError('native submission rejected')
 from control_engine import execute
 if old:
  if '--collect-x' in sys.argv:raise RuntimeError('X collector requested on C')
  return execute(send)
 from mpu_auth import Transport,AuthError
 # Use monotonic device uptime: wall-clock/NTP changes cannot extend an exchange.
 def clock():
  with open('/proc/uptime') as f:return float(f.read().split()[0])
 deadline=[0]
 def set_deadline(end):deadline[0]=clock()+max(0,end-time.time())
 def read_key(until):
  did_result[:]=[];did_event.clear();did_pending[0]=True
  try:
   if not fn(v,'_ZN8ProxyLib8VnsProxy13vnsGetTboxDidEPvi',[P,P,I],B)(obj,session,0xf1a0):raise AuthError('device_key_unavailable')
   timeout=max(0,min(2.0,until-clock()-.5))
   if not did_event.wait(timeout) or not did_result:raise AuthError('device_key_unavailable')
   return did_result[0]
  finally:
   did_pending[0]=False;did_result[:]=[]
 # Allocate one reusable ByteArray for the typed, eight-byte challenge getter.
 libc=C.CDLL(None);libc.malloc.argtypes=[C.c_size_t];libc.malloc.restype=P
 ba=libc.malloc(48)
 if not ba:raise RuntimeError('allocation failed')
 empty=C.create_string_buffer(b'')
 fn(core,'_ZN6hirain9ByteArrayC1EPKci',[P,P,I],None)(ba,empty,0)
 holder=P(ba)
 fn(core,'_ZNK6hirain7RefBase9incStrongEPKv',[P,P],None)(ba+32,C.byref(holder))
 signal=C.create_string_buffer(b'bcm_challengeFrame1_0x41_1')
 signal_name=(C.c_ulonglong*4)(C.addressof(signal),len(signal.value),len(signal.value),0)
 keep.extend([ba,holder,empty,signal,signal_name])
 def read_challenge():
  ok=fn(v,'_ZN8ProxyLib8VnsProxy16vnsGetSignalDataEPvRKNSt7__cxx1112basic_stringIcSt11char_traitsIcESaIcEEERN6hirain2spINSA_9ByteArrayEEE',[P,P,P,P],B)(obj,session,signal_name,C.byref(holder))
  if not ok or not holder.value:return None
  if fn(core,'_ZNK6hirain9ByteArray4sizeEv',[P],I)(holder.value)!=8:return None
  address=fn(core,'_ZN6hirain9ByteArray4dataEv',[P],P)(holder.value)
  return C.string_at(address,8) if address else None
 def send_frame(identifier,payload):
  if clock()>=deadline[0]:raise AuthError('auth_deadline')
  if identifier not in (0x48,0x58,0xa8) or len(payload)!=8:raise AuthError('unsupported_x_frame')
  packet=C.create_string_buffer(struct.pack('<IIIHH',identifier,0,0,1,8)+payload)
  return fn(v,'_ZN8ProxyLib8VnsProxy14vnsSendCanDataEPvRK12__can_data__',[P,P,P],B)(obj,session,packet)
 transport=Transport(read_key,read_challenge,send_frame,clock)
 def send_x(frames,auth):transport.transmit(frames,auth,deadline[0])
 from x_state import State
 from control_engine import Failure,profile,availability
 def read_signal(name):
  buf=C.create_string_buffer(name.encode('ascii'))
  text=(C.c_ulonglong*4)(C.addressof(buf),len(buf.value),len(buf.value),0)
  numeric=C.c_double();raw=C.c_long()
  ok=fn(v,'_ZN8ProxyLib8VnsProxy16vnsGetSignalDataEPvRKNSt7__cxx1112basic_stringIcSt11char_traitsIcESaIcEEERdRl',[P,P,P,P,P],B)(obj,session,text,C.byref(numeric),C.byref(raw))
  return raw.value if ok else None
 signal_utils=C.CDLL(base+'/libsignalutils.so',mode=C.RTLD_GLOBAL)
 def lookup(name):
  group=I();position=C.c_ushort();length=C.c_ushort()
  ok=fn(signal_utils,'hirain_common_signal_get_offset_by_name',[C.c_char_p,P,P,P],B)(name.encode('ascii'),C.byref(group),C.byref(position),C.byref(length))
  return group.value if ok and length.value else None
 state=State(read_signal,lookup,clock)
 if '--collect-x' in sys.argv:
  target='/data/vi-remote/snapshot.json'
  while True:
   try:
    result=state.public_snapshot()
    temporary=target+'.x.'+str(os.getpid())
    with open(temporary,'w') as f:json.dump(result,f,separators=(',',':'))
    os.rename(temporary,target)
   except Failure:pass # Old file ages naturally; never stamp cached data fresh.
   time.sleep(.17)
 return execute(send_x,set_deadline,state.control_snapshot)

if __name__=='__main__':
 try:r=run()
 except Exception as e:r={'status':getattr(e,'status','failed'),'detail':type(e).__name__,'reason':getattr(e,'reason','failed')}
 print('VI_RESULT '+json.dumps(r));sys.stdout.flush()
 # Native callback objects live until process exit (no ctypes teardown race).
 os._exit(0 if r['status'] in ('ok','ready','accepted','confirmed','already') else 1)
