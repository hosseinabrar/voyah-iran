import {numberWheel} from './number-wheel.js';
import {openDialog,closeDialog} from './motion.js';
import {loadMap} from './map-loader.js';
import {neshanMapKey} from './map-config.js';

const el=id=>document.getElementById(id);
export function setupReminder(save,vehicle){
 const toggle=el('reminder'),sms=el('reminderSMS'),level=el('reminderLevel'),clock=el('reminderTime');
 const dialog=el('placesPanel'),list=el('placeList'),editor=el('placeEditor'),name=el('placeName');
 const lat=el('pointLat'),lon=el('pointLon'),hint=el('mapHint');
 let places=[],dirty=false,index=-1,map,ring,pin,seq=0;
 const timer=el('reminderTimerDialog');
 const hours=numberWheel(el('reminderHourWheel'),{min:0,max:23,pad:true});
 const minutes=numberWheel(el('reminderMinuteWheel'),{min:0,max:59,pad:true});
 function setTime(value){
  clock.value=value;
  clock.querySelector('b').textContent=value;
 }
 clock.onclick=()=>{
  const [h,m]=clock.value.split(':').map(Number);
  openDialog(timer);hours.set(h);minutes.set(m);hours.focus();
 };
 el('reminderTimerDismiss').onclick=()=>closeDialog(timer);
 el('reminderTimerConfirm').onclick=()=>{
  const value=[hours.value,minutes.value].map(n=>String(n).padStart(2,'0')).join(':');
  if(value!==clock.value){setTime(value);changed()}
  closeDialog(timer);
 };
 function draw(){
  el('reminderSettings').hidden=!toggle.checked;
  el('reminderPercent').textContent=level.value+'%';
  el('placeCount').textContent=places.length?places.length+' مکان':'انتخاب مکان';
  const notice=el('reminderNotice');
  notice.textContent=toggle.checked&&!places.length?'برای فعال‌شدن یادآور، یک مکان انتخاب کنید.':failed?'تغییرات یادآور ذخیره نشد. اتصال را بررسی کنید.':'';
  notice.hidden=!notice.textContent;
 }
 let pending=false,sending=false,blocked=true,failed=false,revision=0,dragging=false;
 function changed(){
  revision++;dirty=true;failed=false;pending=true;dragging=false;draw();flush();
 }
 async function flush(){
  if(!pending||sending||blocked||dragging)return;
  const version=revision;
  const r={enabled:toggle.checked&&places.length>0,sms:sms.checked,threshold:Number(level.value),time:clock.value,places};
  sending=true;pending=false;
  try{
   const ok=await save(r);
   if(version===revision){failed=!ok;dirty=failed||(toggle.checked&&!places.length)}
  }finally{sending=false;draw();if(pending)queueMicrotask(flush)}
 }
 toggle.onchange=sms.onchange=level.onchange=changed;
 level.oninput=()=>{dragging=true;draw()};
 level.onpointercancel=()=>{if(dragging)changed()};
 function reset(){revision++;dirty=pending=failed=dragging=false;places=[];toggle.checked=sms.checked=false;dialog.close();timer.close();draw()}
 function render(r,disabled,canSMS){
  blocked=!r||disabled;
  if(!dirty&&!dragging&&r){
   toggle.checked=r.enabled;sms.checked=r.sms;places=r.places||[];
   level.value=r.threshold;setTime(r.time);
  }
  toggle.disabled=blocked;
  sms.disabled=blocked||!canSMS;
  if(!dragging)level.disabled=blocked;
  clock.disabled=blocked;
  draw();
  if(pending&&!blocked)queueMicrotask(flush);
 }
 function button(text,action){
  const b=document.createElement('button');b.textContent=text;b.onclick=action;return b;
 }
 function clearMap(){
  seq++;
  if(map){map.stop();map.remove()}
  map=ring=pin=null;
 }
 function showList(){
  clearMap();editor.hidden=true;list.hidden=false;list.replaceChildren();
  el('placesTitle').textContent='مکان‌های منتخب';
  if(!places.length){
   const p=document.createElement('p');p.textContent='مکان‌هایی را که می‌توانید خودرو را شارژ کنید، اضافه کنید.';list.append(p);
  }
  places.forEach((place,i)=>{
   const row=document.createElement('div');row.className='placeEntry';
   row.append(button(place.name,()=>edit(i)),button('ویرایش',()=>edit(i)),button('حذف',()=>{
    if(confirm('«'+place.name+'» حذف شود؟')){places=places.filter((_,k)=>k!==i);if(!places.length)toggle.checked=false;changed();showList()}
   }));list.append(row);
  });
  if(places.length<20)list.append(button('＋ افزودن مکان',()=>edit(-1)));
  const done=button('تأیید',()=>dialog.close());done.className='placePrimary';list.append(done);
 }
 function open(){showList();dialog.showModal()}
 el('reminderPlaces').onclick=open;
 el('closePlaces').onclick=()=>editor.hidden?dialog.close():showList();
 dialog.onclose=clearMap;
 function point(x,y,pan=true){
  lat.value=x.toFixed(6);lon.value=y.toFixed(6);
  if(!map)return;
  const pos=[x,y];
  if(pan)map.setView(pos,16,{animate:false});
  if(pin){pin.setLatLng(pos);ring.setLatLng(pos);return}
  const L=window.L;
  ring=L.circle(pos,{radius:100,color:'#108bf0',weight:2,fillOpacity:.15}).addTo(map);
  pin=L.marker(pos,{draggable:true,icon:L.icon({iconUrl:'assets/security-pin.png',iconSize:[40,48],iconAnchor:[20,42]})}).addTo(map);
  pin.on('dragend',()=>{const p=pin.getLatLng();point(p.lat,p.lng,false)});
 }
 async function edit(i){
  clearMap();const revision=seq;index=i;
  const place=places[i];name.value=place?.name||'';lat.value=lon.value='';
  el('placesTitle').textContent=place?'ویرایش مکان':'افزودن مکان';
  editor.hidden=false;list.hidden=true;el('manualPoint').open=false;
  hint.textContent='در حال دریافت نقشه…';
  if(place)point(place.lat,place.lon);
  try{
   await loadMap();if(revision!==seq)return;
   const L=window.L;
   map=new L.Map('placeMap',{key:neshanMapKey,maptype:'dreamy',center:lat.value&&lon.value?[+lat.value,+lon.value]:[35.7,51.4],zoom:lat.value&&lon.value?16:11,zoomControl:false,zoomAnimation:false});
   map.on('click',e=>point(e.latlng.lat,e.latlng.lng,false));
   map.invalidateSize();
   if(lat.value&&lon.value)point(+lat.value,+lon.value);
   hint.textContent=lat.value?'برای تغییر مکان، نشانگر را جابه‌جا کنید.':'برای انتخاب مکان، روی نقشه بزنید.';
  }catch{if(revision===seq){hint.textContent='نقشه در دسترس نیست. از موقعیت خودرو یا مختصات استفاده کنید.';el('manualPoint').open=true}}
 }
 el('carPoint').onclick=async()=>{
  const revision=seq;
  try{
   const p=await vehicle();if(revision!==seq)return;
   if(!Number.isFinite(p?.latitude)||!Number.isFinite(p.longitude))throw Error();
   point(p.latitude,p.longitude);
   hint.textContent='آخرین موقعیت خودرو انتخاب شد.';
  }catch{if(revision===seq)hint.textContent='موقعیت خودرو در دسترس نیست.'}
 };
 editor.noValidate=true;
 editor.onsubmit=e=>{
  e.preventDefault();
  if(!name.value.trim()){name.focus();return}
  if(!editor.checkValidity()){el('manualPoint').open=true;editor.reportValidity();return}
  const p={name:name.value.trim(),lat:+lat.value,lon:+lon.value};
  places=places.slice();places[index<0?places.length:index]=p;
  changed();showList();
 };
 return {render,reset};
}
