import {showBlockedMessage} from './command-blocked.js';
import {setupReminder} from './reminder.js';
export function setupAlerts(pair,send,online){
 const el=id=>document.getElementById(id);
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
  const any=aux.checked||main.checked||charge.checked||state?.reminder?.enabled;
  el('pushStatus').textContent=!connected?'آفلاین':!state?'—':any?'فعال':'غیرفعال';
  el('alertHint').textContent=!connected?'برای تغییر تنظیمات، با پیامک بیدارباش به خودرو متصل شوید.':
   busy?'در حال ارتباط با خودرو…':error||(state&&typeof state.aux!=='boolean'?'برای هشدار باتری ۱۲ ولت، نرم‌افزار تی‌باکس را به‌روز کنید.':any?(state.canSMS?'':'برای دریافت پیامک، شمارهٔ بیدارباش را ثبت کنید.'):'');
 }
 async function write(sub,enabled,withSMS,charging,withChargeSMS,settings=state.reminder,auxEnabled=state.aux,auxText=state.auxSMS){
  if(owner!==pair()||!online())throw Error();
  const r=await send(owner,{kind:'alerts',action:typeof state.aux==='boolean'?'set-v4':settings?'set-v3':typeof state.charge==='boolean'?'set-v2':'set',alerts:{aux:auxEnabled,auxSMS:auxText,reminder:settings,enabled,sms:withSMS,charge:charging,chargeSMS:withChargeSMS,subscription:sub?.toJSON()}});
  if(!r.alerts||r.status!=='ok')throw Error();
  state=r.alerts;
 }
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
   if(state.aux||state.enabled||state.charge||state.reminder?.enabled){
    const reg=await registration();
    const sub=await reg?.pushManager?.getSubscription();
    if(sub&&sub.endpoint!==state.endpoint)await write(sub,state.enabled,state.sms,state.charge,state.chargeSMS);
    if(!sub)error='اشتراک اعلان گوشی در دسترس نیست. اجازهٔ اعلان را بررسی و یادآور را دوباره فعال کنید.';
   }
  }catch{error='دریافت تنظیمات انجام نشد.'}
  finally{next=Date.now()+60000;busy=false;render()}
 }
 async function change(settings=state?.reminder){
  const auxEnabled=aux.checked,auxText=auxSMS.checked,enabled=main.checked,withSMS=sms.checked,charging=charge.checked,withChargeSMS=chargeSMS.checked;
  if(busy||!online()||!state){render();return}
  busy=true;error='';render();
  try{
   let sub;
   if(auxEnabled||enabled||charging||settings?.enabled){
    if(!window.Notification||!window.PushManager||await Notification.requestPermission()!=='granted'){
     error='اجازهٔ اعلان را در تنظیمات گوشی فعال کنید.';return
    }
    const reg=await registration();
    if(!reg||new URL(reg.scope).pathname!=='/')throw Error();
    sub=await reg.pushManager.getSubscription();
    if(!sub){
     const res=await fetch('/v2/push/key',{cache:'no-store',signal:AbortSignal.timeout(8000)});
     if(!res.ok)throw Error();
     const key=(await res.text()).trim();
     if(!/^[A-Za-z0-9_-]{87}$/.test(key))throw Error();
     sub=await reg.pushManager.subscribe({userVisibleOnly:true,applicationServerKey:Uint8Array.from(atob(key.replaceAll('-','+').replaceAll('_','/')+'='),c=>c.charCodeAt(0))});
    }
   }
   await write(sub,enabled,withSMS,charging,withChargeSMS,settings,auxEnabled,auxText);return true;
  }catch{error='ذخیرهٔ تنظیمات تأیید نشد. اتصال را بررسی کنید.';next=0}
  finally{busy=false;render()}
 }
 aux.onchange=auxSMS.onchange=main.onchange=sms.onchange=charge.onchange=chargeSMS.onchange=()=>change();
 toggle.onclick=()=>{
  if(!online())return showBlockedMessage('ارتباط با خودرو برقرار نیست.');
  const opening=toggle.getAttribute('aria-expanded')!=='true';
  toggle.setAttribute('aria-expanded',String(opening));
  options.inert=!opening;
  if(opening)sync(true);
 };
 const help={alertInfo:'doorDetails',chargeInfo:'chargeDetails',reminderInfo:'reminderDetails',auxInfo:'auxDetails'};
 for(const [button,body] of Object.entries(help)){
  el(button).onclick=()=>{
   el('alertHeading').textContent=el(button).closest('.alertRow').querySelector('label').textContent;
   for(const id of Object.values(help))el(id).hidden=id!==body;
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
 return {sync};
}
