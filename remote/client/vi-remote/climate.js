import {createShortcut,shortcutReasons} from './home-shortcuts.js';
import {numberWheel} from './number-wheel.js';
import {setImage,setText} from './motion.js';
import {temperatureWheel} from './climate-temperature.js';
import {climateArtwork} from './climate-artwork.js';
const reasons={windows_open:'ابتدا همهٔ شیشه‌ها را ببندید.',ambient_warm:'طبق محدودیت خودرو، گرمکن شیشه فقط در دمای بیرون کمتر از 20 درجه فعال می‌شود.',battery_low:'شارژ باتری کمتر از 20٪ است؛ امکان روشن کردن تهویه، گرمکن یا سردکن وجود ندارد.',climate_off:'ابتدا تهویه را روشن کنید.',climate_on:'برای زمان‌بندی روشن شدن، تهویه باید خاموش باشد.',data_unavailable:'اطلاعات تازهٔ تهویه دریافت نشده است. چند لحظه صبر کنید.',offline:'ارتباط با خودرو برقرار نیست.',schedule_conflict:'ابتدا زمان‌بندی روشن شدن را لغو کنید.',schedule_failed:'زمان‌بندی ثبت نشد. دوباره امتحان کنید.',failed:'فرمان انجام نشد. دوباره امتحان کنید.',busy:'ارسال این فرمان انجام نشد. دوباره امتحان کنید.',invalid:'تنظیمات را بررسی کنید.',unconfirmed:'تغییر تأیید نشد؛ وضعیت قبلی نمایش داده می‌شود.'};
export const climateCommands={hvacCool:v=>`900:${v?6:5}`,hvacOn:v=>`900:${v?1:0}`,hvacTemperature:()=> '900:2',hvacDefrost:v=>`900:${v?4:3}`,driverHeat:v=>`900:${10+v}`,driverVent:v=>`900:${20+v}`,passengerHeat:v=>`900:${30+v}`,passengerVent:v=>`900:${40+v}`};
export function setupClimate({getSnapshot,send,isConnected,onExpired=()=>{},onReply=()=>{}}){
 const $=id=>document.getElementById(id),pending=new Map(),art=climateArtwork($('climateDashboard'),$('climateSeats'));
 const shortcuts=Array.from({length:4},(_,i)=>createShortcut(()=>shortcut(i)));
 const drafts=new Map();let draftTimer=0,confirming=false,shortcutBusy=false,shortcutJob=null,shortcutIndex=-1;
 const seatKeys=['driverHeat','driverVent','passengerHeat','passengerVent'];
 const scheduled=()=>timers.startAt>Date.now();
 const plan=()=>{const v=values();return {temperature:v.hvacTemperature,...Object.fromEntries(seatKeys.map(k=>[k,v[k]]))}};
 $('climateShortcuts').replaceChildren(...shortcuts.map(item=>item.button));
 // Center this row in the remaining space without resizing or moving any card.
 function alignShortcuts(){if(!active)return;const row=$('climateShortcuts'),above=row.previousElementSibling.getBoundingClientRect(),nav=document.querySelector('.bottom-tabs').getBoundingClientRect(),gap=parseFloat(getComputedStyle($('climatePanel')).gap);row.style.transform=`translateY(${Math.max(0,(nav.top-above.bottom-row.offsetHeight)/2-gap)}px)`}
 const layoutObserver=new ResizeObserver(()=>requestAnimationFrame(alignShortcuts));layoutObserver.observe($('climatePanel'));layoutObserver.observe(document.querySelector('.bottom-tabs'));

 const wheel=temperatureWheel($('climateTemperature'),v=>change('hvacTemperature',v));
 let lastResult='',active=false,timers={startAt:0,stopAt:0},refreshing=false,timerVersion=0,sequence=0,editing=null,submitting=false;
 function show(reason){setText($('climateDialogMessage'),reasons[reason]||shortcutReasons[reason]||reasons.failed);if(!$('climateDialog').open)$('climateDialog').showModal()}
 $('climateDialogClose').onclick=()=>$('climateDialog').close();
 function fresh(key){const s=getSnapshot(),at=s?.fieldTimes?.[key];return at>0&&Date.now()-at<10000&&at<Date.now()+1000}
 function values(){const s=getSnapshot();const v={};for(const key of [...Object.keys(climateCommands),'cabin','outside'])if(s?.values?.[key]!=null)v[key]=s.values[key];if(scheduled()&&timers.settings){v.hvacTemperature=timers.settings.temperature;for(const k of seatKeys)v[k]=timers.settings[k]}for(const [key,p] of pending)v[key]=p.value;return v}
 function countdown(at){const n=Math.max(0,Math.ceil((at-Date.now())/1000));return [Math.floor(n/3600),Math.floor(n/60)%60,n%60].filter((_,i)=>i||n>=3600).map(n=>String(n).padStart(2,'0')).join(':')}
 function render(){
  const result=timers.result;if(active&&result?.id&&result.id!==lastResult){lastResult=result.id;if(!['confirmed','accepted','already','running'].includes(result.status))show(result.reason||result.status)}
  let expired=false;const snap=getSnapshot();
  for(const [key,p] of pending){if(!p.sent)continue;if(snap?.fieldTimes?.[key]>p.at&&snap.values[key]===p.value)pending.delete(key);else if(Date.now()-p.at>=10000){pending.delete(key);expired=true}}
  if(expired&&active)show('unconfirmed');
  const v=values();art.update(scheduled()?{...v,...Object.fromEntries(seatKeys.map(k=>[k,0]))}:v);
  for(const side of ['driver','passenger']){const label=$(side+'SeatSchedule'),waiting=scheduled()&&(v[side+'Heat']>0||v[side+'Vent']>0);label.hidden=!waiting;if(waiting)setText(label.querySelector('b'),'زمان‌بندی شده')}
  shortcutStates(snap?.values||{}).forEach(([asset,label],i)=>shortcuts[i].update(asset,label,shortcutBusy||shortcutJob?.status==='running',i===shortcutIndex&&(shortcutBusy||shortcutJob?.status==='running')));
  wheel.sync(v.hvacTemperature);
  for(const [id,key,stem] of [['climatePower','hvacOn','switch'],['climateAC','hvacCool','ac'],['climateDefrost','hvacDefrost','front_defrost']]){setImage($(id).querySelector('img'),`assets/climate/air_ic_${stem}_${v[key]===true?'on':'off'}_normal.webp`);$(id).setAttribute('aria-pressed',String(v[key]===true));$(id).setAttribute('aria-busy',String(pending.has(key)))}
  $('climateAC').disabled=v.hvacOn!==true;
  $('climatePower').setAttribute('aria-label',v.hvacOn?'خاموش کردن تهویه':'روشن کردن تهویه');
  for(const b of document.querySelectorAll('[data-seat]')){const key=b.dataset.seat,side=key.startsWith('driver')?'left':'right',kind=key.endsWith('Heat')?'heat':'vent',level=v[key]??0;setImage(b.querySelector('img'),`assets/climate/seat_${side}_${kind}_${level}_normal.webp`);b.setAttribute('aria-pressed',String(level>0));b.setAttribute('aria-busy',String(pending.has(key)));b.setAttribute('aria-valuetext',v[key]==null?'دریافت نشده':String(level))}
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
 function shortcutReply(r){
  if(r.status==='subscription_expired'){onExpired();return}
  if(r.control?.job){shortcutJob=r.control.job;show(shortcutJob.reason||shortcutJob.status)}
  else{shortcutJob=null;show(r.reason||r.status)}
 }
 async function shortcut(i){
  if(shortcutBusy||shortcutJob?.status==='running'){show('busy');return}
  if(!isConnected()){show('offline');return}
  const keys=i<2?['windowFL','windowFR','windowRL','windowRR']:['sunroof'];if(!keys.every(fresh)){show('data_unavailable');return}
  shortcutIndex=i;shortcutBusy=true;show('running');render();
  try{const r=await send({kind:'vehicle-command',action:'start',command:shortcutStates(getSnapshot()?.values||{})[i][2],parameters:{}});onReply();shortcutReply(r)}catch{show('unconfirmed')}
  finally{shortcutBusy=false;render()}
 }
 function stage(key,value){const p={value,at:Date.now(),id:++sequence,sent:false};pending.set(key,p);return p}
 function clearDrafts(){for(const t of drafts.values())clearTimeout(t);drafts.clear();clearTimeout(draftTimer)}
 async function submit(key,p,parameters,action='climate-send'){
  if(activationBlocked(key,p.value)){pending.delete(key);render();return}
  p.at=Date.now();p.sent=true;render();
  try{const r=await send({kind:'vehicle-command',action,command:climateCommands[key](p.value),parameters});onReply();if(r.control){timers=r.control;timerVersion++}if(r.status==='subscription_expired'){pending.delete(key);onExpired();return}if(!['accepted','confirmed','already'].includes(r.status)&&pending.get(key)===p){pending.delete(key);show(r.status)}}catch{if(pending.get(key)===p){pending.delete(key);show('unconfirmed')}}finally{render()}
 }
 async function saveDraft(){
  const settings=plan(),entries=[...pending].filter(([,p])=>!p.sent),version=++timerVersion;
  try{const r=await send({kind:'vehicle-command',action:'climate-draft',command:'900:1',parameters:settings});onReply();if(r.status==='subscription_expired'){onExpired();return}if(r.status!=='ok'){show(r.status);return}if(version===timerVersion)timers=r.control||timers}
  catch{show('unconfirmed')}finally{for(const [k,p] of entries)if(pending.get(k)===p)pending.delete(k);render()}
 }
 function activationBlocked(key,value){
  if(key==='hvacTemperature'||!value)return false;
  const battery=getSnapshot()?.values?.battery;
  if(!fresh('battery')||!Number.isFinite(battery)){show('data_unavailable');return true}
  if(battery<20){show('battery_low');return true}return false;
 }
 function change(key,value){
  if(!isConnected()){show('offline');return}if(!fresh(key)&&!(scheduled()&&timers.settings)){show('data_unavailable');return}
  if(!scheduled()&&activationBlocked(key,value))return;
  const p=stage(key,value),seat=seatKeys.includes(key),group=seat?key.startsWith('driver')?'driver':'passenger':key;
  if(seat&&value>0){const opposite=key.replace(/Heat|Vent$/,key.endsWith('Heat')?'Vent':'Heat');pending.delete(opposite);stage(opposite,0)}
  clearTimeout(drafts.get(group));
  render();
  if(scheduled()){clearTimeout(draftTimer);draftTimer=setTimeout(saveDraft,4000);return}
  drafts.set(group,setTimeout(()=>{drafts.delete(group);if(seat){const opposite=key.replace(/Heat|Vent$/,key.endsWith('Heat')?'Vent':'Heat');const o=pending.get(opposite);if(o){o.sent=true;o.at=Date.now()}}submit(key,p,key==='hvacTemperature'?{temperature:value}:{})},4000));
 }
 const confirm=document.createElement('dialog');confirm.className='shortcut-dialog';
 confirm.innerHTML='<h2>لغو زمان‌بندی</h2><p>با روشن کردن تهویه، زمان‌بندی لغو و تنظیمات تهویه و صندلی‌ها همین حالا اجرا می‌شود.</p><div class="climate-timer-actions"><button class="climate-action" data-yes>اجرا</button><button class="climate-action" data-no>بیخیال</button></div>';
 confirm.querySelector('[data-no]').style.background='#35435b';document.body.append(confirm);
 function ask(){return new Promise(resolve=>{confirm.querySelector('[data-yes]').onclick=()=>{confirm.returnValue='yes';confirm.close()};confirm.querySelector('[data-no]').onclick=()=>{confirm.returnValue='no';confirm.close()};confirm.onclose=()=>resolve(confirm.returnValue==='yes');confirm.returnValue='';confirm.showModal()})}
 async function immediate(key,value){
  if(confirming)return;if(!isConnected()){show('offline');return}if(!fresh('hvacOn')){show('data_unavailable');return}
  if(key==='hvacCool'&&values().hvacOn!==true){show('climate_off');return}
  if(activationBlocked(key,value))return;
  const conflict=scheduled()&&value&&(key==='hvacOn'||key==='hvacDefrost');
  if(conflict){confirming=true;const yes=await ask();confirming=false;if(!yes)return}
  const settings=plan();if(value&&(key==='hvacOn'||key==='hvacDefrost')&&!Object.values(settings).every(Number.isFinite)){show('data_unavailable');return}if((key==='hvacOn'||key==='hvacDefrost')&&value){clearDrafts();for(const [k,p] of pending)if(!p.sent)pending.delete(k)}
  const p=stage(key,value);
  if(value&&(key==='hvacOn'||key==='hvacDefrost')){stage('hvacTemperature',settings.temperature).sent=true;for(const k of seatKeys)stage(k,settings[k]).sent=true}
  if(key==='hvacOn'&&value)stage('hvacCool',settings.temperature<=24).sent=true;
  if(key==='hvacDefrost'&&value&&values().hvacOn!==true){stage('hvacOn',true).sent=true;stage('hvacCool',false).sent=true}
  await submit(key,p,value&&(key==='hvacOn'||key==='hvacDefrost')?settings:{},conflict?'climate-start-now':'climate-send');
 }
 $('climateAC').onclick=()=>immediate('hvacCool',!values().hvacCool);
 $('climatePower').onclick=()=>immediate('hvacOn',!values().hvacOn);
 $('climateDefrost').onclick=()=>immediate('hvacDefrost',!values().hvacDefrost);
 for(const b of document.querySelectorAll('[data-seat]'))b.onclick=()=>{const k=b.dataset.seat;if(values()[k]==null){show('data_unavailable');return}const battery=getSnapshot()?.values?.battery;const stopOnly=!scheduled()&&(!fresh('battery')||!Number.isFinite(battery)||battery<20);change(k,stopOnly&&values()[k]>0?0:(values()[k]+1)%4)};
 const next=new Date(Date.now()+3600000);
 const durationWheel=numberWheel($('climateDurationWheel'),{min:10,max:60,step:5});
 const hourWheel=numberWheel($('climateHourWheel'),{min:0,max:23,pad:true});
 const minuteWheel=numberWheel($('climateMinuteWheel'),{min:0,max:59,pad:true});
 let draftDuration=10,draftHour=next.getHours(),draftMinute=next.getMinutes();
 function allowed(kind){if(!isConnected()){show('offline');return false}if(!fresh('hvacOn')){show('data_unavailable');return false}if(kind==='start'&&values().hvacOn!==false){show('climate_on');return false}return true}
 function openTimer(kind){if(timers[kind+'At']>Date.now()||(kind==='stop'&&timers.waiting)){timer(kind);return}if(!allowed(kind))return;editing=kind;$('climateDurationInput').hidden=kind!=='stop';$('climateScheduleInput').hidden=kind!=='start';setText($('climateTimerHeading'),kind==='stop'?'تنظیم مدت کارکرد':'زمان‌بندی روشن شدن');$('climateTimerIcon').toggleAttribute('hidden',kind!=='stop');$('climateScheduleIcon').toggleAttribute('hidden',kind!=='start');$('climateTimerDialog').showModal();if(kind==='stop'){durationWheel.set(draftDuration);durationWheel.focus()}else{hourWheel.set(draftHour);minuteWheel.set(draftMinute);hourWheel.focus()}}
 $('climateTimerDismiss').onclick=()=>{$('climateTimerDialog').close();editing=null};
 $('climateTimerConfirm').onclick=async()=>{if(!editing||submitting)return;submitting=true;$('climateTimerConfirm').disabled=true;try{if(editing==='stop')draftDuration=durationWheel.value;else{draftHour=hourWheel.value;draftMinute=minuteWheel.value}await timer(editing)}finally{submitting=false;$('climateTimerConfirm').disabled=false}};
 async function timer(kind){
  if(!isConnected()){show('offline');return}
  const cancel=timers[kind+'At']>Date.now()||(kind==='stop'&&timers.waiting),on=values().hvacOn;
  if(!cancel){if(!fresh('hvacOn')){show('data_unavailable');return}if(kind==='start'&&on){show('climate_on');return}}
  const req={kind:'vehicle-command',action:cancel?'climate-cancel':'climate-timer',command:kind==='stop'?'900:0':'900:1'};
  if(!cancel&&kind==='stop')req.parameters={duration:durationWheel.value};
  if(!cancel&&kind==='start'){const h=hourWheel.value,m=minuteWheel.value,d=new Date();d.setHours(h,m,0,0);if(d.getTime()<Date.now()+10000)d.setDate(d.getDate()+1);req.startAt=d.getTime();req.parameters=plan();if(!Object.values(req.parameters).every(Number.isFinite)){show('data_unavailable');return}}
  const version=++timerVersion;
  try{const r=await send(req);onReply();if(r.status==='subscription_expired'){onExpired();return}if(r.status!=='ok'){show(r.status);return}if(version===timerVersion){timers=r.control||timers;if(kind==='start'&&!cancel){clearDrafts();pending.clear()}$('climateTimerDialog').close();editing=null}}catch{show('unconfirmed')}finally{render()}
 }
 $('climateDurationSet').onclick=()=>openTimer('stop');$('climateScheduleSet').onclick=()=>openTimer('start');
 async function refresh(){if(!active||refreshing)return;refreshing=true;const version=timerVersion;try{if(shortcutJob?.status==='running'&&!shortcutBusy){const r=await send({kind:'vehicle-command',action:'status',job:shortcutJob.id});onReply();shortcutReply(r)}const r=await send({kind:'vehicle-command',action:'climate-state'});if(r.status==='subscription_expired'){onExpired();return}onReply();if(r.status==='ok'&&version===timerVersion)timers=r.control||timers}catch{}finally{refreshing=false;render()}}
 document.addEventListener('visibilitychange',()=>{if(active&&!document.hidden)art.start();else art.stop()});
 return {render,refresh,enter(){active=true;art.start();render();requestAnimationFrame(alignShortcuts)},leave(){confirm.close();$('climateTimerDialog').close();editing=null;wheel.cancel();active=false;art.stop();$('climateDialog').close()}};
}
