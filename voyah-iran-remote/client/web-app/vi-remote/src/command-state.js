// Optimistic vehicle fields are overlays only. Never persist them as telemetry.
export function commandPatch(m,v={}){
 const p=m.parameters||{};
 if(m.kind==='battery-command')return m.action==='limit'?{chargeLimit:m.percent}:{chargeScheduled:m.enabled,...(m.enabled?{chargeStart:m.start,chargeEnd:m.end}:{})};
 if(m.kind!=='vehicle-command'||!['start','climate-send','climate-start-now'].includes(m.action)||m.startAt>Date.now())return {};
 const [family,n]=String(m.command).split(':').map(Number);
 if(family===8)return Object.fromEntries(['FL','FR','RL','RR'].map(k=>['window'+k,['closed','open','vent'][n]]));
 if(family===9)return {sunroof:['closed','open','vent'][n]};
 if(family===10)return {locked:n===1};
 if(family===11)return {trunk:n===1};
 if(family===1&&n===241)return {power:'on'};
 if(family===56)return {locked:false};
 if(family===55)return {locked:true,power:'sleep'};
 if(family===57)return {hvacDefrost:n===1};
 // VT-C option 1 stops the bundle; do not infer its effect from the button label.
 if(family===48&&n===1)return {hvacCool:false,driverVent:0,passengerVent:0,...(Number.isFinite(p.temperature)?{hvacTemperature:p.temperature}:{})};
 if(family===49&&n===1)return {driverHeat:0,passengerHeat:0,...(Number.isFinite(p.temperature)?{hvacTemperature:p.temperature}:{})};
 if(family!==900)return {};
 if(n===50||n===51)return {hvacCool:n===50,hvacHeat:n===51};
 if(n===0)return {hvacOn:false};
 const settings=m.action==='climate-send'?{}:Object.fromEntries(['driverHeat','driverVent','passengerHeat','passengerVent'].filter(k=>Number.isFinite(p[k])).map(k=>[k,p[k]]));
 if(n===1)return {hvacOn:true,...(Number.isFinite(p.heat)?{hvacHeat:p.heat===1,hvacCool:p.heat===0}:{hvacTemperature:p.temperature,hvacCool:p.temperature<=24,hvacHeat:p.temperature>24}),...(Number.isFinite(p.defrost)?{hvacDefrost:p.defrost===1}:{}),...settings};
 if(n===2)return {hvacTemperature:p.temperature};
 if(n===3||n===4)return {hvacDefrost:n===4,...(Number.isFinite(p.temperature)?{hvacTemperature:p.temperature}:{}),...(n===4&&!v.hvacOn?{hvacOn:true,hvacCool:false}:{}),...settings};
 if(n===5||n===6)return {hvacCool:n===6};
 for(const [base,key,other] of [[10,'driverHeat','driverVent'],[20,'driverVent','driverHeat'],[30,'passengerHeat','passengerVent'],[40,'passengerVent','passengerHeat']])if(n>=base&&n<=base+3)return {[key]:n-base,...(n>base?{[other]:0}:{})};
 return {};
}
export function isMutation(m){return m.kind==='battery-command'||m.kind==='vehicle-command'&&['start','climate-send','climate-start-now','climate-draft','climate-timer','climate-cancel','cancel-schedule'].includes(m.action)||m.kind==='sms'&&['send','delete','block','unblock'].includes(m.action)}
export function createCommandState({send,getSnapshot,onChange,notify,onExpired=()=>{},onSnapshot=()=>{},now=Date.now,sleep=ms=>new Promise(r=>setTimeout(r,ms))}){
 let sequence=0;const overlays=new Map(),latestSuccess=new Map();
 function snapshot(){
  const raw=getSnapshot(),values={...(raw?.values||{})};
  for(const [id,o] of overlays){
   for(const [key,value] of Object.entries(o.patch)){
    if(id<(latestSuccess.get(key)||0)||(o.done&&(raw?.fieldTimes?.[key]||0)>=o.confirmedAt)){if(o.done)delete o.patch[key];continue}
    values[key]=value;
   }
   if(o.done&&!Object.keys(o.patch).length)overlays.delete(id);
  }
  return {...raw,values};
 }
 function matches(patch,at,s){return Object.keys(patch).length>0&&Object.entries(patch).every(([k,v])=>s?.values?.[k]===v&&(s.fieldTimes?.[k]||0)>=at)}
 async function request(message){const r=await send(message);if(r.status==='subscription_expired'){onExpired();throw Error('Subscription expired')}return r}
 async function execute(m){
  if(!isMutation(m))return send(m);
  const id=++sequence,at=now(),patch=commandPatch(m,snapshot().values),token=notify.begin();
  overlays.set(id,{patch,at});onChange();
  try{
   let r=await request(m);if(r.snapshot)onSnapshot(r.snapshot);let job=r.control?.job;const deadline=at+(m.action.startsWith('climate-')?240000:m.kind==='battery-command'?10000:180000);const requestId=r.id;
   while(job?.status==='running'&&now()<deadline){await sleep(800);r=await request({kind:'vehicle-command',action:'status',job:job.id});const next=r.control?.job;if(!next||next.id!==job.id)throw Error('Missing command result');job=next}
   let status=job?.status||r.status;
   if(status==='accepted'&&Object.keys(patch).length){
    while(now()<deadline){
     if(m.action==='climate-send'||m.action==='climate-start-now'){
      const state=await request({kind:'vehicle-command',action:'climate-state'});
      if(state.control)r={...r,control:state.control};
      const result=state.control?.result;
      if(requestId&&result?.id===requestId){
       if(['confirmed','already'].includes(result.status)){status=result.status;break}
       if(!['running','accepted'].includes(result.status))throw Object.assign(Error('Climate command failed'),{reason:result.reason||result.status});
      }
     }
     const result=await request({kind:'snapshot',page:m.kind==='battery-command'?'battery':String(m.command).startsWith('900:')?'climate':'vehicle'});
     if(result.snapshot)onSnapshot(result.snapshot);
     if(matches(patch,at,result.snapshot)){status='confirmed';break}
     await sleep(800);
    }
   }
   // A receipt for a stateful command is not proof of execution.
   if(!['ok','confirmed','already','scheduled','cancelled'].includes(status)&&!(status==='accepted'&&!Object.keys(patch).length))throw Object.assign(Error('Command failed'),{response:r,reason:job?.reason||r.reason||status});
   for(const key of Object.keys(patch))latestSuccess.set(key,Math.max(id,latestSuccess.get(key)||0));
   overlays.set(id,{patch,at,done:true,confirmedAt:now()});notify.finish(token,true);onChange();
   return {...r,...(r.status==='accepted'&&['confirmed','already'].includes(status)?{status}:{})};
  }catch(e){overlays.delete(id);notify.finish(token,false,e.reason);onChange();throw e}
 }
 return {snapshot,execute};
}
