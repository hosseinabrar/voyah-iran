"""VT/OEM dynamic signal encoding. No arbitrary CAN IDs or field names from clients."""
import copy,math
FIELDS={
 'RemCool':'cool','RemHeat':'heat','RemOnOff':'power','RemTemp':'temperature',
 'RemGlassHeat':'glass','FLSeatHeat':'driverHeat','FLSeatCool':'driverVent',
 'FRSeatHeat':'passengerHeat','FRSeatCool':'passengerVent','RemRunTime':'duration',
 'BookAC':'book'}
def validate(params):
 if not isinstance(params,dict):raise ValueError('parameters')
 limits={'temperature':(17.5,32.5,.5),'duration':(1,60,1)}
 for k in ('power','cool','heat','glass','book'):limits[k]=(0,2,1)
 for k in ('driverHeat','driverVent','passengerHeat','passengerVent'):limits[k]=(0,4,1)
 for k in ('defrost','option0','option1','option2','option3','option4'):limits[k]=(0,1,1)
 for k,v in params.items():
  if k not in limits or isinstance(v,bool) or not isinstance(v,(int,float)):raise ValueError('parameters')
  lo,hi,step=limits[k]
  if not lo<=v<=hi or (v-lo)/step!=int((v-lo)/step):raise ValueError('parameters')
 return params

def frames(atom,params,snapshot):
 out=copy.deepcopy(atom['frames']);grouped={}
 for d in atom.get('dynamic',[]):
  name=d['name'];stem=name[5:];stem=stem.rsplit('_',1)[0]
  key=FIELDS.get(stem)
  if key is None:raise ValueError('unknown dynamic field')
  default=33 if key=='temperature' else 62 if key=='duration' and name.endswith('_Req') else 0
  v=params.get(key,default);raw=(v-d['offset'])/d['factor']
  if raw!=int(raw) or not 0<=raw<2**d['bits']:raise ValueError('unencodable field')
  ident=(d['id'],d['channel']);f=grouped.setdefault(ident,dict(id=d['id'],channel=d['channel'],count=d['count'],interval=d['interval'],data=[0]*8,mask=[0]*8))
  for bit in range(d['bits']):
   pos=d['start']+bit;f['mask'][pos//8]|=1<<(pos%8)
   if int(raw)&(1<<bit):f['data'][pos//8]|=1<<(pos%8)
 out.extend(grouped.values())
 # 0x7e also carries charging settings. Preserve its other observed bits;
 # no constant-zero charge/current/limit frame just to start the engine.
 for f in out:
  if f['id']==126:
   import time
   key=str(f['id']);at=snapshot.get('frameTimes',{}).get(key,0);old=snapshot.get('rawFrames',{}).get(key)
   if not old or len(old)!=8 or not 0<=time.time()*1000-at<3000:raise ValueError('shared_frame_unavailable')
   persistent=0
   for start,bits in [(1,1),(9,6),(15,2),(17,1),(18,4),(25,6),(33,1),(34,4),(41,6),(49,7),(57,3)]:persistent|=((1<<bits)-1)<<(start-1)
   old=[v & ((persistent>>(8*i))&255) for i,v in enumerate(old)]
   f['data']=[(a & (~m & 255)) | (b & m) for a,b,m in zip(old,f['data'],f['mask'])]
 return out
