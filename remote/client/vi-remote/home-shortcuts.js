import {commandConfirmation} from './command-confirmation.js';
import {setImage,setText} from './motion.js';

export const shortcutReasons={
 offline:'ارتباط با خودرو برقرار نیست. پس از اتصال دوباره تلاش کنید.',
 data_unavailable:'اطلاعات تازهٔ خودرو هنوز دریافت نشده است. چند لحظه صبر کنید.',
 park_required:'برای انجام این فرمان، دنده باید در حالت P باشد.',
 ready_off_required:'این فرمان در حالت آمادهٔ حرکت انجام نمی‌شود. ابتدا خودرو را از حالت آماده خارج کنید.',
 power_mode:'برای این فرمان، برق خودرو باید خاموش باشد یا خودرو در حالت روشن‌شده از راه دور باشد.',
 lock_required:'برای بوق و فلاشر، ابتدا درهای خودرو را قفل کنید.',
 already:'خودرو از قبل در همین وضعیت است.',
 busy:'فرمان دیگری در حال انجام است. تا پایان آن صبر کنید.',
 profile_unavailable:'این فرمان در نسخهٔ نصب‌شدهٔ خودرو در دسترس نیست.',
 sequence_unverified:'این فرمان در نسخهٔ نصب‌شدهٔ خودرو در دسترس نیست.',
 state_blocked:'وضعیت فعلی خودرو اجازهٔ انجام این فرمان را نمی‌دهد.',
 unconfirmed:'نتیجهٔ فرمان تأیید نشد. پیش از تلاش دوباره، وضعیت خودرو را بررسی کنید.',
 failed:'فرمان انجام نشد. وضعیت خودرو را بررسی کنید.',
 confirmed:'انجام فرمان تأیید شد.',accepted:'درخواست دریافت شد؛ انجام آن هنوز تأیید نشده است.',
 running:'در حال انجام فرمان…'
};
export function shortcutStates(v={}){
 const windowsOpen=['FL','FR','RL','RR'].some(side=>['open','vent'].includes(v['window'+side]));
 const roofOpen=['open','vent'].includes(v.sunroof);
 return [
 [v.locked===false?'lock-closed':'lock-open',v.locked===false?'قفل کردن':'باز کردن',v.locked===false?'10:1':'10:0',['locked']],
 ['hazard','فلاشر','5:1',[]],['find','بوق و فلاشر','1:2',[]],
 ['power','روشن کردن','1:241',[]],
 [v.trunk===true?'trunk-closed':'trunk-open',v.trunk===true?'بستن صندوق':'باز کردن صندوق',v.trunk===true?'11:0':'11:1',['trunk']],
 [windowsOpen?'windows-closed':'windows-vent',windowsOpen?'بستن شیشه‌ها':'تهویه شیشه‌ها',windowsOpen?'8:0':'8:2',['windowFL','windowFR','windowRL','windowRR']],
 [roofOpen?'sunroof-closed':'sunroof-vent',roofOpen?'بستن سانروف':'تهویه سانروف',roofOpen?'9:0':'9:2',['sunroof']],
 ['climate','تهویه',null,[]]
 ];
}
export function shortcutBlock(snapshot,state,connected,busy,now=Date.now()){
 if(!state[2])return '';
 if(busy)return 'busy';
 if(!connected)return 'offline';
 const a=snapshot?.values?.homeAvailability;
 if(!a||!Number.isFinite(a.observedAt)||now-a.observedAt>=10000||a.observedAt>now+5000)return 'data_unavailable';
 for(const k of state[3]){const at=snapshot.fieldTimes?.[k];if(!at||now-at>=10000||at>now+5000||snapshot.values[k]==null)return 'data_unavailable'}
 if(a.busy)return 'busy';
 const entry=a.commands?.[state[2]];
 return entry?.available===true?'':entry?.reason||a.reason||'data_unavailable';
}
export function createShortcut(onClick){
 const button=document.createElement('button');button.type='button';button.className='home-shortcut';
 const icon=document.createElement('img');icon.className='home-shortcut-icon';icon.alt='';icon.width=32;icon.height=32;
 const label=document.createElement('span');label.className='home-shortcut-label';button.append(icon,label);button.onclick=onClick;
 return {button,update(asset,caption,blocked,running){setImage(icon,`assets/shortcuts/${asset.includes('.')?asset:asset+'.png'}`);setText(label,caption);button.classList.toggle('is-blocked',!!blocked);button.classList.toggle('is-running',running);button.setAttribute('aria-disabled',String(!!blocked));button.setAttribute('aria-busy',String(running))}};
}
export function setupHomeShortcuts(container,{getSnapshot=()=>null,isConnected=()=>false,send,onExpired=()=>{},onReply=()=>{},onRefresh=()=>{},onClimate=()=>{}}={}){
 const confirmation=commandConfirmation();
 let confirming=false;
 let busy=false,job=null,selected=null,polling=false,uncertain=false,startedAt=0;
 const dialog=document.createElement('dialog');dialog.className='shortcut-dialog';dialog.setAttribute('aria-labelledby','shortcutDialogTitle');dialog.setAttribute('aria-describedby','shortcutDialogMessage');
 const title=document.createElement('h2');title.id='shortcutDialogTitle';
 const message=document.createElement('p');message.id='shortcutDialogMessage';message.setAttribute('aria-live','polite');
 const close=document.createElement('button');close.type='button';close.textContent='باشه';close.onclick=()=>dialog.close();dialog.append(title,message,close);document.body.append(dialog);
 function show(caption,reason){title.textContent=caption;setText(message,shortcutReasons[reason]||shortcutReasons.state_blocked);if(!dialog.open)dialog.showModal()}
 function updateDialog(reason){if(dialog.open)setText(message,shortcutReasons[reason]||shortcutReasons.state_blocked)}
 const items=Array.from({length:8},(_,index)=>createShortcut(()=>click(index)));container.replaceChildren(...items.map(x=>x.button));
 function render(){const snapshot=getSnapshot();shortcutStates(snapshot?.values).forEach((state,index)=>{const blocked=shortcutBlock(snapshot,state,isConnected(),busy||job?.status==='running');items[index].update(state[0],state[1],blocked,selected===state[2]&&(busy||job?.status==='running'))})}
 function reply(r){if(r.status==='subscription_expired'){dialog.close();onExpired();return}onReply();if(r.control?.job){const next=r.control.job;if(uncertain&&(next.command!==selected||next.updatedAt<startedAt)){job=null;uncertain=false;updateDialog('unconfirmed');return}job=next;uncertain=false;updateDialog(job.reason||job.status)}else if(r.status==='not_found'){job=null;uncertain=false;updateDialog('unconfirmed')}else{updateDialog(r.reason||r.status)}}
 async function click(index){
  if(confirming)return;
  const snapshot=getSnapshot(),state=shortcutStates(snapshot?.values)[index];if(!state[2]){onClimate();return;}
  const blocked=shortcutBlock(snapshot,state,isConnected(),busy||job?.status==='running');if(blocked){show(state[1],blocked);return}
  confirming=true;
  const accepted=await confirmation.ask(state[2]);confirming=false;if(!accepted)return;
  const current=getSnapshot(),currentState=shortcutStates(current?.values)[index];
  if(currentState[2]!==state[2]){show(state[1],'already');return}
  const reason=shortcutBlock(current,currentState,isConnected(),busy||job?.status==='running');
  if(reason){show(state[1],reason);return}
  selected=state[2];startedAt=Date.now();busy=true;job=null;show(state[1],'running');render();
  try{reply(await send({kind:'vehicle-command',action:'start',command:selected,parameters:{}}))}
  catch{uncertain=true;job={status:'running'};updateDialog('unconfirmed')}
  finally{busy=false;render();onRefresh()}
 }
 async function refresh(){
  if(polling||busy||job?.status!=='running'||!isConnected())return;polling=true;
  try{reply(await send({kind:'vehicle-command',action:'status',job:uncertain?'':job.id||''}))}
  catch{updateDialog('unconfirmed')}
  finally{polling=false;render()}
 }
 return {render,refresh};
}
