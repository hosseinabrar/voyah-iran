// Both channels share one installed app and its IndexedDB identity.
(()=>{
 const key='vi.channel',beta=location.pathname.startsWith('/beta/');
 const recover=new URLSearchParams(location.search).get('stable')==='1';
 try{
  if(recover)localStorage.removeItem(key);
  if(beta!==(localStorage.getItem(key)==='beta')){
   location.replace(beta?'/':'/beta/');return;
  }
 }catch{return}
 let taps=0,last=0;
 document.addEventListener('click',event=>{
  if(!event.target.closest('[data-page="vehicle"]')){taps=0;return}
  const now=performance.now();
  if(now-last>1500)taps=0;
  last=now;
  if(++taps===1)return;
  event.preventDefault();event.stopImmediatePropagation();
  if(taps!==10)return;
  taps=0;
  if(!confirm(beta?'به نسخهٔ عمومی برگردید؟':'نسخهٔ آزمایشی را باز کنید؟'))return;
  if(beta)localStorage.removeItem(key);else localStorage.setItem(key,'beta');
  location.replace(beta?'/':'/beta/');
 },true);
})();
