import {reveal,enterSurface} from './motion.js';
import {showFeedback} from './feedback.js';
// Vehicle-scoped local preference; no phone number is sent to the gateway.
export function phoneDigits(value){return value.replace(/[۰-۹٠-٩]/g,c=>String(c.charCodeAt(0)-(c<='٩'?1632:1776))).replace(/[^0-9]/g,'')}
export function tboxNumber(value){
 let n=phoneDigits(value);if(n.startsWith('00'))n=n.slice(2);
 if(/^09\d{9}$/.test(n))return '+98'+n.slice(1);
 if(/^989\d{9}$/.test(n))return '+'+n;
 return '';
}
export function smsURL(number,body,ios=/iPhone|iPad|iPod/.test(navigator.userAgent)||(navigator.platform==='MacIntel'&&navigator.maxTouchPoints>1)){
 return `sms:${number}${ios?'&':'?'}body=${encodeURIComponent(body)}`;
}
export function setupOfflineSMS({read,save}){
 const root=document.createElement('section');root.id='offlineSMS';root.hidden=true;root.dir='rtl';
 root.innerHTML=`<div class="offline-sms-shade"></div><section class="offline-sms-sheet" role="dialog" aria-labelledby="offlineSMSTitle"><div class="offline-sms-heading"><h2 id="offlineSMSTitle"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3 22 21H2Z"/><path d="M12 9v5m0 3v.5"/></svg><span></span></h2><button type="button" class="offline-sms-close" aria-label="بستن">×</button></div><form novalidate><label for="tboxPhone">شماره تی‌باکس خودرو را وارد کنید</label><input id="tboxPhone" type="tel" inputmode="numeric" autocomplete="tel" dir="ltr" maxlength="14" placeholder="09xxxxxxxxx"><div class="offline-sms-actions"><button type="submit">ثبت</button><button type="button" class="offline-sms-cancel">بیخیال</button></div></form><div class="offline-sms-content"><p>ارتباط با خودرو برقرار نشد. ممکن است خودرو خواب باشد.</p><div class="offline-sms-actions"><a data-sms="wake">ارسال SMS بیدار باش</a><a data-sms="location">دریافت لوکیشن</a></div><button type="button" class="offline-sms-edit">تغییر شماره تی‌باکس</button></div></section>`;
 document.body.append(root);
 const sheet=root.querySelector('.offline-sms-sheet'),form=root.querySelector('form'),input=root.querySelector('input'),content=root.querySelector('.offline-sms-content'),cancel=root.querySelector('.offline-sms-cancel'),title=root.querySelector('h2 span'),warning=root.querySelector('h2 svg');
 let vehicle='',number='',loaded=false,dismissed=false,offline=false,eligible=false,revision=0,returnFocus;
 const nav=document.querySelector('.bottom-tabs');
 const fit=()=>{
  if(root.hidden)return;
  const bottom=root.getBoundingClientRect().bottom,viewport=window.visualViewport;
  const navRect=nav?.getBoundingClientRect();
  const dock=navRect?.height?Math.max(0,bottom-navRect.top):96;
  const keyboard=viewport?Math.max(0,bottom-viewport.height-viewport.offsetTop):0;
  root.style.setProperty('--sms-bottom',`${Math.max(dock,keyboard)}px`);
 };
 if(nav)new ResizeObserver(fit).observe(nav);
 window.addEventListener('resize',fit);
 window.visualViewport?.addEventListener('resize',fit);
 window.visualViewport?.addEventListener('scroll',fit);
 const visibility=visible=>reveal(root,visible,{panel:sheet,shade:root.querySelector('.offline-sms-shade'),slide:true});
 function close(){visibility(false);dismissed=true;if(returnFocus?.isConnected)returnFocus.focus({preventScroll:true})}
 let resizeAnimation;
 function show(edit=false){const opening=root.hidden||root.inert;const previousHeight=!root.hidden?getComputedStyle(sheet).height:null;resizeAnimation?.cancel();if(root.hidden||root.inert)returnFocus=document.activeElement;warning.toggleAttribute('hidden',edit);title.textContent=edit?'شماره تی‌باکس':'ارتباط با خودرو';form.hidden=!edit;content.hidden=edit;cancel.hidden=!number;input.value=number?('0'+number.slice(3)):'';
 if(!edit){root.querySelector('[data-sms=wake]').href=smsURL(number,'وویا بیدار شو');root.querySelector('[data-sms=location]').href=smsURL(number,'لوکیشن')}
 visibility(true);fit();requestAnimationFrame(fit);if(!opening)enterSurface(edit?form:content);if(previousHeight&&!matchMedia('(prefers-reduced-motion: reduce)').matches){const height=getComputedStyle(sheet).height;if(height!==previousHeight)resizeAnimation=sheet.animate([{height:previousHeight},{height}],{duration:220,easing:'cubic-bezier(.2,.8,.2,1)'})}
 }
 // Only the first automatic opening waits for page assets/fonts and the initial layout.
 // Later tab-triggered openings retain the immediate animated behavior.
 let firstOpenReady=false,firstOpenPending=false;
 const surfaceImage=new Image();surfaceImage.src=new URL('./assets/launcher-card-dark.webp',import.meta.url).href;
 const pageReady=Promise.all([
  surfaceImage.decode().catch(()=>{}),
  document.readyState==='complete'?Promise.resolve():new Promise(resolve=>window.addEventListener('load',resolve,{once:true})),
  document.fonts.ready
 ]);
 function showIfNeeded(){
  if(!loaded||!eligible||!offline||dismissed||(!root.hidden&&!root.inert))return;
  if(!firstOpenReady){
   if(firstOpenPending)return;
   firstOpenPending=true;
   pageReady.then(()=>setTimeout(()=>requestAnimationFrame(()=>requestAnimationFrame(()=>{
    firstOpenReady=true;firstOpenPending=false;
    // A reply, page exit or vehicle change during the delay must not open a stale drawer.
    showIfNeeded();
   })),500));
   return;
  }
  show(!number);
 }
 function update({active,vehicle:id,online}){
  eligible=active;offline=!online;
  if(id!==vehicle){vehicle=id;number='';loaded=false;dismissed=false;visibility(false);const rev=++revision;if(id)read('tbox-phone:'+id).then(v=>{if(rev===revision){number=tboxNumber(v||'');loaded=true;showIfNeeded()}}).catch(()=>{if(rev===revision){loaded=true;showIfNeeded()}});}
  if(!active||online){if(!root.hidden){visibility(false);if(sheet.contains(document.activeElement))document.activeElement.blur()}if(online){dismissed=false;}return}
  showIfNeeded();
 }
 root.querySelector('.offline-sms-close').onclick=close;root.querySelector('.offline-sms-shade').onclick=close;
 root.addEventListener('keydown',e=>{if(e.key==='Escape'){e.preventDefault();close()}});
 root.querySelector('.offline-sms-edit').onclick=()=>show(true);cancel.onclick=()=>show(false);
 input.oninput=()=>{input.value=phoneDigits(input.value)};
 form.onsubmit=async e=>{e.preventDefault();const value=tboxNumber(input.value);if(!value){showFeedback();input.setAttribute('aria-invalid','true');return}const rev=revision;const submit=form.querySelector('[type=submit]');submit.disabled=true;try{await save('tbox-phone:'+vehicle,value);if(rev!==revision)return;number=value;input.removeAttribute('aria-invalid');if(eligible&&offline&&!root.hidden)show(false)}catch{showFeedback()}finally{submit.disabled=false}};
 return {update,tabChanged(){dismissed=false;showIfNeeded()}};
}
