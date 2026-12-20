import {openDialog,closeDialog} from './motion.js';
import {showFeedback} from './feedback.js';
import {commandPatch} from './command-state.js';
import {createShortcut} from './home-shortcuts.js';
import {numberWheel} from './number-wheel.js';
import {setImage,setText} from './motion.js';
import {climateArtwork} from './climate-artwork.js';
export function remoteClimateMode(v){if(v.hvacOn!==true)return null;return v.hvacHeat===true&&v.hvacCool===false?1:v.hvacCool===true&&v.hvacHeat===false?0:null}
export const climateCommands={hvacCool:v=>`900:${v?6:5}`,hvacOn:v=>`900:${v?1:0}`,hvacTemperature:()=> '900:2',hvacDefrost:v=>`900:${v?4:3}`,driverHeat:v=>`900:${10+v}`,driverVent:v=>`900:${20+v}`,passengerHeat:v=>`900:${30+v}`,passengerVent:v=>`900:${40+v}`};
export function setupClimate({getSnapshot,send,isConnected,onExpired=()=>{},onReply=()=>{}}){
 const $=id=>document.getElementById(id),pending=new Map(),art=climateArtwork($('climateDashboard'),$('climateSeats'));
 const shortcuts=Array.from({length:4},(_,i)=>createShortcut(()=>shortcut(i)));
 const drafts=new Map();let draftTimer=0,draftRevision=0,draftSaving=false,draftAgain=false,shortcutBusy=false,shortcutJob=null,shortcutIndex=-1;
 const seatKeys=['driverHeat','driverVent','passengerHeat','passengerVent'];
 const isX=()=>getSnapshot()?.values?.climateMode==='one-touch-x';
 const scheduled=()=>timers.startAt>Date.now();
 let xHeat=null;
 const selectedMode=()=>{const v=values();if(scheduled())return xHeat??timers.settings?.heat??(timers.settings?.temperature>24?1:0);return remoteClimateMode(v)};
 const plan=()=>{const v=values();return {...(isX()?{heat:xHeat??timers.settings?.heat??(v.hvacHeat?1:0)}:{temperature:(xHeat??selectedMode()??0)===1?28:24,defrost:(xHeat??selectedMode()??0)===1&&v.hvacDefrost?1:0}),...Object.fromEntries(seatKeys.map(k=>[k,isX()&&k.endsWith('Vent')?0:v[k]]))}};
 $('climateShortcuts').replaceChildren(...shortcuts.map(item=>item.button));
 for(const id of ['climateScheduleBadge']){$(id).innerHTML=$('driverSeatSchedule').innerHTML;setText($(id).querySelector('b'),'زمان‌بندی شده')}
 let active=false,timers={startAt:0,stopAt:0},refreshing=false,timerVersion=0,sequence=0,editing=null,submitting=false,timerPending=0;
 function show(reason){if(!['running','accepted','confirmed','already','ok'].includes(reason))showFeedback(reason)}
 function fresh(key){const s=getSnapshot(),at=s?.fieldTimes?.[key];return at>0&&Date.now()-at<10000&&at<Date.now()+1000}
 function values(){const s=getSnapshot();const v={};for(const key of [...Object.keys(climateCommands),'cabin','outside','hvacHeat'])if(s?.values?.[key]!=null)v[key]=s.values[key];if(scheduled()&&timers.settings){v.hvacTemperature=timers.settings.temperature;v.hvacDefrost=timers.settings.defrost===1;for(const k of seatKeys)v[k]=timers.settings[k]}for(const [key,p] of pending)v[key]=p.value;return v}
 function countdown(at){const n=Math.max(0,Math.ceil((at-Date.now())/1000));return [Math.floor(n/3600),Math.floor(n/60)%60,n%60].filter((_,i)=>i||n>=3600).map(n=>String(n).padStart(2,'0')).join(':')}
 function render(){


  const snap=getSnapshot();
  const x=isX();$('climatePanel').classList.toggle('one-touch-x',x);
  const mode=selectedMode(),v=values();
  $('climateScheduleBadge').hidden=!scheduled();
  $('climateDefrost').hidden=x||mode!==1;$('climateDefrost').setAttribute('aria-pressed',String(v.hvacDefrost===true));setImage($('climateDefrost').querySelector('img'),`assets/climate/defrost-${v.hvacDefrost?'on':'off'}.webp`);
  for(const [id,heat] of [['climateHeatX',1],['climateCoolX',0]]){$(id).setAttribute('aria-pressed',String(mode===heat));setImage($(id).querySelector('img'),`assets/climate/mode-${heat?'heat':'cool'}${mode===heat?'-on':''}.svg`)}
  art.update(scheduled()?{...v,hvacOn:false,...Object.fromEntries(seatKeys.map(k=>[k,0]))}:{...v,hvacOn:mode!==null,hvacHeat:mode===1});
  for(const side of ['driver','passenger']){const label=$(side+'SeatSchedule'),waiting=scheduled()&&(v[side+'Heat']>0||v[side+'Vent']>0);label.hidden=!waiting;if(waiting)setText(label.querySelector('b'),'زمان‌بندی شده')}
  shortcutStates(snap?.values||{}).forEach(([asset,label],i)=>shortcuts[i].update(asset,label,shortcutBusy||shortcutJob?.status==='running',i===shortcutIndex&&(shortcutBusy||shortcutJob?.status==='running')));
  for(const b of document.querySelectorAll('[data-seat]')){const key=b.dataset.seat; b.hidden=x&&key.endsWith('Vent'); const side=key.startsWith('driver')?'left':'right',kind=key.endsWith('Heat')?'heat':'vent',level=v[key]??0;setImage(b.querySelector('img'),`assets/climate/seat_${side}_${kind}_${level}_normal.webp`);b.setAttribute('aria-pressed',String(level>0));b.setAttribute('aria-busy',String(pending.has(key)));b.setAttribute('aria-valuetext',v[key]==null?'دریافت نشده':String(level));b.classList.toggle('blocked',x&&key.endsWith('Vent'));b.setAttribute('aria-disabled',String(x&&key.endsWith('Vent')))}
  setText($('climateCabin'),v.cabin==null?'—°C':v.cabin+'°C');setText($('climateOutside'),v.outside==null?'—°C':v.outside+'°C');

  for(const [kind,at,input,title,output,button,blocked] of [['stop',timers.stopAt,'climateDurationInput','climateDurationTitle','climateStopCountdown','climateDurationSet',false],['start',timers.startAt,'climateScheduleInput','climateScheduleTitle','climateStartCountdown','climateScheduleSet',v.hvacOn!==false]]){
   const waiting=kind==='stop'&&timers.waiting===true,set=waiting||at>Date.now();$(output).hidden=!set;$(output).closest('.climate-timer').classList.toggle('has-countdown',set);setText($(output),waiting?'منتظر روشن شدن تهویه':countdown(at));$(output).classList.toggle('waiting',waiting);setText($(title),waiting?`مدت کارکرد · ${timers.duration} دقیقه`:set?(kind==='stop'?'تا خاموش شدن خودکار':'تا روشن شدن خودکار'):(kind==='stop'?'مدت کارکرد':'زمان‌بندی روشن شدن'));setText($(button),set?'لغو':'تنظیم');$(button).classList.toggle('cancel',set);$(button).classList.toggle('blocked',!set&&blocked);$(button).setAttribute('aria-disabled',String(!set&&blocked));
  }
 }
 function shortcutStates(v){
  const ws=['FL','FR','RL','RR'].map(s=>v['window'+s]);
  const wOpen=ws.includes('open'),wVent=!wOpen&&ws.includes('vent');
  return [[wVent?'windows-closed':'windows-vent',wVent?'بستن شیشه':'تهویه شیشه',wVent?'8:0':'8:2'],[wOpen?'windows-closed':'windows-full-open',wOpen?'بستن شیشه':'باز کردن شیشه',wOpen?'8:0':'8:1'],[v.sunroof==='vent'?'sunroof-closed':'sunroof-vent',v.sunroof==='vent'?'بستن سانروف':'تهویه سانروف',v.sunroof==='vent'?'9:0':'9:2'],[v.sunroof==='open'?'sunroof-closed':'sunroof-open',v.sunroof==='open'?'بستن سانروف':'باز کردن سانروف',v.sunroof==='open'?'9:0':'9:1']];
 }
 function shortcutReply(r){shortcutJob=null;if(r.status==='subscription_expired')onExpired()}
 async function shortcut(i){
  if(shortcutBusy||shortcutJob?.status==='running'){show('busy');return}
  if(!isConnected()){show('offline');return}
  const keys=i<2?['windowFL','windowFR','windowRL','windowRR']:['sunroof'];if(!keys.every(fresh)){show('data_unavailable');return}
  shortcutIndex=i;shortcutBusy=true;render();
  try{const r=await send({kind:'vehicle-command',action:'start',command:shortcutStates(getSnapshot()?.values||{})[i][2],parameters:{}});onReply();shortcutReply(r)}catch{show('unconfirmed')}
  finally{shortcutBusy=false;render()}
 }
 function stage(key,value){const p={value,at:Date.now(),id:++sequence,sent:false};pending.set(key,p);return p}
 function clearDrafts(){for(const t of drafts.values())clearTimeout(t);drafts.clear();clearTimeout(draftTimer)}
 async function submit(key,p,parameters,action='climate-send'){
  const req={kind:'vehicle-command',action,command:climateCommands[key](p.value),parameters};
  const keys=new Set([key,...Object.keys(commandPatch(req,getSnapshot()?.values||{}))]);
  const version=timerVersion;
  const owned=[...pending].filter(([k])=>keys.has(k));
  if(activationBlocked(key,p.value)){for(const [k,q] of owned)if(pending.get(k)===q)pending.delete(k);render();return}
  p.at=Date.now();p.sent=true;render();
  try{const r=await send(req);onReply();if(r.control&&version===timerVersion){timers=r.control;timerVersion++}if(r.status==='subscription_expired')onExpired();return true}
  catch{/* Global command owner reports failure and removes its optimistic overlay. */return false}
  finally{for(const [k,q] of owned)if(pending.get(k)===q)pending.delete(k);render()}
 }
 async function saveDraft(){
  // Persist scheduled intent immediately; the four-second actuator debounce is
  // only for live changes. Serialize saves so an older response cannot win.
  draftRevision++;draftAgain=true;
  if(draftSaving)return;
  draftSaving=true;timerPending++;
  try{while(draftAgain){
   draftAgain=false;
   const revision=draftRevision,settings=plan(),entries=[...pending].filter(([,p])=>!p.sent),version=++timerVersion;
   try{const r=await send({kind:'vehicle-command',action:'climate-draft',command:'900:1',parameters:settings});onReply();if(r.status==='subscription_expired'){onExpired();return}if(r.status!=='ok'){show(r.status);continue}if(version===timerVersion)timers=r.control||timers}
   catch{show('unconfirmed')}
   finally{if(revision===draftRevision)xHeat=null;for(const [k,p] of entries)if(pending.get(k)===p)pending.delete(k);render()}
  }}finally{draftSaving=false;timerPending--;render()}
 }
 function activationBlocked(key,value){
  if(key==='hvacTemperature'||!value)return false;
  const battery=getSnapshot()?.values?.battery;
  if(!fresh('battery')||!Number.isFinite(battery)){show('data_unavailable');return true}
  if(battery<15){show('battery_low');return true}return false;
 }
 function change(key,value){
  if(!isConnected()){show('offline');return}if(!fresh(key)&&!(scheduled()&&timers.settings)){show('data_unavailable');return}
  if(!scheduled()&&activationBlocked(key,value))return;
  const p=stage(key,value),seat=seatKeys.includes(key),group=seat?key.startsWith('driver')?'driver':'passenger':key;
  if(seat){
   const opposite=key.replace(/Heat|Vent$/,key.endsWith('Heat')?'Vent':'Heat');
   if(value>0)stage(opposite,0);
   else if(!pending.get(opposite)?.sent)pending.delete(opposite);
  }
  clearTimeout(drafts.get(group));
  render();
  if(scheduled()){clearTimeout(draftTimer);void saveDraft();return}
  drafts.set(group,setTimeout(()=>{drafts.delete(group);if(seat&&value>0){const opposite=key.replace(/Heat|Vent$/,key.endsWith('Heat')?'Vent':'Heat');const o=pending.get(opposite);if(o){o.sent=true;o.at=Date.now()}}submit(key,p,key==='hvacTemperature'?{temperature:value}:{})},4000));
 }
 async function oneTouch(heat){
  if(!isConnected()){show('offline');return}
  if(!fresh('hvacOn')&&!scheduled()){show('data_unavailable');return}
  if(scheduled()){xHeat=heat;render();clearTimeout(draftTimer);void saveDraft();return}
  const on=selectedMode()!==heat;
  if(activationBlocked('hvacOn',on))return;
  xHeat=heat;const settings=plan();
  if(on&&!Object.values(settings).every(Number.isFinite)){xHeat=null;show('data_unavailable');return}
  const p=stage('hvacOn',on);
  if(on){stage('hvacCool',heat===0);stage('hvacHeat',heat===1)}
  await submit('hvacOn',p,on?settings:{});xHeat=null;render();
 }
 $('climateDefrost').onclick=async()=>{if(isX()||selectedMode()!==1)return;if(!isConnected()){show('offline');return}if(!scheduled()&&!fresh('hvacDefrost')){show('data_unavailable');return}const value=!values().hvacDefrost;if(!scheduled()&&activationBlocked('hvacDefrost',value))return;const p=stage('hvacDefrost',value);render();if(scheduled()){clearTimeout(draftTimer);await saveDraft()}else await submit('hvacDefrost',p,value?plan():{})};
 $('climateHeatX').onclick=()=>oneTouch(1);
 $('climateCoolX').onclick=()=>oneTouch(0);
 for(const b of document.querySelectorAll('[data-seat]'))b.onclick=()=>{const k=b.dataset.seat;if(isX()&&k.endsWith('Vent')){show('profile_unavailable');return}if(values()[k]==null){show('data_unavailable');return}const battery=getSnapshot()?.values?.battery;const stopOnly=!scheduled()&&(!fresh('battery')||!Number.isFinite(battery)||battery<15);change(k,stopOnly&&values()[k]>0?0:(values()[k]+1)%4)};
 const next=new Date(Date.now()+3600000);
 const durationWheel=numberWheel($('climateDurationWheel'),{min:10,max:60,step:5});
 const hourWheel=numberWheel($('climateHourWheel'),{min:0,max:23,pad:true});
 const minuteWheel=numberWheel($('climateMinuteWheel'),{min:0,max:59,pad:true});
 let draftDuration=10,draftHour=next.getHours(),draftMinute=next.getMinutes();
 function allowed(kind){if(!isConnected()){show('offline');return false}if(!fresh('hvacOn')){show('data_unavailable');return false}if(kind==='start'&&values().hvacOn!==false){show('climate_on');return false}return true}
 function openTimer(kind){if(timers[kind+'At']>Date.now()||(kind==='stop'&&timers.waiting)){timer(kind);return}if(!allowed(kind))return;editing=kind;$('climateDurationInput').hidden=kind!=='stop';$('climateScheduleInput').hidden=kind!=='start';setText($('climateTimerHeading'),kind==='stop'?'تنظیم مدت کارکرد':'زمان‌بندی روشن شدن');$('climateTimerIcon').toggleAttribute('hidden',kind!=='stop');$('climateScheduleIcon').toggleAttribute('hidden',kind!=='start');openDialog($('climateTimerDialog'));if(kind==='stop'){durationWheel.set(draftDuration);durationWheel.focus()}else{hourWheel.set(draftHour);minuteWheel.set(draftMinute);hourWheel.focus()}}
 $('climateTimerDismiss').onclick=()=>{closeDialog($('climateTimerDialog'));editing=null};
 $('climateTimerConfirm').onclick=async()=>{if(!editing||submitting)return;submitting=true;$('climateTimerConfirm').disabled=true;try{if(editing==='stop')draftDuration=durationWheel.value;else{draftHour=hourWheel.value;draftMinute=minuteWheel.value}await timer(editing)}finally{submitting=false;$('climateTimerConfirm').disabled=false}};
 async function timer(kind){
  if(!isConnected()){show('offline');return}
  const cancel=timers[kind+'At']>Date.now()||(kind==='stop'&&timers.waiting),on=values().hvacOn;
  if(!cancel){if(!fresh('hvacOn')){show('data_unavailable');return}if(kind==='start'&&on){show('climate_on');return}}
  const req={kind:'vehicle-command',action:cancel?'climate-cancel':'climate-timer',command:kind==='stop'?'900:0':'900:1'};
  if(!cancel&&kind==='stop')req.parameters={duration:durationWheel.value};
  if(!cancel&&kind==='start'){const h=hourWheel.value,m=minuteWheel.value,d=new Date();d.setHours(h,m,0,0);if(d.getTime()<Date.now()+10000)d.setDate(d.getDate()+1);req.startAt=d.getTime();req.parameters=plan();if(!Object.values(req.parameters).every(Number.isFinite)){show('data_unavailable');return}}
  const version=++timerVersion,previousTimers=timers;timerPending++;
  const now=Date.now(),climateActive=values().hvacOn||seatKeys.some(k=>values()[k]>0);
  timers={...timers,...(kind==='start'?{startAt:cancel?0:req.startAt,settings:cancel?timers.settings:req.parameters}:cancel?{stopAt:0,waiting:false}:{duration:req.parameters.duration,waiting:!climateActive,stopAt:climateActive?now+req.parameters.duration*60000:0})};
  closeDialog($('climateTimerDialog'));editing=null;render();
  try{const r=await send(req);onReply();if(r.status==='subscription_expired'){onExpired();return}if(r.status!=='ok'){if(version===timerVersion)timers=previousTimers;show(r.status);return}if(version===timerVersion){timers=r.control||timers;if(kind==='start'&&!cancel){clearDrafts();pending.clear()}closeDialog($('climateTimerDialog'));editing=null}}catch{if(version===timerVersion)timers=previousTimers}finally{timerPending--;timerVersion++;render()}
 }
 $('climateDurationSet').onclick=()=>openTimer('stop');$('climateScheduleSet').onclick=()=>openTimer('start');
 async function refresh(){if(!active||refreshing||timerPending)return;refreshing=true;const version=timerVersion;try{if(shortcutJob?.status==='running'&&!shortcutBusy){const r=await send({kind:'vehicle-command',action:'status',job:shortcutJob.id});onReply();shortcutReply(r)}const r=await send({kind:'vehicle-command',action:'climate-state'});if(r.status==='subscription_expired'){onExpired();return}onReply();if(r.status==='ok'&&version===timerVersion)timers=r.control||timers}catch{}finally{refreshing=false;render()}}
 document.addEventListener('visibilitychange',()=>{if(active&&!document.hidden)art.start();else art.stop()});
 return {render,refresh,enter(){active=true;art.start();render()},leave(){closeDialog($('climateTimerDialog'));editing=null;active=false;art.stop()}};
}
