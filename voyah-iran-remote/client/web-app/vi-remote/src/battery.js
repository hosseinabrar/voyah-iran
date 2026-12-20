import {showBlockedMessage} from './command-blocked.js';
import {openDialog,closeDialog} from './motion.js';
import {showFeedback} from './feedback.js';
import {numberWheel} from './number-wheel.js';
import {setText,setVisible,change} from './motion.js';
const $=id=>document.getElementById(id);
const n=(v,d=0)=>typeof v==='number'&&Number.isFinite(v)?v.toFixed(d):'—';
// Net DC power entering the pack, not charger AC input power.
export function batteryChargePower(snapshot,now=Date.now()){
 const v=snapshot?.values||{},times=snapshot?.fieldTimes||{};
 if(v.charging!==true||v.chargeConnected!==true)return undefined;
 if(!['charging','chargeConnected','batteryVoltage','batteryCurrent'].every(k=>times[k]>0&&times[k]<=now+1000&&now-times[k]<=30000))return undefined;
 const volts=v.batteryVoltage,amps=v.batteryCurrent;
 if(!Number.isFinite(volts)||volts<=0||volts>800||!Number.isFinite(amps)||amps < -600||amps>1000)return undefined;
 // OEM current is negative during charging. Do not turn discharge into charge.
 return volts*Math.max(0,-amps)/1000;
}
export function batteryPolicy(snapshot,now=Date.now(),busy=false){
 const v=snapshot?.values||{}, times=snapshot?.fieldTimes||{};
 const fresh=keys=>keys.every(k=>times[k]>0&&now-times[k]<=30000&&times[k]<=now+5000&&v[k]!==undefined);
 const rawValid=[['chargeAcState',7],['chargeDcState',7],['chargeBmsState',9]].every(([k,max])=>fresh([k])&&Number.isInteger(v[k])&&v[k]>=0&&v[k]<=max);
 const common=busy?'در انتظار پاسخ خودرو…':'';
 // OEM ChargeFragment/Binding: SOC limit has no charging/connector gate.
 // Scheduling is blocked only by AC==3, DC==3 or BMS preheat==9.
 const limit=common||(!fresh(['chargeLimit'])?'حداکثر شارژ خودرو هنوز دریافت نشده.':(!fresh(['chargeLimitControl'])||v.chargeLimitControl!==true)?'تنظیم از راه دور برای این خودرو در دسترس نیست.':'');
 const schedule=common||(!rawValid?'برای دریافت وضعیت تازه، تازه‌سازی کنید.':v.chargeAcState===3||v.chargeDcState===3?'هنگام شارژ امکان تغییر زمان‌بندی نیست.':v.chargeBmsState===9?'هنگام پیش‌گرمایش باتری امکان تغییر زمان‌بندی نیست.':!fresh(['chargeScheduled'])?'وضعیت زمان‌بندی هنوز دریافت نشده.':(!fresh(['chargeScheduleControl'])||v.chargeScheduleControl!==true)?'تنظیم از راه دور برای این خودرو در دسترس نیست.':'');
 return {limit,schedule};
}
export function batteryArtworkState(percent,charging){
 const known=typeof percent==='number'&&Number.isFinite(percent)&&percent>=0&&percent<=100;
 const cells=known?(percent===0?0:percent<26?1:percent<51?2:percent<76?3:4):0;
 return {cells,color:cells<=1&&known?'red':'green',known};
}
// OEM pack current is discharge-positive; the UI displays charge-positive.
export function displayedBatteryCurrent(value){if(!Number.isFinite(value))return null;const rounded=Number((-value).toFixed(1));return rounded===0?0:rounded}
export function chargingPresentation(v,now=Date.now()){
 const disconnected=v.chargeConnected===false;
 const charging=v.chargeConnected===true&&v.charging===true;
 const complete=v.chargeConnected===true&&!charging&&v.chargeComplete===true;
 const waiting=v.chargeConnected===true&&!charging&&!complete&&(v.chargeWaiting===true||v.chargeScheduled===true);
 const duration=(minutes,suffix)=>{
  if(minutes<1)return `کمتر از ۱ دقیقه ${suffix}`;
  const m=Math.ceil(minutes),hours=Math.floor(m/60),remaining=m%60;
  const parts=[];if(hours)parts.push(`${hours} ساعت`);if(remaining)parts.push(`${remaining} دقیقه`);
  return `${parts.join(' و ')} ${suffix}`;
 };
 let eta='';
 if(charging&&Number.isFinite(v.chargeRemainingMinutes))eta=duration(v.chargeRemainingMinutes,'تا تکمیل');
 if(waiting){
  if(Number.isFinite(v.chargeNextStartAt)){
   eta=v.chargeNextStartAt>now?duration((v.chargeNextStartAt-now)/60000,'تا شروع'):'زمان شروع رسیده';
  }else if(validTime(v.chargeStart)){
   // The car stores a daily Iran wall-clock time, independent of the phone's zone.
   const [hour,minute]=v.chargeStart.split(':').map(Number);
   const iranMinutes=(now+210*60000)%86400000/60000;
   const left=hour*60+minute-iranMinutes;
   eta=left<=0&&left>-1?'زمان شروع رسیده':duration(left<0?left+1440:left,'تا شروع');
  }
 }
 return {charging,complete,waiting,color:charging||complete?'green':waiting?'yellow':'',
 label:disconnected?'شارژر وصل نیست':charging?'در حال شارژ':complete?'شارژ کامل شد':waiting?'در انتظار شروع شارژ':v.chargeConnected===true?'شارژر متصل است':'وضعیت شارژ نامشخص',eta};
}
export function setupBattery({getSnapshot,send,refresh,onExpired}){
 let pending=false,dirty=false,cooldownUntil=0;
 const busy=()=>pending||performance.now()<cooldownUntil;
 const render=()=>{
  const snapshot=getSnapshot(),v=snapshot?.values||{};
  const val=k=>v[k];
  const text=(id,x)=>setText($(id),x);
  $('batteryPanel').classList.toggle('stale',!snapshot||Date.now()-snapshot.observedAt>60000||Date.now()-(snapshot.fieldTimes?.battery||0)>60000);
  text('batteryPercent',n(val('battery'))+'%');
  const state=chargingPresentation(Object.fromEntries(['charging','chargeComplete','chargeWaiting','chargeConnected','chargeScheduled','chargeStart','chargeRemainingMinutes','chargeNextStartAt'].map(k=>[k,val(k)])));
  const {charging,complete,waiting}=state;
  $('batteryPanel').classList.toggle('is-charging',charging);
  $('batteryPanel').classList.toggle('is-waiting',waiting);
  $('batteryPanel').classList.toggle('is-charge-idle',val('chargeConnected')===false||complete);
  text('batteryChargeState',state.label);
  const art=batteryArtworkState(val('battery'),charging);
  if($('batteryArtwork').dataset.color!==art.color)change($('batteryArtwork'),()=>$('batteryArtwork').dataset.color=art.color);
  $('batteryArtwork').setAttribute('aria-label',art.known?`${n(val('battery'))}%`:'وضعیت باتری نامشخص');
  for(const [i,cell] of [...$('batteryArtwork').querySelectorAll('.battery-cells img')].entries()){if(cell.classList.contains('filled')!==(i<art.cells))change(cell,()=>cell.classList.toggle('filled',i<art.cells));cell.classList.toggle('charging-cell',charging&&i===Math.max(0,art.cells-1));}
  setVisible($('batteryArtwork').querySelector('.battery-art-bolt'),charging);
  setVisible($('chargingBolt'),charging);
  $('batteryChargeState').className=state.color;
  setVisible($('batteryPower'),charging||waiting);
  text('batteryPower',charging?n(batteryChargePower(snapshot),1)+' kW':waiting?'– kW':'');
  $('batteryEta').className=waiting?'yellow':'';
  text('batteryEta',state.eta);
  for(const [id,key,unit,d] of [['packVoltage','batteryVoltage',' V',1],['packCurrent','batteryCurrent',' A',1],['packTemp','batteryTemperature','°C',0],['batteryHealth','batteryHealth','%',0],['auxVoltage','auxVoltage',' V',1],['auxSOC','auxSOC','%',0]])text(id,n(key==='batteryCurrent'?displayedBatteryCurrent(val(key)):val(key),d)+unit);
  if(!dirty&&!pending){const next=String(Number.isFinite(val('chargeLimit'))?val('chargeLimit'):80);if($('chargeLimitInput').value!==next)change($('chargeLimitInput'),()=>$('chargeLimitInput').value=next);text('chargeLimitValue',n(val('chargeLimit'))+'%')}
  $('chargeLimitInput').style.setProperty('--fill',`${Math.max(0,Math.min(100,(Number($('chargeLimitInput').value)-60)/40*100))}%`);
  const policy=batteryPolicy(snapshot,Date.now(),busy());
  $('chargeLimitInput').disabled=!!policy.limit;$('applyChargeLimit').disabled=!policy.limit&&!dirty;$('applyChargeLimit').setAttribute('aria-disabled',String(!!policy.limit||!dirty));
  $('scheduleToggle').disabled=false;$('editSchedule').disabled=false;for(const id of ['scheduleToggle','editSchedule'])$(id).setAttribute('aria-disabled',String(!!policy.schedule));
  $('scheduleToggle').checked=val('chargeScheduled')===true;
  text('limitReason',policy.limit);text('scheduleReason',policy.schedule);
  text('scheduleTimes',validTime(val('chargeStart'))&&validTime(val('chargeEnd'))?`${val('chargeStart')} — ${val('chargeEnd')}`:'— : —');
  if($('scheduleDialog').open){$('scheduleSave').disabled=false;$('scheduleSave').setAttribute('aria-disabled',String(!!policy.schedule));}
 };
 async function command(action,parameters){
  const policy=batteryPolicy(getSnapshot(),Date.now(),busy());
  const blocked=action==='limit'?policy.limit:policy.schedule;if(blocked){showBlockedMessage(blocked);render();return;}
  if($('scheduleDialog').open)closeDialog($('scheduleDialog'));pending=true;cooldownUntil=performance.now()+2500;setTimeout(()=>render(),2500);render();
  try{
   const r=await send({kind:'battery-command',action,...parameters});
   if(r.status==='subscription_expired'){onExpired();return}
   dirty=false;
  }catch{dirty=false}
  finally{pending=false;render();await refresh();render()}
 }
 $('chargeLimitInput').oninput=()=>{dirty=true;$('chargeLimitInput').style.setProperty('--fill',`${(Number($('chargeLimitInput').value)-60)/40*100}%`);$('chargeLimitValue').textContent=$('chargeLimitInput').value+'%';$('applyChargeLimit').disabled=false};
 $('applyChargeLimit').onclick=()=>command('limit',{percent:Number($('chargeLimitInput').value)});
 $('scheduleToggle').onchange=()=>{
  const blocked=batteryPolicy(getSnapshot(),Date.now(),busy()).schedule;if(blocked){showBlockedMessage(blocked);render();return;}
  const v=getSnapshot()?.values||{};
  if($('scheduleToggle').checked&&(!validTime(v.chargeStart)||!validTime(v.chargeEnd))){openSchedule();render();return}
  command('schedule',{enabled:$('scheduleToggle').checked,start:v.chargeStart,end:v.chargeEnd});
 };
 const scheduleWheels=['StartHour','StartMinute','EndHour','EndMinute'].map(key=>numberWheel($('schedule'+key),{min:0,max:key.endsWith('Hour')?23:59,pad:true}));
 function openSchedule(){const blocked=batteryPolicy(getSnapshot(),Date.now(),busy()).schedule;if(blocked){showBlockedMessage(blocked);return;}const v=getSnapshot()?.values||{};const times=[validTime(v.chargeStart)?v.chargeStart:'23:00',validTime(v.chargeEnd)?v.chargeEnd:'07:00'];openDialog($('scheduleDialog'));times.flatMap(t=>t.split(':').map(Number)).forEach((n,i)=>scheduleWheels[i].set(n));scheduleWheels[0].focus();render()}
 const selectedTime=offset=>scheduleWheels.slice(offset,offset+2).map(w=>String(w.value).padStart(2,'0')).join(':');
 $('editSchedule').onclick=openSchedule;$('scheduleCancel').onclick=()=>closeDialog($('scheduleDialog'));
 $('scheduleSave').onclick=()=>{const start=selectedTime(0),end=selectedTime(2);if(!validTime(start)||!validTime(end)||start===end){showFeedback();return}command('schedule',{enabled:true,start,end})};
 return {render};
}
function validTime(v){return typeof v==='string'&&/^([01][0-9]|2[0-3]):[0-5][0-9]$/.test(v)}
