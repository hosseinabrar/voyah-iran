import {createAuthenticator} from './entry-authenticator.js';
import {entryUnlocked,setEntryUnlocked} from './entry-state.js';

const $=id=>document.getElementById(id);
const setting=$('entrySetting'),button=$('entryUnlock'),root=$('appRoot');
let auth,enabled=false,pending,app,confirmed=false;
const supported=window.isSecureContext && window.PublicKeyCredential && navigator.credentials;
function render(){
 setting.setAttribute('aria-checked',String(enabled));
 setting.disabled=!!pending;
 button.disabled=!!pending;
 button.textContent=pending?'در انتظار تأیید شما…':'تأیید هویت و ورود';
}
function lock(){
 confirmed=false;
 setEntryUnlocked(false);
 root.hidden=root.inert=true;
 $('entryLock').hidden=false;
 document.querySelectorAll('dialog[open]').forEach(d=>d.close());
 window.dispatchEvent(new Event('vi-entry-locked'));
 render();
}
async function enter(){
 if(enabled&&(!confirmed||document.hidden))return;
 setEntryUnlocked(true);
 const resume=!!app;
 app??=import('./app.js');
 await app;
 if(!entryUnlocked())return;
 root.hidden=root.inert=false;
 $('entryLock').hidden=true;
 if(resume)window.dispatchEvent(new Event('vi-entry-unlocked'));
}
async function request(action){
 if(pending||document.hidden)return;
 const login=action==='login',controller=new AbortController();
 pending=controller;
 $('entryHint').textContent='';
 $('entryNotice').hidden=true;
 render();
 try{
  if(!supported||!auth)throw Error('unsupported');
  await auth.authenticate(controller.signal,action);
  if(controller.signal.aborted)return;
  enabled=action!=='disable';
  confirmed=true;
 }catch(error){
  if(controller.signal.aborted)return;
  const message=error.message==='unsupported'?'ورود با پس‌کی در این دستگاه در دسترس نیست.':'تأیید انجام نشد. دوباره تلاش کنید.';
  if(login)$('entryHint').textContent=message;
  else{$('entryNotice').textContent=message;$('entryNotice').hidden=false}
 }finally{
  if(pending===controller){pending=null;render()}
 }
 if(document.hidden&&enabled){if(entryUnlocked())lock();return}
 if(!entryUnlocked()&&(confirmed||!enabled))await enter();
}
setting.onclick=()=>request(enabled?'disable':'enable');
button.onclick=()=>request('login');
function resume(){
 if(document.hidden||pending||entryUnlocked())return;
 if(!enabled||confirmed)void enter();
 else void request('login');
}
document.addEventListener('visibilitychange',()=>{
 if(!document.hidden)resume();
 else if(enabled&&entryUnlocked())lock();
});
window.addEventListener('pagehide',()=>{
 pending?.abort();pending=null;
 if(enabled)lock();
 else render();
});
window.addEventListener('pageshow',e=>{if(e.persisted)resume()});
window.addEventListener('storage',e=>{
 if(e.key===null||(e.key==='vi-entry-opt-in-v2'&&(!e.oldValue||!e.newValue)))location.reload();
});
try{
 auth=createAuthenticator();
 enabled=!!auth.read();
}catch{
 enabled=true;
 $('entryHint').textContent='اطلاعات ورود در دسترس نیست.';
}
render();
if(enabled){lock();resume()}
else await enter();
