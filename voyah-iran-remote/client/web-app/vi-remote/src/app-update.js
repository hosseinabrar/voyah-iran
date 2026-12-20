import {openDialog,closeDialog} from './motion.js';

// An installed waiting worker has finished the complete, hash-verified precache.
// Never interrupt an active session by forcing activation or reloading the page.
export function watchAppUpdate(registration){
 const announced=new WeakSet(),watched=new WeakSet();
 let dialog;
 function present(){
  const worker=registration.waiting;
  if(!worker||worker.state!=='installed'||!registration.active||announced.has(worker)||document.hidden||document.querySelector('dialog[open]'))return;
  if(!dialog){
   dialog=document.createElement('dialog');dialog.id='appUpdateDialog';dialog.className='shortcut-dialog';dialog.dir='rtl';
   dialog.setAttribute('aria-labelledby','appUpdateTitle');dialog.setAttribute('aria-describedby','appUpdateMessage');
   dialog.innerHTML='<h2 id="appUpdateTitle">بروزرسانی دریافت شد</h2><p id="appUpdateMessage">نسخهٔ جدید آماده است. برای استفاده، برنامه را کامل ببندید و دوباره باز کنید.</p><button type="button">متوجه شدم</button>';
   dialog.querySelector('button').onclick=()=>closeDialog(dialog);
   document.body.append(dialog);
  }
  announced.add(worker);openDialog(dialog);
 }
 function observe(){
  const worker=registration.installing;
  if(worker&&!watched.has(worker)){watched.add(worker);worker.addEventListener('statechange',()=>setTimeout(present,0))}
  present();
 }
 registration.addEventListener('updatefound',observe);
 document.addEventListener('visibilitychange',present);
 new MutationObserver(present).observe(document.body,{subtree:true,attributes:true,attributeFilter:['open']});
 observe();
}
export function setupAppUpdate(){
 if(!('serviceWorker' in navigator))return;
 navigator.serviceWorker.register('sw.js',{updateViaCache:'none'}).then(registration=>{
  watchAppUpdate(registration);
  // Check on returning to the app, with throttling; failed offline checks are silent.
  let checkedAt=Date.now();
  document.addEventListener('visibilitychange',()=>{
   if(!document.hidden&&Date.now()-checkedAt>60000){checkedAt=Date.now();registration.update().catch(()=>{})}
  });
 }).catch(()=>{});
}
