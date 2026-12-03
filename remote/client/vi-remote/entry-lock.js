import {createAuthenticator} from './entry-authenticator.js';
import {setEntryUnlocked} from './entry-state.js';
const $=id=>document.getElementById(id);
let unlocked=false,available=false,enrolled=false,pending=false,controller,generation=0,loaded=false;

function lock(){
 unlocked=false;setEntryUnlocked(false);generation++;controller?.abort();pending=false;
 $('appRoot').hidden=true;$('appRoot').inert=true;$('entryLock').hidden=false;
 document.querySelectorAll('dialog[open]').forEach(d=>d.close());
 window.dispatchEvent(new Event('vi-entry-locked'));label();
}
function label(){ $('entryUnlock').disabled=!available;$('entryUnlock').textContent=available?(enrolled?'تأیید هویت و ورود':'فعال‌کردن ورود امن'):'تأیید هویت در دسترس نیست' }
let authenticator;
async function unlock(){
 if(pending||!available||document.hidden)return;
 const attempt=++generation;pending=true;controller=new AbortController();
 $('entryUnlock').disabled=true;$('entryUnlock').textContent='در انتظار تأیید شما…';$('entryHint').textContent='';
 try{
  await authenticator.authenticate(controller.signal);
  if(attempt!==generation||document.hidden)return;
  enrolled=true;unlocked=true;setEntryUnlocked(true);
  if(!loaded){await import('./app.js');loaded=true}
  if(attempt!==generation||document.hidden){unlocked=false;setEntryUnlocked(false);return}
  $('appRoot').hidden=false;$('appRoot').inert=false;$('entryLock').hidden=true;
  window.dispatchEvent(new Event('vi-entry-unlocked'));
 }catch(error){
  if(attempt!==generation)return;
  unlocked=false;setEntryUnlocked(false);$('entryHint').textContent='تأیید انجام نشد. برای تلاش دوباره، دکمهٔ ورود را بزنید.';
 }finally{if(attempt===generation){pending=false;label()}}
}
$('entryUnlock').onclick=unlock;
// Native authenticator prompts can themselves hide the page. A navigation always invalidates them.
document.addEventListener('visibilitychange',()=>{if(document.hidden){if(!pending)lock()}else if(!pending){lock();if(enrolled)void unlock()}});
window.addEventListener('pagehide',lock);
window.addEventListener('pageshow',e=>{if(e.persisted&&!pending){lock();if(enrolled)void unlock()}});
const standalone=matchMedia('(display-mode: standalone)').matches||navigator.standalone===true;
if(!standalone){$('entryLock').hidden=true;$('appRoot').hidden=false;$('appRoot').inert=false;await import('./app.js')}
else {
 try{
  if(!isSecureContext||!window.PublicKeyCredential||!navigator.credentials)throw Error('unsupported');
  available=await PublicKeyCredential.isUserVerifyingPlatformAuthenticatorAvailable();if(!available)throw Error('unsupported');
  authenticator=createAuthenticator();enrolled=!!authenticator.read();label();
  if(enrolled)void unlock();else $('entryHint').textContent='فقط بار اول، ورود امن را روی گوشی خود فعال کنید.';
 }catch{available=false;label();$('entryHint').textContent='قفل صفحهٔ گوشی را فعال کنید و از مرورگر به‌روز استفاده کنید.'}
}
