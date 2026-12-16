import {showBlockedMessage} from './command-blocked.js';
import {openDialog,closeDialog} from './motion.js';
import {loadMap} from './map-loader.js';
import {neshanMapKey} from './map-config.js';
import {destination,point} from './destination.js';

const $=id=>document.getElementById(id);
const hint='مقصد را روی نقشه انتخاب کنید.';
export function setupRoute(send,online){
 const panel=$('routePanel'),link=$('routeLink'),search=$('routeSearch'),results=$('routeResults'),button=$('routeSend');
 let map,selected,revision=0,timer,busy=false,session=0;
 function status(text){$('routeStatus').textContent=text}
 function refresh(){
  button.disabled=busy||!selected||!map;
  $('routePin').hidden=!selected;
  link.disabled=search.disabled=busy;
  $('routeMap').inert=busy;
 }
 function reset(){
  clearTimeout(timer);revision++;results.hidden=true;results.replaceChildren();selected=null;refresh();
 }
 function choose(pos,title){
  reset();selected=pos;
  map?.setView([pos.lat,pos.lon],16,{animate:false});
  status(title||'مقصد انتخاب شد.');refresh();
 }
 async function api(body){
  const c=new AbortController(),timeout=setTimeout(()=>c.abort(),8000);
  try{
   const r=await fetch('/v2/push/map',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body),signal:c.signal});
   if(!r.ok)throw Error('map');
   return await r.json();
  }finally{clearTimeout(timeout)}
 }
 $('routeClose').onclick=()=>closeDialog(panel);
 panel.addEventListener('close',()=>{session++;busy=false;reset();map?.remove();map=null;link.value=search.value=''});
 $('openRoute').onclick=async()=>{
  if(!online())return showBlockedMessage('ارتباط با خودرو برقرار نیست.');
  const ticket=++session;openDialog(panel);status('در حال دریافت نقشه…');refresh();
  try{
   await loadMap();if(session!==ticket)return;
   map=new L.Map('routeMap',{key:neshanMapKey,maptype:'dreamy',center:[35.7,51.4],zoom:11,zoomControl:false,zoomAnimation:false});
   map.on('zoomend',()=>{if(selected&&!busy)map.panTo([selected.lat,selected.lon],{animate:false})});
   map.on('click',e=>{if(!busy){link.value=search.value='';choose(point(e.latlng.lat,e.latlng.lng))}});
   map.on('dragstart',()=>{if(!busy){reset();link.value=search.value='';$('routePin').hidden=false;status(hint)}});
   map.on('dragend',()=>{if(!busy){const c=map.getCenter();selected=point(c.lat,c.lng);refresh();status('مقصد انتخاب شد.')}});
   map.invalidateSize();
   if(selected)choose(selected);else if(!link.value&&!search.value)status(hint);
   refresh();
  }catch{status('نقشه بارگیری نشد. دوباره تلاش کنید.')}
 };
 link.oninput=()=>{
  search.value='';reset();const rev=revision;
  if(!link.value.trim()){status(hint);return}
  status('در حال یافتن مقصد…');
  timer=setTimeout(async()=>{
   try{
    let {pos,link:url}=destination(link.value);
    if(!pos&&url){
     const result=await api({link:url});
     pos=destination(result.url).pos||destination(result.point).pos;
    }
    if(rev!==revision)return;
    if(pos)choose(pos);else status('موقعیت در لینک پیدا نشد. مقصد را روی نقشه انتخاب کنید.');
   }catch{if(rev===revision)status('لینک باز نشد. مقصد را روی نقشه انتخاب کنید.')}
  },280);
 };
 function lookup(delay){
  if(busy)return;
  link.value='';reset();const rev=revision,term=search.value.trim();
  if(term.length<2){status(hint);return}
  status('در حال جست‌وجو…');
  timer=setTimeout(async()=>{
   const center=map?.getCenter();
   try{
    const rows=await api({term,lat:center?.lat??35.7,lon:center?.lng??51.4});
    if(rev!==revision)return;
    for(const v of rows){
     const pos=point(v.lat,v.lon);if(!pos)continue;
     const b=document.createElement('button'),sub=document.createElement('small');
     b.textContent=v.title;sub.textContent=v.address;b.append(sub);
     b.onclick=()=>{search.value=v.title;choose(pos,v.title)};
     results.append(b);
    }
    results.hidden=!results.childElementCount;
    status(results.hidden?'مکانی پیدا نشد.':'مقصد را انتخاب کنید.');
   }catch{if(rev===revision)status('جست‌وجو در دسترس نیست. مقصد را روی نقشه انتخاب کنید.')}
  },delay);
 }
 search.oninput=()=>lookup(550);
 $('routeForm').onsubmit=e=>{e.preventDefault();lookup(0)};
 button.onclick=async()=>{
  if(!selected||busy||!map)return;
  const ticket=session;
  busy=true;refresh();status('در حال ارسال مقصد…');
  try{
   const r=await send({kind:'navigation',action:'send',parameters:{latitude:selected.lat,longitude:selected.lon}});
   if(ticket!==session)return;
   if(r.status==='busy')return status('ارسال مقصد قبلی هنوز تمام نشده است.');
   if(r.status==='unsupported')return status('برای مسیریابی، تی‌باکس و وویا ایران را به‌روز کنید.');
   if(r.status!=='ok'||!r.control?.job)throw Error();
   const end=Date.now()+32000;
   while(Date.now()<end){
    await new Promise(resolve=>setTimeout(resolve,1400));
    if(ticket!==session)return;
    const reply=await send({kind:'navigation',action:'result',job:r.control.job});
    if(ticket!==session)return;
    const state=reply.control?.state;
    if(state==='accepted')return status('خودرو مقصد را دریافت کرد.');
    if(state==='no_map')return status('مسیریاب پیش‌فرض را در وویا ایران انتخاب کنید.');
    if(state==='failed')return status('مسیریاب خودرو باز نشد.');
    if(!['pending','claimed'].includes(state))break;
   }
   status('دریافت مقصد در خودرو تأیید نشد.');
  }catch{if(ticket===session)status('ارتباط با خودرو را بررسی کنید.')}
  finally{if(ticket===session){busy=false;refresh()}}
 };
}
