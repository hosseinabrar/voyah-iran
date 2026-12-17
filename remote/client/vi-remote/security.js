import {loadMap} from './map-loader.js';
import {openDialog,closeDialog} from './motion.js';
import {commandFeedback,showFeedback} from './feedback.js';
import {setText} from './motion.js';
import {neshanMapKey} from './map-config.js';
const $=id=>document.getElementById(id),sleep=ms=>new Promise(r=>setTimeout(r,ms));
const validFix=p=>p&&Number.isFinite(p.latitude)&&Math.abs(p.latitude)<=90&&Number.isFinite(p.longitude)&&Math.abs(p.longitude)<=180&&Number.isFinite(p.at)&&p.at>0&&p.at<=Date.now()+5000;
export function setupSecurity({send,onExpired,onReply,pushSubscription,confirmGuard}){
 let active=false,revision=0,refreshing=false,busy=false,map,marker,fix,mapLoading,objectURL,file,job;
 // Leaflet must refresh its tile viewport after capability or screen-size changes.
 new ResizeObserver(()=>{if(active&&map)map.invalidateSize({pan:false})}).observe($('securityMap'));
 async function request(args){const r=await send({kind:'security',...args});if(r.status==='subscription_expired'){onExpired();throw Error('expired')}if(r.status!=='ok')throw Error(r.status);onReply(r.security?.observedAt);return r.security||{}}
 function controls(){for(const b of document.querySelectorAll('[data-camera]')){const chosen=busy&&Number(b.dataset.camera)===busy;b.disabled=!!busy;b.classList.remove('capturing');b.setAttribute('aria-busy',String(chosen));b.querySelector('span').textContent=`دوربین ${b.dataset.camera}`}}
 function clearPhoto(){if(objectURL)URL.revokeObjectURL(objectURL);objectURL=null;file=null;$('securityPhoto').removeAttribute('src')}
 function closePhoto(){if($('securityPhotoDialog').open)closeDialog($('securityPhotoDialog'));else clearPhoto()}
 function fail(){showFeedback()}
 async function initMap(key){if(map||mapLoading||!fix)return;if(!key){$('securityMapStatus').hidden=true;return;}mapLoading=true;try{await loadMap();if(!active)return;map=new window.L.Map('securityMap',{key,maptype:'dreamy',center:[fix.latitude,fix.longitude],zoom:15,zoomControl:false});marker=window.L.marker([fix.latitude,fix.longitude],{icon:window.L.icon({iconUrl:'assets/security-pin.png',iconSize:[48,57],iconAnchor:[24,50]})}).addTo(map);$('securityMapStatus').hidden=true;map.eachLayer?.(layer=>{layer.on?.('tileerror',()=>{$('securityMapStatus').hidden=true});layer.on?.('tileload',()=>{$('securityMapStatus').hidden=true})});map.invalidateSize();}catch{map?.remove?.();map=null;marker=null;$('securityMapStatus').hidden=true}finally{mapLoading=false}}
 function updateFix(p){if(!validFix(p)||fix&&p.at<fix.at)return;const changed=!fix||p.latitude!==fix.latitude||p.longitude!==fix.longitude;fix=p;$('securityNavigate').disabled=false;$('securityRecenter').disabled=false;$('securityFixTime').textContent=new Intl.DateTimeFormat('en-GB',{hour:'2-digit',minute:'2-digit'}).format(new Date(p.at));$('securityFixTime').dateTime=new Date(p.at).toISOString();$('securityFixTime').classList.toggle('old-fix',Date.now()-p.at>60000);$('securityMap').classList.toggle('stale-fix',Date.now()-p.at>60000);if(changed&&marker)marker.setLatLng([p.latitude,p.longitude])}
 let guard=null,savingGuard=false,guardVersion=0,sliding=false;
 const enabled=$('guardEnabled'),radius=$('guardRadius');
 function radiusLabel(){setText($('guardMeters'),Number(radius.value).toLocaleString('fa-IR')+' متر')}
 function renderGuard(){
  enabled.disabled=radius.disabled=savingGuard||!guard;
  enabled.indeterminate=!guard;
  if(!guard)return;
  enabled.checked=guard.enabled;
  if(!sliding)radius.value=guard.radius;
  enabled.disabled=radius.disabled=savingGuard;
  radiusLabel();
 }
 async function saveGuard(){
  if(!guard||savingGuard)return;
  const turningOn=enabled.checked&&!guard.enabled;
  if(turningOn&&!(await confirmGuard())){renderGuard();return}
  const args={action:'set-guard',enabled:enabled.checked,radius:Number(radius.value)};
  savingGuard=true;guardVersion++;sliding=false;
  enabled.disabled=radius.disabled=true;
  const status=$('guardStatus');status.hidden=true;
  try{
   if(turningOn){
    if(!window.Notification||await Notification.requestPermission()!=='granted')throw Error('push_required');
    const sub=await pushSubscription();if(!sub)throw Error('push_required');
    args.alerts={subscription:sub.toJSON()};
   }
   const result=await request(args);guard=result.guard;
  }catch(e){
   const messages={gps_unavailable:'موقعیت فعلی خودرو در دسترس نیست.',sms_number_required:'برای دریافت پیامک، شمارهٔ بیدارباش را ثبت کنید.',push_required:'برای دریافت هشدار نگهبان، اجازهٔ اعلان گوشی را فعال کنید.'};
   status.textContent=messages[e.message]||'ذخیرهٔ تنظیمات نگهبان تأیید نشد.';status.hidden=false;
  }finally{savingGuard=false;guardVersion++;renderGuard()}
 }
 enabled.onchange=radius.onchange=saveGuard;
 radius.oninput=()=>{sliding=true;radiusLabel()};
 radius.onblur=()=>{if(sliding){sliding=false;renderGuard()}};
 $('guardInfo').onclick=()=>{const panel=$('alertPanel');$('alertHeading').textContent='حالت نگهبان';for(const id of ['doorDetails','chargeDetails','hvacDetails','alarmDetails','auxDetails','reminderDetails','guardDetails'])$(id).hidden=id!=='guardDetails';panel.showModal();panel.scrollTop=0};
 async function refresh(){if(!active||refreshing)return;refreshing=true;const rev=revision,gv=guardVersion;try{const r=await request({action:'state'});if(!active||revision!==rev)return;if(!savingGuard&&gv===guardVersion){guard=r.guard;const availability=$('guardAvailability');availability.hidden=!!guard;if(!guard)availability.textContent='برای استفاده از حالت نگهبان، تی‌باکس را به‌روز کنید.';renderGuard()}updateFix(r.location);$('securityCameras').hidden=r.dvr!==true;await initMap(neshanMapKey)}catch{if(active&&revision===rev&&!savingGuard&&gv===guardVersion){guard=null;const availability=$('guardAvailability');availability.hidden=false;availability.textContent='وضعیت نگهبان از خودرو دریافت نشد.';renderGuard()}}finally{refreshing=false}}
 async function capture(camera){if(busy||!active)return;busy=camera;controls();const feedbackToken=commandFeedback.begin();let token;try{const started=await request({action:'capture',camera});token=started.job;job=token;if(!token)throw Error('job');const deadline=Date.now()+45000,transferDeadline=Date.now()+85000;let result;while(Date.now()<deadline){result=await request({action:'result',job:token});if(result.state==='ready')break;if(result.state==='failed')throw Error('capture');await sleep(800)}if(result?.state!=='ready'||!Number.isInteger(result.size)||result.size<4||result.size>1500000||!/^[a-f0-9]{64}$/.test(result.sha256))throw Error('photo');const parts=[];let length=0;while(length<result.size){if(Date.now()>transferDeadline)throw Error('timeout');const c=await request({action:'chunk',job:token,offset:length});const data=Uint8Array.from(atob(c.data||''),v=>v.charCodeAt(0));if(!data.length||data.length>8192||length+data.length>result.size)throw Error('chunk');parts.push(data);length+=data.length}const blob=new Blob(parts,{type:'image/jpeg'});const hash=[...new Uint8Array(await crypto.subtle.digest('SHA-256',await blob.arrayBuffer()))].map(x=>x.toString(16).padStart(2,'0')).join('');if(hash!==result.sha256)throw Error('integrity');clearPhoto();file=new File([blob],`VI-Remote-camera-${camera}.jpg`,{type:blob.type});objectURL=URL.createObjectURL(blob);$('securityPhoto').src=objectURL;await $('securityPhoto').decode();setText($('securityPhotoTitle'),`تصویر دوربین ${camera}`);if(active)openDialog($('securityPhotoDialog'));commandFeedback.finish(feedbackToken,true)}catch(e){clearPhoto();commandFeedback.finish(feedbackToken,false)}finally{if(token)request({action:'release',job:token}).catch(()=>{});if(job===token)job=null;busy=false;controls()}}
 for(const b of document.querySelectorAll('[data-camera]'))b.onclick=()=>capture(Number(b.dataset.camera));
 $('securityPhotoBack').onclick=closePhoto;$('securityPhotoDialog').addEventListener('close',clearPhoto);
 $('securitySave').onclick=async()=>{if(!file)return;try{if(navigator.canShare?.({files:[file]})){await navigator.share({files:[file]});return}const a=document.createElement('a');a.href=objectURL;a.download=file.name;document.body.append(a);a.click();a.remove()}catch(e){if(e.name!=='AbortError')fail()}};
 $('securityRecenter').onclick=()=>{if(map&&fix)map.setView([fix.latitude,fix.longitude],15)};
 $('securityNavigate').onclick=()=>{if(!fix)return;const {latitude:lat,longitude:lon}=fix,p=encodeURIComponent(`${lat},${lon}`);const links={google:`https://www.google.com/maps/dir/?api=1&destination=${p}&travelmode=driving`,waze:`https://waze.com/ul?ll=${p}&navigate=yes`,neshan:`https://neshan.org/maps/share/${lat},${lon}`,balad:`https://balad.ir/location?latitude=${lat}&longitude=${lon}&zoom=16`};for(const a of document.querySelectorAll('[data-navigate]'))a.href=links[a.dataset.navigate];openDialog($('navigationDialog'))};
 $('navigationCancel').onclick=()=>closeDialog($('navigationDialog'));
 for(const a of document.querySelectorAll('[data-navigate]'))a.onclick=()=>closeDialog($('navigationDialog'));
 return{refresh,enter(){active=true;map?.invalidateSize();refresh();if(file&&!busy&&!$('securityPhotoDialog').open)openDialog($('securityPhotoDialog'))},leave(){if($('navigationDialog').open)closeDialog($('navigationDialog'));active=false;revision++;if(!busy&&$('securityPhotoDialog').open)closePhoto()}};
}
