#!/usr/bin/env python
# Python 2.7/3 compatible. Native VNS ABI from the X and C direct-command probes.
from __future__ import print_function
import ctypes as C, os, sys, json, hashlib, struct, time, threading
MODE=sys.argv[1]
KEY='/mnt/ota/vi-c-flash/key.private.bin'
assert MODE in ('read','restore','probe')
P=C.c_void_p; I=C.c_int; B=C.c_ubyte
PROFILES={
 ('c12b887d5981052f1b44f3c583e5e60953d674596676b45e6b78f6f49d75729c','543c6fdb1b70921bc17ac71ad7738e4d5772d187d29cdd5abd0565354b2c3b72'):(32,False),
 ('193d4f764c952c7e177f4afae92634402ae237a439ae1d5693c0ba6b5f3a1420','920d73326a61c10faf218783595b18120a5f182daaecdf2c5ceb31254be33828'):(24,True)}
def digest(p):
 with open(p,'rb') as f:return hashlib.sha256(f.read()).hexdigest()
def run():
 base=os.environ.get('VI_VNS_LIB','/mnt/hirain_app/usr/lib')
 offset,old=PROFILES[(digest(base+'/libvns.so'),digest(base+'/libhcore.so'))]
 v=C.CDLL(base+'/libvns.so',mode=C.RTLD_GLOBAL)
 core=C.CDLL(base+'/libhcore.so',mode=C.RTLD_GLOBAL)
 def fn(lib,n,args,ret=I):
  f=getattr(lib,n);f.argtypes=args;f.restype=ret;return f
 obj=C.create_string_buffer(256)
 fn(v,'_ZN8ProxyLib8VnsProxyC1Ev',[P],None)(obj)
 h=fn(v,'_ZN8ProxyLib8VnsProxy7vnsOpenEv',[P],P)(obj)
 if not h:raise RuntimeError('vnsOpen failed')
 connected=threading.Event();receipt=threading.Event();written=threading.Event();setresult=[];rawread=[];result=[];request=(os.getpid()%60000)+1
 M=C.CFUNCTYPE(I,P,P,I)
 @M
 def manager(dst,src,op):
  if op==2:C.memmove(dst,src,16)
  return 0
 D=C.CFUNCTYPE(None,P,P,P,P,P)
 @D
 def data(a,s,t,p,u):
  if C.cast(t,C.POINTER(I))[0]==45:
   q=p+384
   if C.c_uint.from_address(q+4).value==0xf1a0:
    setresult.append({'nativeResult':C.c_ubyte.from_address(q).value,'error':C.c_ushort.from_address(q+2).value});written.set()
  if C.cast(t,C.POINTER(I))[0]==(44 if old else 43):
   q=p+(392 if old else 0x228)
   did=C.c_uint.from_address(q+4).value
   if did!=0xf1a0:return
   ptr=C.c_void_p.from_address(q+(8 if old else 16)).value
   result.append({'did':did,'nativeResult':C.c_ubyte.from_address(q).value,'error':C.c_ushort.from_address(q+2).value})
   if ptr:
    size=fn(core,'_ZNK6hirain9ByteArray4sizeEv',[P],I)(ptr)
    result[-1]['length']=size
    if size==16:
     addr=fn(core,'_ZN6hirain9ByteArray4dataEv',[P],P)(ptr)
     raw=C.string_at(addr,size)
     rawread.append(raw)
     result[-1]['allZero']=not any(bytearray(raw))
     result[-1]['matchesBackup']=os.path.exists(KEY) and raw==open(KEY,'rb').read()
   receipt.set()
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
 mask=(C.c_ulonglong*7)(0,0,0,0,0xffffffffffffffff,0,0) if old else (C.c_ulonglong*8)(0x7ff,0x1f,0x7f,0xfe,0x7fff,7,1,15)
 fn(v,'_ZN8ProxyLib8VnsProxy26vnsSetSubscribeMcuDataMaskEPvRK17__mcu_data_mask__',[P,P,P],B)(obj,session,mask)
 time.sleep(.3)
 code=fn(v,'_ZN8ProxyLib8VnsProxy13vnsGetTboxDidEPvi',[P,P,I],B)(obj,session,0xf1a0)
 if not receipt.wait(5):return {'status':'failed','reason':'DID response timeout','submission':int(code)}
 if MODE=='probe':
  assert result[-1]['nativeResult']==1 and rawread and len(rawread[-1])==16, 'Invalid DID readiness response'
  return {'status':'ready'}
 if MODE=='read':
  assert result[-1]['nativeResult']==1 and len(rawread[-1])==16, 'Invalid DID response'
  with open(KEY,'wb') as f:f.write(rawread[-1]);f.flush();os.fsync(f.fileno())
  os.chmod(KEY,0o600)
  return {'status':'ready','allZero':result[-1]['allZero']}
 if not old:raise RuntimeError('Restore only supports audited C ABI')
 if result[-1].get('matchesBackup'):return {'status':'ready','unchanged':True}
 assert result[-1]['nativeResult']==1 and result[-1].get('allZero') and len(rawread[-1])==16, 'Current key changed; refusing write'
 with open('/mnt/ota/vi-c-flash/key-before-restore.private.bin','wb') as f:f.write(rawread[-1]);f.flush();os.fsync(f.fileno())
 os.chmod('/mnt/ota/vi-c-flash/key-before-restore.private.bin',0o600)
 with open(KEY,'rb') as f:key=f.read()
 assert len(key)==16 and any(bytearray(key)), 'Backup invalid'
 libc=C.CDLL(None);libc.malloc.argtypes=[C.c_size_t];libc.malloc.restype=P
 ba=libc.malloc(40)
 if not ba:raise RuntimeError('Allocation failed')
 buf=C.create_string_buffer(key)
 fn(core,'_ZN6hirain9ByteArrayC1EPKcib',[P,P,I,B],None)(ba,buf,16,1)
 fn(core,'_ZNK6hirain7RefBase9incStrongEPKv',[P,P],None)(ba+24,ba)
 addr=fn(core,'_ZN6hirain9ByteArray4dataEv',[P],P)(ba)
 assert C.string_at(addr,16)==key, 'ByteArray mismatch'
 sp=P(ba)
 print('VI_WRITE beginning F1A0 only; no automatic retry');sys.stdout.flush()
 code=fn(v,'_ZN8ProxyLib8VnsProxy13vnsSetTboxDidEPviRN6hirain2spINS2_9ByteArrayEEE',[P,P,I,P],B)(obj,session,0xf1a0,C.byref(sp))
 got=written.wait(5)
 print('VI_WRITE '+json.dumps({'submission':int(code),'ack':setresult,'ackReceived':got}));sys.stdout.flush()
 receipt.clear();result[:]=[];rawread[:]=[]
 fn(v,'_ZN8ProxyLib8VnsProxy13vnsGetTboxDidEPvi',[P,P,I],B)(obj,session,0xf1a0)
 if not receipt.wait(5):return {'status':'failed','reason':'Post-write read timeout; do not retry blindly'}
 return {'status':'ready' if result[-1].get('matchesBackup') and result[-1]['nativeResult']==1 else 'failed','readback':result,'ack':setresult}


if __name__=='__main__':
 try:r=run()
 except Exception as e:r={'status':'failed','detail':str(e)}
 print('VI_RESULT '+json.dumps(r));sys.stdout.flush()
 # Native callback objects live until process exit (no ctypes teardown race).
 os._exit(0 if r['status'] in ('ready','accepted') else 1)
