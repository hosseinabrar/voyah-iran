import {showBlockedMessage} from './command-blocked.js';
import {setupReminder} from './reminder.js';
export function setupAlerts(pair,send,online){
 const el=id=>document.getElementById(id);
 const hvac=el('hvacAlert'),hvacSMS=el('hvacSMS');
 const alarm=el('alarmAlert'),alarmSMS=el('alarmSMS');
 const aux=el('auxAlert'),auxSMS=el('auxSMS');
 const charge=el('chargeAlert'),chargeSMS=el('chargeSMS');
 const main=el('departure'),sms=el('departureSMS'),panel=el('alertPanel'),toggle=el('pushSettings'),options=el('alertOptions');
 let state,owner,busy=false,next=0,error='';
 const registration=()=>navigator.serviceWorker?.getRegistration('/');
 const reminder=setupReminder(change,async()=>{
  if(!online()||owner!==pair())throw Error();
  return (await send(owner,{kind:'security',action:'state'})).security?.location;
 });
 function render(){
  const connected=online()&&owner===pair();
  main.checked=!!state?.enabled;sms.checked=!!state?.sms;
  main.disabled=busy||!state||!connected;
  sms.disabled=main.disabled||!state?.canSMS;
  el('smsOption').hidden=!main.checked;
  charge.checked=!!state?.charge;chargeSMS.checked=!!state?.chargeSMS;
  charge.disabled=main.disabled||typeof state?.charge!=='boolean';
  chargeSMS.disabled=charge.disabled||!state?.canSMS;
  el('chargeSMSOption').hidden=!charge.checked;
  reminder.render(state?.reminder,main.disabled,state?.canSMS);
  aux.checked=!!state?.aux;auxSMS.checked=!!state?.auxSMS;
  aux.disabled=main.disabled||typeof state?.aux!=='boolean';
  auxSMS.disabled=aux.disabled||!state?.canSMS;
  el('auxSMSOption').hidden=!aux.checked;
  alarm.checked=!!state?.alarm;alarmSMS.checked=!!state?.alarmSMS;
  alarm.disabled=main.disabled||typeof state?.alarm!=='boolean';
  alarmSMS.disabled=alarm.disabled||!state?.canSMS;
  el('alarmSMSOption').hidden=!alarm.checked;
  hvac.checked=!!state?.climate;hvacSMS.checked=!!state?.climateSMS;
  hvac.disabled=main.disabled||typeof state?.climate!=='boolean';
  hvacSMS.disabled=hvac.disabled||!state?.canSMS;
  el('hvacSMSOption').hidden=!hvac.checked;
  const any=hvac.checked||alarm.checked||aux.checked||main.checked||charge.checked||state?.reminder?.enabled;
  el('pushStatus').textContent=!connected?'آفلاین':!state?'—':any?'فعال':'غیرفعال';
  el('alertHint').textContent=!connected?'برای تغییر تنظیمات، با پیامک بیدارباش به خودرو متصل شوید.':
   busy?'در حال ارتباط با خودرو…':error||(state&&typeof state.aux!=='boolean'?'برای هشدار باتری ۱۲ ولت، نرم‌افزار تی‌باکس را به‌روز کنید.':any?(state.canSMS?'':'برای دریافت پیامک، شمارهٔ بیدارباش را ثبت کنید.'):'');
 }
 async function write(sub,enabled,withSMS,charging,withChargeSMS,settings=state.reminder,auxEnabled=state.aux,auxText=state.auxSMS,alarmEnabled=state.alarm,alarmText=state.alarmSMS,climate=state.climate,climateSMS=state.climateSMS){
  if(owner!==pair()||!online())throw Error();
  const r=await send(owner,{kind:'alerts',action:typeof state.climate==='boolean'?'set-v6':typeof state.alarm==='boolean'?'set-v5':typeof state.aux==='boolean'?'set-v4':settings?'set-v3':typeof state.charge==='boolean'?'set-v2':'set',alerts:{climate,climateSMS,alarm:alarmEnabled,alarmSMS:alarmText,aux:auxEnabled,auxSMS:auxText,reminder:settings,enabled,sms:withSMS,charge:charging,chargeSMS:withChargeSMS,subscription:sub?.toJSON()}});
  if(!r.alerts||r.status!=='ok')throw Error();
  state=r.alerts;
 }
 let registering=null,asked=false;
 async function securitySubscription(){
  if(!window.PushManager||window.Notification?.permission!=='granted')return null;
  if(registering)return registering;
  registering=(async()=>{
   const reg=await registration();
   if(!reg||new URL(reg.scope).pathname!=='/')return null;
   const existing=await reg.pushManager.getSubscription();
   if(existing)return existing;
   const res=await fetch('/v2/push/key',{cache:'no-store',signal:AbortSignal.timeout(8000)});
   if(!res.ok)throw Error();
   const key=(await res.text()).trim();
   if(!/^[A-Za-z0-9_-]{87}$/.test(key))throw Error();
   return reg.pushManager.subscribe({userVisibleOnly:true,applicationServerKey:Uint8Array.from(atob(key.replaceAll('-','+').replaceAll('_','/')+'='),c=>c.charCodeAt(0))});
  })();
  try{return await registering}finally{registering=null}
 }
 // Browsers require a user gesture for the system permission prompt.
 const promptAvailable=()=>window.PushManager&&window.Notification?.permission==='default';
 function askPermission(){
  if(asked||!promptAvailable())return;
  asked=true;
  Notification.requestPermission().then(async permission=>{
   if(permission==='granted'){await securitySubscription();next=0;if(pair())await sync(true)}
  }).catch(()=>{});
 }
 const pairedNotice=el('pairedNotice');
 function pairingSucceeded(){
  if(pair()&&promptAvailable())pairedNotice.showModal();
 }
 el('pairedNoticeContinue').onclick=()=>{
  pairedNotice.close();
  askPermission();
 };
 document.addEventListener('click',e=>{
  if(e.isTrusted&&!pairedNotice.open&&online()&&owner===pair()&&state?.pairingNotice)askPermission();
 },true);
 async function sync(force=false){
  if(busy)return;
  if(owner!==pair()){reminder.reset();owner=pair();state=null;next=0}
  if(!owner||!online()){next=0;render();return}
  if(!force&&Date.now()<next){render();return}
  busy=true;error='';render();
  try{
   const r=await send(owner,{kind:'alerts',action:'get'});
   if(!r.alerts||r.status!=='ok'){state=null;error='برای استفاده از یادآور، نرم‌افزار تی‌باکس را به‌روز کنید.';return}
   state=r.alerts;
   if(state.pairingNotice){
    const sub=await securitySubscription();
    if(sub && sub.endpoint!==state.endpoint){
     const result=await send(owner,{kind:'alerts',action:'register-push',alerts:{subscription:sub.toJSON()}});
     if(result.status!=='ok'||!result.alerts)throw Error();
     state=result.alerts;
    }
    if(!sub)error='برای دریافت اعلان امنیتی، اجازهٔ اعلان گوشی را فعال کنید.';
   }else if(state.alarm||state.aux||state.enabled||state.charge||state.reminder?.enabled){
    const reg=await registration();
    const sub=await reg?.pushManager?.getSubscription();
    if(sub&&sub.endpoint!==state.endpoint)await write(sub,state.enabled,state.sms,state.charge,state.chargeSMS);
    if(!sub)error='اشتراک اعلان گوشی در دسترس نیست. اجازهٔ اعلان را بررسی و یادآور را دوباره فعال کنید.';
   }
  }catch{error='دریافت تنظیمات انجام نشد.'}
  finally{next=Date.now()+60000;busy=false;render()}
 }
 async function change(settings=state?.reminder){
  const climate=hvac.checked,climateSMS=hvacSMS.checked,alarmEnabled=alarm.checked,alarmText=alarmSMS.checked,auxEnabled=aux.checked,auxText=auxSMS.checked,enabled=main.checked,withSMS=sms.checked,charging=charge.checked,withChargeSMS=chargeSMS.checked;
  if(busy||!online()||!state){render();return}
  busy=true;error='';render();
  try{
   let sub;
   if(climate||alarmEnabled||auxEnabled||enabled||charging||settings?.enabled){
    if(!window.Notification||!window.PushManager||await Notification.requestPermission()!=='granted'){
     error='اجازهٔ اعلان را در تنظیمات گوشی فعال کنید.';return
    }
    sub=await securitySubscription();
    if(!sub)throw Error();
   }
   await write(sub,enabled,withSMS,charging,withChargeSMS,settings,auxEnabled,auxText,alarmEnabled,alarmText,climate,climateSMS);return true;
  }catch{error='ذخیرهٔ تنظیمات تأیید نشد. اتصال را بررسی کنید.';next=0}
  finally{busy=false;render()}
 }
 hvac.onchange=hvacSMS.onchange=alarm.onchange=alarmSMS.onchange=aux.onchange=auxSMS.onchange=main.onchange=sms.onchange=charge.onchange=chargeSMS.onchange=()=>change();
 toggle.onclick=()=>{
  if(!online())return showBlockedMessage('ارتباط با خودرو برقرار نیست.');
  const opening=toggle.getAttribute('aria-expanded')!=='true';
  toggle.setAttribute('aria-expanded',String(opening));
  options.inert=!opening;
  if(opening)sync(true);
 };
 const help={guardInfo:'guardDetails',hvacInfo:"hvacDetails",alarmInfo:'alarmDetails',alertInfo:'doorDetails',chargeInfo:'chargeDetails',reminderInfo:'reminderDetails',auxInfo:'auxDetails'};
 for(const [button,body] of Object.entries(help)){
  el(button).onclick=()=>{
   el('alertHeading').textContent=el(button).closest('.alertRow, .guard-heading').querySelector('label').textContent;
   for(const section of panel.querySelectorAll(':scope > div'))section.hidden=section.id!==body;
   panel.showModal();panel.scrollTop=0;
  };
 }
 el('leaveAlerts').onclick=()=>panel.close();
 panel.onclick=e=>{
  if(e.target!==panel)return;
  const r=panel.getBoundingClientRect();
  if(e.clientX<r.left||e.clientX>r.right||e.clientY<r.top||e.clientY>r.bottom)panel.close();
 };
 setInterval(()=>{if(!online()){next=0;if(panel.open||!el('morePanel').hidden)render()}},1000);
 return {sync,securitySubscription,pairingSucceeded};
}
