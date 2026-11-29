import {openDialog,closeDialog,enterSurface} from './motion.js';
import {showFeedback} from './feedback.js';
import {setText} from './motion.js';
const PAGE_SIZE=50;
const $=id=>document.getElementById(id);
const digits=s=>s.replace(/[۰-۹٠-٩]/g,c=>String(c.charCodeAt(0)-(c>='۰'?1776:1632)));
const date=new Intl.DateTimeFormat('fa-IR-u-nu-latn',{month:'short',day:'numeric'}),clock=new Intl.DateTimeFormat('en-GB',{hour:'2-digit',minute:'2-digit'});
export function smsDate(at,full=false){const d=new Date(at),today=new Date();const day=new Date(today.getFullYear(),today.getMonth(),today.getDate());const yesterday=new Date(day);yesterday.setDate(day.getDate()-1);const label=d>=day?'امروز':d>=yesterday?'دیروز':date.format(d);return full?`${label}، ${clock.format(d)}`:d>=day?clock.format(d):label}
export function setupMessages({send,onExpired,onReply}){
 let pageIndex=0,cursors=[''],items=[],total=0;
 let tab='inbox',detail=null,next='',blocked=[],busy=false,revision=0,loaded=0,refreshing=false;
 const errors={sms_unavailable:'پیامک در دسترس نیست. دوباره تلاش کنید.',send_unknown:'نتیجهٔ ارسال مشخص نشد. پیش از ارسال دوباره، دریافت پیام را بررسی کنید.',send_failed:'پیام ارسال نشد. دوباره تلاش کنید.',invalid_sms:'شماره و متن پیام را بررسی کنید. متن حداکثر 500 نویسه و بدون شکلک باشد.',storage_failed:'ذخیرهٔ تغییرات انجام نشد. دوباره تلاش کنید.',message_missing:'این پیام دیگر موجود نیست.'};
 async function request(args){const r=await send({kind:'sms',...args});if(r.status==='subscription_expired'){onExpired();throw Error('')};if(r.status!=='ok')throw Error(errors[r.status]||'ارتباط برقرار نشد. دوباره تلاش کنید.');onReply(r.sms?.observedAt);return r.sms||{}}
 function notice(text,success=false){if(text&&!success)showFeedback()}
 let visibleMode='';
 function mode(){const nextMode=detail?'smsDetail':tab==='inbox'?'smsInbox':'smsCompose';if(nextMode!==visibleMode){visibleMode=nextMode;requestAnimationFrame(()=>enterSurface($(nextMode)))} $('smsTabs').hidden=!!detail;$('smsInbox').hidden=!!detail||tab!=='inbox';$('smsCompose').hidden=!!detail||tab!=='new';$('smsDetail').hidden=!detail;for(const el of $('smsTabs').children){const selected=el.dataset.smsTab===tab;el.classList.toggle('selected',selected);el.setAttribute('aria-selected',selected)} }
 function showBlocked(){const list=$('smsBlockedList');const fragment=document.createDocumentFragment();for(const sender of blocked){const row=document.createElement('div');row.className='sms-block-row';const text=document.createElement('b');text.dir='auto';text.textContent=sender;const btn=document.createElement('button');btn.textContent='رفع مسدودی';btn.disabled=busy;btn.onclick=()=>mutate({action:'unblock',recipient:sender});row.append(text,btn);fragment.append(row)}if(!blocked.length){const p=document.createElement('p');p.className='sms-empty';p.textContent='فهرست خالی است';fragment.append(p)}list.replaceChildren(fragment)}
 function renderList(messages){items=messages;const visible=messages.slice(0,PAGE_SIZE);const list=$('smsList'),old=new Map([...list.children].map(el=>[el.dataset.id,el]));let index=0;for(const m of visible){let row=old.get(m.id);old.delete(m.id);const signature=JSON.stringify([m.sender,m.body,smsDate(m.at)]);if(!row){row=document.createElement('button');row.className='sms-row';row.dataset.id=m.id;row.onclick=()=>open(m.id)}if(row.dataset.signature!==signature){row.dataset.signature=signature;const icon=document.createElement('img');icon.src='assets/tab-messages.png';icon.alt='';const sender=document.createElement('b');sender.dir='auto';sender.textContent=m.sender;const time=document.createElement('time');time.textContent=smsDate(m.at);time.dateTime=new Date(m.at).toISOString();const body=document.createElement('span');body.dir='auto';body.textContent=m.body;row.replaceChildren(icon,sender,time,body);if(!matchMedia('(prefers-reduced-motion: reduce)').matches)row.animate([{opacity:.3},{opacity:1}],{duration:260})}if(list.children[index]!==row)list.insertBefore(row,list.children[index]||null);index++}for(const row of old.values())row.remove();$('smsEmpty').hidden=messages.length>0;pagingState()}
 function pagingState(){const pages=Math.ceil(total/PAGE_SIZE);paging.hidden=pages<=1;$('smsMore').hidden=!next;$('smsPrevious').hidden=pageIndex===0;$('smsMore').disabled=refreshing||busy;$('smsPrevious').disabled=refreshing||busy;pageLabel.textContent=new Intl.NumberFormat('fa-IR').format(pageIndex+1)+'/'+new Intl.NumberFormat('fa-IR').format(pages);pageLabel.setAttribute('aria-label',`صفحه ${pageIndex+1} از ${pages}`)}

 async function refresh(target=pageIndex){if(refreshing||busy)return false;refreshing=true;pagingState();const rev=revision;try{
  let cursor=cursors[target]||'',all=[],r;
  // Transport pages remain20; a UI page combines enough batches for50 previews.
  for(let batch=0;batch<50;batch++){r=await request({action:'list',cursor});all.push(...(r.messages||[]));const following=r.next||'';if(all.length>=PAGE_SIZE||!following||following===cursor){cursor=following;break}cursor=following}
  let count=r.total;
  // Older agents do not return a total. Count remaining preview batches without
  // changing the current page; upgraded agents need no extra requests.
  if(!Number.isInteger(count)||count<0){
   count=target*PAGE_SIZE+all.length;let rest=cursor;const seen=new Set();
   while(rest&&!seen.has(rest)){seen.add(rest);const tail=await request({action:'list',cursor:rest});if(rev!==revision)return false;count+=(tail.messages||[]).length;rest=tail.next||''}
  }
  if(rev!==revision)return false;
  total=count;
  if(!all.length&&target>0){cursors=cursors.slice(0,target);refreshing=false;return await refresh(target-1)}
  next=all.length>PAGE_SIZE?all[PAGE_SIZE-1].id:cursor;const changed=target!==pageIndex;pageIndex=target;loaded=Date.now();renderList(all.slice(0,PAGE_SIZE));if(changed)$('smsInbox').scrollTop=0;
  if($('smsBlockedDialog').open){const blockResult=await request({action:'blocked'});if(rev===revision){blocked=blockResult.blocked||[];showBlocked()}}
  if(detail&&!all.some(m=>m.id===detail.id)){const d=await request({action:'get',messageId:detail.id});if(rev===revision){detail=d.message;mode()}}
  return true;
 }catch(e){if(e.message===errors.message_missing){detail=null;mode()}return false}finally{refreshing=false;pagingState()}}

 async function open(id){if(busy)return;const rev=revision;try{const r=await request({action:'get',messageId:id});if(rev!==revision)return;detail=r.message;$('smsSender').textContent=detail.sender;$('smsBody').textContent=detail.body;$('smsDate').textContent=smsDate(detail.at,true);notice('');mode()}catch(e){notice(e.message)}}
 function controls(){for(const id of ['smsSend','smsDelete','smsBlock'])$(id).disabled=busy;$('smsTo').disabled=busy;$('smsText').disabled=busy;showBlocked()}
 async function mutate(args){if(busy)return;busy=true;const mutationRevision=++revision;const previous={items:[...items],blocked:[...blocked],detail,to:$('smsTo').value,body:$('smsText').value};
 if(args.action==='send'){$('smsTo').value='';$('smsText').value=''}
 if(args.action==='delete'){renderList(items.filter(m=>m.id!==args.messageId));detail=null;mode()}
 if(args.action==='block'){blocked=[...new Set([...blocked,args.recipient])];detail=null;mode()}
 if(args.action==='unblock')blocked=blocked.filter(n=>n!==args.recipient);
 controls();try{const r=await request(args);blocked=r.blocked||blocked;showBlocked()}catch{blocked=previous.blocked;renderList(previous.items);if(revision===mutationRevision){detail=previous.detail;mode()}if(args.action==='send'){$('smsTo').value=previous.to;$('smsText').value=previous.body}}finally{busy=false;controls();await refresh()}}

 $('smsBack').onclick=()=>{revision++;detail=null;mode();notice('');refresh()};
 for(const el of $('smsTabs').children)el.onclick=()=>{revision++;tab=el.dataset.smsTab;detail=null;notice('');mode();refresh()};
 $('smsBlockedOpen').onclick=async()=>{showBlocked();openDialog($('smsBlockedDialog'));await refresh()};$('smsBlockedClose').onclick=()=>closeDialog($('smsBlockedDialog'));
 $('smsDelete').onclick=()=>detail&&mutate({action:'delete',messageId:detail.id});$('smsBlock').onclick=()=>detail&&mutate({action:'block',recipient:detail.sender});
 $('smsCompose').onsubmit=e=>{e.preventDefault();const to=digits($('smsTo').value).trim(),body=$('smsText').value;if(!/^\+?[0-9 ()-]{3,24}$/.test(to)||!body.trim()||[...body].length>500||new TextEncoder().encode(body).length>1400||/[\uD800-\uDFFF\u{10000}-\u{10FFFF}\0]/u.test(body)){notice(errors.invalid_sms);return}mutate({action:'send',recipient:to,body})};
 $('smsTo').oninput=()=>{$('smsTo').value=digits($('smsTo').value)};
 const paging=document.createElement('nav');paging.className='sms-paging';paging.setAttribute('aria-label','صفحه‌بندی پیام‌ها');paging.dir='ltr';$('smsMore').before(paging);const previous=document.createElement('button');previous.id='smsPrevious';previous.textContent='<';previous.setAttribute('aria-label','صفحه قبلی');const pageLabel=document.createElement('span');pageLabel.id='smsPageNumber';pageLabel.setAttribute('aria-live','polite');paging.append(previous,pageLabel,$('smsMore'));$('smsMore').textContent='>';$('smsMore').setAttribute('aria-label','صفحه بعدی');

 previous.onclick=async()=>{if(pageIndex>0&&!refreshing&&!busy&&!await refresh(pageIndex-1))showFeedback()};
 $('smsMore').onclick=async()=>{if(!next||refreshing||busy)return;cursors[pageIndex+1]=next;if(!await refresh(pageIndex+1))showFeedback()};
 pagingState();
 mode();return {refresh,leave(){revision++;if($('smsBlockedDialog').open)closeDialog($('smsBlockedDialog'))},clear(){pageIndex=0;cursors=[''];next='';items=[];total=0;pagingState();revision++;detail=null;blocked=[];loaded=0;$('smsList').replaceChildren();$('smsTo').value='';$('smsText').value='';mode()}};
}
