import {createAuthenticator} from './webauthn.js';
const $=id=>document.getElementById(id);
let authenticator,available=false,enrolled=false,pending=false,controller,generation=0;
function lock(){
 generation++;controller?.abort();pending=false;
 $('locked').hidden=false;$('unlocked').hidden=true;
 $('unlock').disabled=!available;
 $('unlock').textContent=available?(enrolled?'تأیید هویت و ورود':'فعال‌کردن ورود امن'):'تأیید هویت در دسترس نیست';
}
async function unlock(){
 if(pending||!available||document.hidden)return;
 const attempt=++generation;pending=true;controller=new AbortController();
 $('unlock').disabled=true;$('unlock').textContent='در انتظار تأیید شما…';$('hint').textContent='';
 try{
  await authenticator.authenticate(controller.signal);
  if(attempt!==generation||document.hidden)return;
  enrolled=true;$('locked').hidden=true;$('unlocked').hidden=false;
 }catch(error){
  if(attempt!==generation)return;
  $('hint').textContent=error.name==='NotAllowedError'||error.name==='AbortError'?'تأیید انجام نشد. برای تلاش دوباره، دکمهٔ ورود را بزنید.':'تأیید هویت انجام نشد. دوباره تلاش کنید.';
 }finally{
  if(attempt===generation){pending=false;$('unlock').disabled=false;$('unlock').textContent=enrolled?'تأیید هویت و ورود':'فعال‌کردن ورود امن'}
 }
}
$('unlock').onclick=unlock;$('lockAgain').onclick=lock;
// Native authentication sheets can hide the page; don't cancel their own request.
// A real page navigation always invalidates its result. No unlocked state is persisted.
document.addEventListener('visibilitychange',()=>{
 if(document.hidden){if(!pending)lock()}
 else if(!pending)lock();
});
window.addEventListener('pagehide',lock);
window.addEventListener('pageshow',()=>{if(!pending)lock()});
try{
 if(!isSecureContext||!window.PublicKeyCredential||!navigator.credentials)throw Error('unsupported');
 available=await PublicKeyCredential.isUserVerifyingPlatformAuthenticatorAvailable();
 if(!available)throw Error('unsupported');
 authenticator=createAuthenticator();enrolled=!!authenticator.read();lock();
 if(enrolled)await unlock();
 else {$('unlock').textContent='فعال‌کردن ورود امن';$('hint').textContent='فقط بار اول، ورود امن را روی گوشی خود فعال کنید.'}
}catch{
 available=false;lock();$('hint').textContent='برای ورود امن، این صفحه را با مرورگر به‌روز و قفل صفحهٔ فعال باز کنید.';
}
