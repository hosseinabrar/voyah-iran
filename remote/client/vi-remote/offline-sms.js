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
 root.innerHTML=`<div class="offline-sms-shade"></div><section class="offline-sms-sheet" role="dialog" aria-labelledby="offlineSMSTitle"><div class="offline-sms-heading"><h2 id="offlineSMSTitle"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3 22 21H2Z"/><path d="M12 9v5m0 3v.5"/></svg><span></span></h2><button type="button" class="offline-sms-close" aria-label="بستن">×</button></div><form novalidate><label for="tboxPhone">شماره تی‌باکس خودرو را وارد کنید</label><input id="tboxPhone" type="tel" inputmode="numeric" autocomplete="tel" dir="ltr" maxlength="14" placeholder="09xxxxxxxxx"><p class="offline-sms-error" role="alert" hidden></p><div class="offline-sms-actions"><button type="submit">ثبت</button><button type="button" class="offline-sms-cancel">بیخیال</button></div></form><div class="offline-sms-content"><p>ارتباط با خودرو برقرار نشد. ممکن است خودرو خواب باشد.</p><div class="offline-sms-actions"><a data-sms="wake">ارسال SMS بیدار باش</a><a data-sms="location">دریافت لوکیشن</a></div><button type="button" class="offline-sms-edit">تغییر شماره تی‌باکس</button></div></section>`;
 document.body.append(root);
 const sheet=root.querySelector('.offline-sms-sheet'),form=root.querySelector('form'),input=root.querySelector('input'),error=root.querySelector('[role=alert]'),content=root.querySelector('.offline-sms-content'),cancel=root.querySelector('.offline-sms-cancel'),title=root.querySelector('h2 span'),warning=root.querySelector('h2 svg');
 let vehicle='',number='',loaded=false,dismissed=false,offline=false,eligible=false,started=performance.now(),revision=0,returnFocus;
 const nav=document.querySelector('.bottom-tabs');
 const fit=()=>{const visible=window.visualViewport;const keyboard=visible?Math.max(0,innerHeight-visible.height-visible.offsetTop):0;root.style.setProperty('--sms-bottom',`${Math.max(nav?.getBoundingClientRect().height||96,keyboard)}px`)};
 new ResizeObserver(fit).observe(nav);window.visualViewport?.addEventListener('resize',fit);fit();
 function close(){root.hidden=true;dismissed=true;if(returnFocus?.isConnected)returnFocus.focus({preventScroll:true})}
 function show(edit=false){if(root.hidden)returnFocus=document.activeElement;warning.toggleAttribute('hidden',edit);title.textContent=edit?'شماره تی‌باکس':'ارتباط با خودرو';form.hidden=!edit;content.hidden=edit;cancel.hidden=!number;error.hidden=true;input.value=number?('0'+number.slice(3)):'';
 if(!edit){root.querySelector('[data-sms=wake]').href=smsURL(number,'وویا بیدار شو');root.querySelector('[data-sms=location]').href=smsURL(number,'لوکیشن')}
 root.hidden=false;fit();
 }
 function update({active,vehicle:id,online}){
  eligible=active;offline=!online;
  if(id!==vehicle){vehicle=id;number='';loaded=false;dismissed=false;started=performance.now();root.hidden=true;const rev=++revision;if(id)read('tbox-phone:'+id).then(v=>{if(rev===revision){number=tboxNumber(v||'');loaded=true}}).catch(()=>{if(rev===revision)loaded=true});}
  if(!active||online){if(!root.hidden){root.hidden=true;if(sheet.contains(document.activeElement))document.activeElement.blur()}if(online){dismissed=false;}return}
  if(loaded&&!dismissed&&root.hidden&&performance.now()-started>=10000)show(!number);
 }
 root.querySelector('.offline-sms-close').onclick=close;root.querySelector('.offline-sms-shade').onclick=close;
 root.addEventListener('keydown',e=>{if(e.key==='Escape'){e.preventDefault();close()}});
 root.querySelector('.offline-sms-edit').onclick=()=>show(true);cancel.onclick=()=>show(false);
 input.oninput=()=>{input.value=phoneDigits(input.value);error.hidden=true};
 form.onsubmit=async e=>{e.preventDefault();const value=tboxNumber(input.value);if(!value){error.textContent='شماره موبایل معتبر وارد کنید.';error.hidden=false;input.setAttribute('aria-invalid','true');return}const rev=revision;const submit=form.querySelector('[type=submit]');submit.disabled=true;try{await save('tbox-phone:'+vehicle,value);if(rev!==revision)return;number=value;input.removeAttribute('aria-invalid');if(eligible&&offline&&!root.hidden)show(false)}catch{error.textContent='شماره ذخیره نشد. دوباره تلاش کنید.';error.hidden=false}finally{submit.disabled=false}};
 return {update,tabChanged(){dismissed=false;if(loaded&&eligible&&offline&&performance.now()-started>=10000)show(!number)}};
}
