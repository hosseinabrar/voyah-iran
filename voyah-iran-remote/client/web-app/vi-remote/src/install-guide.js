// Browser-specific instructions and official artwork provenance: tools/artwork/install-icon-sources.json.
const asset=name=>`assets/install/${name}.png`;
export function installProfile(nav=navigator){
 const ua=nav.userAgent,ios=/iPhone|iPad|iPod/.test(ua)||(nav.platform==='MacIntel'&&nav.maxTouchPoints>1);
 const android=/Android/.test(ua);
 const chrome=/CriOS|Chrome\//.test(ua)&&!/Edg|OPR|SamsungBrowser/.test(ua);
 const safari=ios&&!/CriOS|FxiOS|EdgiOS|OPiOS/.test(ua)&&/Safari/.test(ua);
 const name=safari?'Safari':chrome?'Chrome':/SamsungBrowser/.test(ua)?'Samsung Internet':/Firefox|FxiOS/.test(ua)?'Firefox':/Edg/.test(ua)?'Edge':'مرورگر';
 const iosVersion=Number((ua.match(/(?:CPU (?:iPhone )?OS|Version) (\d+)/)||ua.match(/Version\/(\d+)/)||[])[1]||0);
 return {ios,android,chrome,safari,name,iosVersion};
}
export function installSteps(p){
 const homeSteps=[
  ['در فهرست، افزودن به صفحه اصلی را بزنید.','Add to Home Screen',['add']],
  [p.iosVersion>=26?'گزینهٔ Open as Web App را روشن کنید؛ سپس افزودن را بزنید.':'افزودن را بزنید؛ سپس برنامه را از آیکونش باز کنید.','Add',['app']]
 ];
 if(p.safari)return [
  ['منوی صفحه کنار نوار آدرس را باز کنید.','Page Menu',['safari-page-menu']],
  ['اشتراک‌گذاری را انتخاب کنید.','Share',['share']],
  ...homeSteps
 ];
 if(p.ios&&(p.chrome||p.name==='Firefox'))return [
  ['اشتراک‌گذاری کنار نوار آدرس را بزنید.','Share',['share']],
  ...homeSteps
 ];
 if(p.android&&p.chrome)return [
  ['منوی سه‌نقطه کنار نوار آدرس را باز کنید.','More',['menu']],
  ['نصب و ایجاد میان‌بر را انتخاب کنید؛ سپس نصب را بزنید.','Install and create shortcut → Install',['install']],
  ['نصب را در پنجرهٔ بازشده تأیید کنید.','Install',['app']]
 ];
 if(p.android&&p.name==='Firefox')return [
  ['منوی سه‌نقطه را باز کنید.','Menu',[]],
  ['گزینهٔ نصب را انتخاب کنید.','Install',[]],
  ['افزودن خودکار را بزنید.','Add automatically',['app']]
 ];
 if(p.android&&p.name==='Samsung Internet')return [
  ['منوی سه‌خط پایین مرورگر را باز کنید.','Menu',[]],
  ['افزودن صفحه به را انتخاب کنید.','Add page to',[]],
  ['صفحه اصلی را انتخاب و افزودن را تأیید کنید.','Home screen → Add',['app']]
 ];
 // Do not claim unverified browser menus are identical to Chrome or Safari.
 return [[`این نشانی را در ${p.ios?'Safari':'Chrome'} روی گوشی باز کنید.`,location.origin+location.pathname,[p.ios?'safari':'chrome']],['مراحل نصب همان مرورگر نمایش داده می‌شود.','',[]],['پس از نصب، برنامه را از صفحه اصلی باز کنید.','',['app']]];
}
export function setupInstallGuide(root){
 const p=installProfile();root.dataset.browser=p.safari?'safari':p.chrome?'chrome':'other';
 root.querySelector('.install-browser-name').textContent=p.name;
 const browserIcon=root.querySelector('.install-browser img');
 browserIcon.hidden=!p.safari&&!p.chrome;
 if(!browserIcon.hidden)browserIcon.src=asset(p.safari?'safari':'chrome');
 const list=root.querySelector('#steps');list.replaceChildren();
 installSteps(p).forEach(([text,hint,icons],i)=>{
  const li=document.createElement('li');li.className='install-step';
  const n=document.createElement('span');n.className='install-step-number';
  n.textContent=new Intl.NumberFormat('fa-IR').format(i+1);n.setAttribute('aria-hidden','true');
  const copy=document.createElement('div');copy.className='install-step-copy';
  const strong=document.createElement('strong');strong.textContent=text;copy.append(strong);
  if(hint){const sub=document.createElement('span');sub.className='install-step-hint';
   sub.dir='ltr';sub.textContent=hint;copy.append(sub);}
  const artwork=document.createElement('div');artwork.className='install-step-symbols';
  for(const icon of icons){
   const image=document.createElement('img');image.src=asset(icon);image.alt='';
   image.className='install-step-icon';artwork.append(image);
  }
  li.append(n,copy,artwork);list.append(li);
 });
 let promptEvent;
 const button=root.querySelector('#installButton');
 window.addEventListener('beforeinstallprompt',e=>{e.preventDefault();promptEvent=e;button.hidden=false;});
 button.onclick=async()=>{if(!promptEvent)return;await promptEvent.prompt();
  await promptEvent.userChoice;promptEvent=null;button.hidden=true;};
 window.addEventListener('appinstalled',()=>{promptEvent=null;button.hidden=true;});
}
