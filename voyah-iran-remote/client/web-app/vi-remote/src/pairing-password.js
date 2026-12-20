import {openDialog,closeDialog} from './motion.js';
import {showFeedback} from './feedback.js';
import {entryUnlocked} from './entry-state.js';
// The password exists only in this form/request, never in IndexedDB or the QR.
export function authorizePairing(qr,phonePublic){
 return new Promise((resolve,reject)=>{
  const dialog=document.getElementById('pairPassword'),form=document.getElementById('pairPasswordForm'),input=document.getElementById('vehiclePassword'),submit=document.getElementById('pairPasswordSubmit'),cancel=document.getElementById('pairPasswordCancel');
  input.value='';submit.disabled=false;let settled=false,busy=false,controller;
  const end=(value,error)=>{if(settled)return;settled=true;clearInterval(timer);controller?.abort();input.value='';form.onsubmit=null;cancel.onclick=null;dialog.oncancel=null;document.removeEventListener('visibilitychange',hidden);closeDialog(dialog);error?reject(error):resolve(value)};
  const cancelled=()=>end(null,Object.assign(new Error('Pairing cancelled'),{cancelled:true}));
  const hidden=()=>{if(document.hidden)cancelled()};
  const tick=()=>{const left=Math.max(0,Math.ceil(qr.expires-Date.now()/1000));document.getElementById('pairPasswordTime').textContent=`${left.toLocaleString('fa-IR')} ثانیه`;if(!left)end(null,new Error('Pairing expired'))};
  const timer=setInterval(tick,250);cancel.onclick=cancelled;dialog.oncancel=e=>{e.preventDefault();cancelled()};document.addEventListener('visibilitychange',hidden);
  form.onsubmit=async e=>{
   e.preventDefault();if(busy||settled||!entryUnlocked())return;
   if(qr.expires*1000<=Date.now()){end(null,new Error('Pairing expired'));return}
   busy=true;submit.disabled=true;controller=new AbortController();const timeout=setTimeout(()=>controller.abort(),8000);
   try{
    const password=input.value;input.value='';
    const response=await fetch('/v2/pairing/authorize',{method:'POST',headers:{'Content-Type':'application/json'},cache:'no-store',credentials:'omit',signal:controller.signal,body:JSON.stringify({vin:qr.vin,vehicle:qr.vehicle,invitation:qr.invitation,phonePublic,password})});
    if(!response.ok)throw Error('Pairing authorization denied');
    const result=await response.json();if(typeof result.grant!=='string'||result.grant.length>6000)throw Error('Invalid authorization');
    if(!entryUnlocked()||qr.expires*1000<=Date.now())throw Error('Pairing expired');
    end(result.grant);
   }catch{if(!settled){showFeedback();input.focus()}}
   finally{clearTimeout(timeout);busy=false;if(!settled)submit.disabled=false}
  };
  openDialog(dialog);tick();input.focus();
 });
}
