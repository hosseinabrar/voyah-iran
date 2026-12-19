import {commandConfirmation} from './command-confirmation.js';
import {authorizePairing} from './pairing-password.js';
import {entryUnlocked} from './entry-state.js';
import {pairingPlatform} from './pairing-platform.js';
import {setupAppUpdate} from './app-update.js';
import {openDialog,closeDialog,enterSurface,clearPageMotion} from './motion.js';
import {showFeedback,commandFeedback} from './feedback.js';
import {createCommandState} from './command-state.js';
import {setupInstallGuide} from './install-guide.js';
import './interaction.js';
import {setupOfflineSMS} from './offline-sms.js';
import {setupClimate} from './climate.js';
import {setupHomeShortcuts} from './home-shortcuts.js';
import {setupControls} from './controls.js';
import {setupSecurity} from './security.js';
import {setupMessages} from './messages.js';
import {updatedTime} from './updated-time.js';
import {setText,setVisible,reconcile,setImage} from './motion.js';
import {EnvelopeSocket} from './socket.js';
import {setupBattery} from './battery.js';
import {portBadges,chargeStatus} from './port-badges.js';
import {puzzleLayers,selectCarPieces} from './car-puzzle.js';
const $=id=>document.getElementById(id),enc=new TextEncoder(),dec=new TextDecoder();
const b64=b=>btoa(String.fromCharCode(...new Uint8Array(b))).replaceAll('+','-').replaceAll('/','_').replaceAll('=','');
const bytes=s=>Uint8Array.from(atob(s.replaceAll('-','+').replaceAll('_','/')),c=>c.charCodeAt(0));
const random=()=>b64(crypto.getRandomValues(new Uint8Array(32)));
const homeShortcuts=setupHomeShortcuts(document.querySelector('.home-shortcuts'),{getSnapshot:()=>commands.snapshot(),isConnected:()=>socket.ws?.readyState===1,send:m=>commands.execute(m),onExpired:()=>{page('expired');socket.stop()},onReply:()=>{lastCarReply=Date.now();connection()},onClimate:()=>selectTab('climate'),onRefresh:()=>refresh()});
let lastRender="",activeTab="vehicle";
const batteryUI=setupBattery({getSnapshot:()=>commands.snapshot(),send:m=>commands.execute(m),refresh,onExpired:()=>page("expired")});
let smsUpdated=0,securityUpdated=0,controlsUpdated=0;
const climateUI=setupClimate({getSnapshot:()=>commands.snapshot(),send:m=>commands.execute(m),isConnected:()=>socket.ws?.readyState===1,onExpired:()=>{page('expired');socket.stop()},onReply:()=>{lastCarReply=Date.now();connection()}});
const controlsUI=setupControls({send:m=>commands.execute(m),onExpired:()=>{page("expired");socket.stop()},onReply:()=>{lastCarReply=Date.now();controlsUpdated=lastCarReply;connection()}});
const guardConfirmation=commandConfirmation();
const securityUI=setupSecurity({confirmGuard:()=>guardConfirmation.ask('guard-on'),pushSubscription:()=>alerts.securitySubscription(),send:m=>commands.execute(m),onExpired:()=>{page("expired");socket.stop()},onReply:at=>{lastCarReply=Date.now();securityUpdated=at||Date.now();connection();if(activeTab==="security")text("updated",updatedTime(securityUpdated))}});
const messagesUI=setupMessages({send:m=>commands.execute(m),onExpired:()=>{page("expired");socket.stop()},onReply:at=>{lastCarReply=Date.now();smsUpdated=at||Date.now();connection();if(activeTab==="messages")text("updated",updatedTime(smsUpdated))}});
let wakeDeadline=0,wakeReplySentAt=0;
let paired,cache,dataBusy=0,refreshQueued=false,stream,scanFrame,lastCarReply=0;
const socket=new EnvelopeSocket(location.origin.replace(/^http/,'ws')+'/v2/stream/phone',()=>refresh());
const db=new Promise((resolve,reject)=>{const r=indexedDB.open('vi-remote',1);r.onupgradeneeded=()=>r.result.createObjectStore('state');r.onsuccess=()=>resolve(r.result);r.onerror=()=>reject(r.error)});
async function read(k){const d=await db;return new Promise((resolve,reject)=>{const r=d.transaction('state').objectStore('state').get(k);r.onsuccess=()=>resolve(r.result);r.onerror=()=>reject(r.error)})}
async function save(k,v){const d=await db;return new Promise((resolve,reject)=>{const tx=d.transaction('state','readwrite');tx.objectStore('state').put(v,k);tx.oncomplete=resolve;tx.onerror=()=>reject(tx.error)})}
const commands=createCommandState({send:m=>exchange(paired,paired.key,m),getSnapshot:()=>cache,onChange:()=>queueMicrotask(render),notify:commandFeedback,onExpired:()=>{page('expired');socket.stop()},onSnapshot:mergeSnapshot});
const offlineSMS=setupOfflineSMS({read,save});
function showDeviceExpired(){
 $('expired').querySelector('h1').textContent='دسترسی این گوشی منقضی شده است';
 $('expired').querySelector('p').textContent='برای تمدید دسترسی، از بخش ریموت کنترل در نمایشگر خودرو اقدام کنید.';
 page('expired');socket.stop();
}
function page(id){const entering=$(id).hidden;if(id!=='vehicle'){clearPageMotion($('vehicle'));climateUI.leave();controlsUI.leave();messagesUI.leave();securityUI.leave();}if(id!=='vehicle'&&$('scheduleDialog').open)closeDialog($('scheduleDialog'));for(const p of ['install','pair','vehicle','expired'])$(p).hidden=p!==id;if(entering&&id!=='vehicle')enterSurface($(id),{move:false});connection()}
async function aes(raw){return crypto.subtle.importKey('raw',raw,{name:'AES-GCM'},false,['encrypt','decrypt'])}
function aad(q,direction){return enc.encode(`VI2|${direction}|${q.vehicle}|${q.device}|${q.id}`)}
async function exchange(identity,key,message){if(!entryUnlocked())throw Error("Entry locked");const started=performance.now();const q={vehicle:identity.vehicle,device:identity.device,id:random()},iv=crypto.getRandomValues(new Uint8Array(12));message={...message,id:q.id,sentAt:Date.now()};const c=await crypto.subtle.encrypt({name:'AES-GCM',iv,additionalData:aad(q,'request')},key,enc.encode(JSON.stringify(message)));q.data=b64(new Uint8Array([...iv,...new Uint8Array(c)]));let a;if(!entryUnlocked())throw Error("Entry locked");if(identity===paired){a=await socket.request(q)}else{const controller=new AbortController(),timer=setTimeout(()=>controller.abort(),8000);try{const r=await fetch('/v2/exchange',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(q),signal:controller.signal,cache:'no-store'});if(!r.ok)throw Error(`HTTP ${r.status}`);a=await r.json()}finally{clearTimeout(timer)}}if(a.id!==q.id||a.vehicle!==q.vehicle||a.device!==q.device)throw Error('Response mismatch');const b=bytes(a.data),plain=await crypto.subtle.decrypt({name:'AES-GCM',iv:b.slice(0,12),additionalData:aad(q,'reply')},key,b.slice(12));const result=JSON.parse(dec.decode(plain));if(result.id!==q.id)throw Error('Response mismatch');if(identity===paired&&result.status==='device_expired'){showDeviceExpired();return result}if(identity===paired&&result.status==='subscription_expired'){$('expired').querySelector('h1').textContent='اشتراک شما به پایان رسیده است';$('expired').querySelector('p').textContent='برای تمدید اشتراک به حساب حسین ابرار در تلگرام پیام بدهید.';}if(identity===paired&&message.sentAt>=wakeReplySentAt){wakeReplySentAt=message.sentAt;const ms=Number(result.wakeRemainingMs);wakeDeadline=Number.isFinite(ms)&&ms>0?performance.now()+Math.max(0,Math.min(180000,ms)-(performance.now()-started)):0;connection()}return result}
async function pair(text){const qr=JSON.parse(text);if(qr.v!==3||!(/^[A-HJ-NPR-Z0-9]{17}$/.test(qr.vin||''))||qr.relay!=='https://remote.voyah-iran.ir'||!Number.isSafeInteger(qr.expires)||qr.expires*1000<Date.now()||qr.secret?.length!==43||qr.vehicle?.length!==64)throw Error('کد معتبر نیست یا مهلت آن تمام شده است');stopCamera();$('scan').disabled=true;try{const k=await crypto.subtle.generateKey({name:'ECDH',namedCurve:'P-256'},false,['deriveBits']);const peer=await crypto.subtle.importKey('raw',bytes(qr.public),{name:'ECDH',namedCurve:'P-256'},false,[]);const shared=await crypto.subtle.deriveBits({name:'ECDH',public:peer},k.privateKey,256);const derived=await crypto.subtle.digest('SHA-256',new Uint8Array([...enc.encode('VI-Remote-v2|'),...new Uint8Array(shared)]));const key=await aes(derived);const pub=b64(await crypto.subtle.exportKey('raw',k.publicKey));const grant=await authorizePairing(qr,pub);const sub=await Promise.race([alerts.securitySubscription().catch(()=>null),new Promise(resolve=>setTimeout(()=>resolve(null),1000))]);const result=await exchange({vehicle:qr.vehicle,device:qr.invitation},await aes(bytes(qr.secret)),{public:pub,platform:pairingPlatform(navigator),grant,...(sub?{push:{subscription:sub.toJSON()}}:{})});if(result.status!=='paired')throw Error(result.status==='subscription_expired'?'اشتراک ریموت فعال نیست':'اتصال انجام نشد؛ کد جدید بگیرید');paired={vehicle:qr.vehicle,device:result.device,key};await save('pair',paired);cache=null;await save('snapshot',null);start();alerts.pairingSucceeded()}finally{$('scan').disabled=false}}
function stopCamera(){cancelAnimationFrame(scanFrame);stream?.getTracks().forEach(t=>t.stop());stream=null;$('camera').hidden=true;$('qrPlaceholder').hidden=false}
$('scan').onclick=async()=>{try{stream=await navigator.mediaDevices.getUserMedia({video:{facingMode:'environment'},audio:false});const video=$('camera');video.srcObject=stream;video.hidden=false;$('qrPlaceholder').hidden=true;await video.play();const canvas=document.createElement('canvas'),ctx=canvas.getContext('2d',{willReadFrequently:true});let last=0;function scan(now){if(!stream)return;if(now-last>250&&video.videoWidth){last=now;canvas.width=480;canvas.height=Math.round(480*video.videoHeight/video.videoWidth);ctx.drawImage(video,0,0,canvas.width,canvas.height);const data=ctx.getImageData(0,0,canvas.width,canvas.height),qr=window.jsQR(data.data,data.width,data.height,{inversionAttempts:'dontInvert'});if(qr){pair(qr.data).catch(e=>{if(!e.cancelled)showFeedback('اتصال انجام نشد؛ اعتبار کد و ارتباط خودرو را بررسی کنید.')});return}}scanFrame=requestAnimationFrame(scan)}scanFrame=requestAnimationFrame(scan)}catch(e){stopCamera();showFeedback('دسترسی دوربین را فعال کنید و دوباره تلاش کنید.')}};
function vehicleOnline(){return lastCarReply>0&&Date.now()-lastCarReply<10000}
function connection(){const online=vehicleOnline();
 for(const id of ['pushSettings','openRoute'])$(id).setAttribute('aria-disabled',String(!online));
 if(!online){$('pushSettings').setAttribute('aria-expanded','false');$('alertOptions').inert=true}
 for(const id of ['telemetry','batteryPanel','climatePanel','securityPanel','messagesPanel','controlsPanel','smsBlockedOpen']){const el=$(id);el.inert=!online;el.setAttribute('aria-disabled',String(!online));if(['climatePanel','securityPanel','messagesPanel','controlsPanel','smsBlockedOpen'].includes(id))el.classList.toggle('stale',!online)}offlineSMS.update({active:!!paired&&!$('vehicle').hidden&&activeTab!=='more',vehicle:paired?.vehicle||'',online});$('dot').classList.toggle('online',online);$('dot').setAttribute('aria-label',online?'متصل':'قطع ارتباط');const left=Math.max(0,Math.ceil((wakeDeadline-performance.now())/1000));$('wakeCountdown').hidden=!online||left===0;text('wakeCountdown',`${Math.floor(left/60)}:${String(left%60).padStart(2,'0')}`)}
function mergeSnapshot(snapshot){const previous=cache||{};const values={...(previous.values||{})},fieldTimes={...(previous.fieldTimes||{})};for(const [k,v] of Object.entries(snapshot.values||{})){const at=snapshot.fieldTimes?.[k];if(at>0&&at< Date.now()+5000&&at>=(fieldTimes[k]||0)){values[k]=v;fieldTimes[k]=at}}cache={...snapshot,observedAt:Math.max(previous.observedAt||0,snapshot.observedAt),values,fieldTimes};}
async function refresh(){if(!entryUnlocked()||!paired||document.hidden)return;if(dataBusy>=2){refreshQueued=true;return}dataBusy++;const requestedTab=activeTab;try{await homeShortcuts.refresh();if(requestedTab==='climate')await climateUI.refresh();if(requestedTab==='controls'){await controlsUI.refresh();return}if(requestedTab==='security'){await securityUI.refresh();return}if(requestedTab==='messages'){await messagesUI.refresh();return}const r=await exchange(paired,paired.key,{kind:'snapshot',page:requestedTab==="more"?"vehicle":requestedTab});if(r.status==='subscription_expired'){page('expired');socket.stop();return}if(r.snapshot&&r.snapshot.observedAt<=Date.now()+5000){lastCarReply=Date.now();alerts.sync();mergeSnapshot(r.snapshot);try{await save('snapshot',cache)}catch{}render()}connection()}catch{connection()}finally{dataBusy--;if(refreshQueued){refreshQueued=false;refresh()}}}
function text(id,value){setText($(id),value)}const number=(n,d=0)=>typeof n==='number'&&Number.isFinite(n)?n.toFixed(d):'—';
function render(){homeShortcuts.render();if(activeTab==='climate')climateUI.render();if(activeTab==='battery')batteryUI.render();text('updated',updatedTime(activeTab==='controls'?controlsUpdated:activeTab==='security'?securityUpdated:activeTab==='messages'?smsUpdated:cache?.observedAt));const v=commands.snapshot().values;const fresh=cache&&Date.now()-cache.observedAt<=60000&&Object.entries(cache.fieldTimes||{}).filter(([k])=>['battery','fuel','power','locked'].includes(k)).every(([,at])=>Date.now()-at<=60000);const signature=JSON.stringify([v,fresh]);if(signature===lastRender)return;lastRender=signature;$('telemetry').classList.toggle('stale',!fresh);$('vehicleState').classList.toggle('stale',!fresh);setImage($('lockIcon'),(v.locked===false?'assets/unlock.png':'assets/lock-closed.svg'));$('lockIcon').hidden=typeof v.locked!=='boolean';text('lock',v.locked===true?'قفل':v.locked===false?'باز':'—');$('lock').style.color=v.locked===false?'#ff3f47':v.locked===true&&v.power==='sleep'?'#26d651':'#f3f6fa';$('lockIcon').classList.toggle('locked-sleep',v.locked===true&&v.power==='sleep');text('power',({sleep:'خواب',on:'بیدار',ready:'آماده حرکت'})[v.power]||'—');$('power').style.color=v.power==='on'?'#ff3f47':'#f3f6fa';$('telemetry').classList.toggle('vehicle-ready',v.power==='ready');for(const side of ['FL','FR','RL','RR']){const tire=document.createDocumentFragment();const alarm=v['tire'+side+'Warning'];$('tire'+side).classList.toggle('tire-warning',alarm===true||alarm==='warning');$('tire'+side).classList.toggle('tire-critical',alarm==='critical');const p=document.createElement('b'),temp=document.createElement('small');p.textContent=number(v['tire'+side+'Psi'])+' psi';temp.textContent=number(v['tire'+side+'C'])+'°C';tire.append(p,temp);reconcile($('tire'+side),tire)}for(const k of ['battery','fuel']){const n=v[k],card=$(k).closest('article');card.classList.toggle('energy-warning',typeof n==='number'&&n>=10&&n<20);card.classList.toggle('energy-critical',typeof n==='number'&&n<10);text(k,number(n)+(typeof n==='number'?'%':''));const conditionAt=cache?.fieldTimes?.batteryRangeReal;const conditionRange=Number.isFinite(v.batteryRangeReal)&&v.batteryRangeReal>=0&&conditionAt>0&&Date.now()-conditionAt>=-5000&&Date.now()-conditionAt<=60000;const range=k==='battery'?(conditionRange?v.batteryRangeReal:v.batteryRange):v.fuelRange;const rangeLabel=k==='battery'&&!conditionRange&&Number.isFinite(range)?' NEDC':'';text(k+'Range',number(range)+' km'+rangeLabel);$(k+'Bar').style.width=typeof n==='number'?Math.max(0,Math.min(100,n))+'%':'0';$(k+'Bar').style.backgroundImage=`url(assets/clock-stack-bar-${n<10?'red':n<20?'orange':'blue'}-body.png)`}for(const k of ['cabin','outside'])text(k,number(v[k])+'°C');const labels=document.createDocumentFragment(),overlays=document.createDocumentFragment();for(const key of selectCarPieces(v)){const layer=puzzleLayers[key];const img=document.createElement('img');img.src='assets/car-puzzle/'+key+'.png';img.className='overlay';img.dataset.piece=key;img.style.cssText=`left:calc(50% + ${layer.x*.7}px);top:${layer.y*.7+35}px;width:${layer.w*.7}px;height:${layer.h*.7}px`;img.alt='';overlays.append(img)}for(const badge of portBadges(v)){const img=document.createElement('img');img.src='assets/'+badge.asset+'.png';img.className='overlay port-badge'+(badge.blink?' charging':'');img.dataset.port=badge.port;img.style.cssText=`left:calc(50% + ${badge.x}px);top:330px;width:28px;height:28px`;img.alt=badge.label;img.title=badge.label;overlays.append(img);const caption=document.createElement('span');caption.className='port-caption '+badge.port+' '+badge.color;caption.textContent=badge.label;caption.dataset.key='port-'+badge.port;labels.append(caption)}const cs=chargeStatus(v);text('chargeStatus',cs?.waiting?cs.label:cs?.complete?'شارژ کامل شد':cs?.blink?cs.label:'');$('chargeStatus').className=cs?.color||'';text('chargeStart',cs?.waiting?'ساعت شروع '+(/^[0-2][0-9]:[0-5][0-9]$/.test(v.chargeStart||'')?v.chargeStart:'—'):'');setVisible($('beams'),v.lights===true);function label(s,position,danger){const e=document.createElement('div');e.className='warning '+position+(danger?' danger':'');e.textContent=s;e.dataset.key=position;labels.append(e)}for(const side of ['FL','FR','RL','RR']){if(v['door'+side]!==true&&['open','vent'].includes(v['window'+side]))label(v['window'+side]==='vent'?'شیشه تهویه':'شیشه باز','window-'+side,false)}if(['open','vent'].includes(v.sunroof))label(v.sunroof==='vent'?'سانروف تهویه':'سانروف باز','sunroof-label',false);if(v.hvacOn===true||v.hvacDefrost===true||['driverHeat','passengerHeat','driverVent','passengerVent'].some(k=>typeof v[k]==='number'&&v[k]>0))label('تهویه روشن','climate-active-label',false);if(v.lights===true&&v.power!=='ready')label('چراغ‌ها روشن','lights-label',true);reconcile($('overlays'),overlays);reconcile($('labels'),labels)}
function selectTab(tab){const changed=activeTab!==tab;if(changed)clearPageMotion($('vehicle'));if(tab!=='more')offlineSMS.tabChanged();if(tab==='climate')climateUI.enter();else climateUI.leave();$('climatePanel').hidden=tab!=='climate';$('climateTitle').hidden=tab!=='climate';if(tab==='controls')controlsUI.enter();else controlsUI.leave();$('controlsPanel').hidden=tab!=='controls';$('controlsTitle').hidden=tab!=='controls';if(tab!=='security')securityUI.leave();$('vehicle').classList.toggle('security-page',tab==='security');$('securityPanel').hidden=tab!=='security';$('securityTitle').hidden=tab!=='security';if(tab!=='messages')messagesUI.leave();activeTab=tab;
 $('vehicleMenu').hidden=tab!=='vehicle';
 $('moreTitle').hidden=$('morePanel').hidden=tab!=='more';
 if(tab==='more')alerts.sync();
 const shell=$('vehicle');
 if(tab==='messages'){
  shell.setAttribute('role','dialog');shell.setAttribute('aria-modal','true');shell.setAttribute('aria-labelledby','messagesTitle');
 }else for(const attr of ['role','aria-modal','aria-labelledby'])shell.removeAttribute(attr);
 connection();
 if(tab==='security')securityUI.enter();$('vehicle').classList.toggle('messages-page',tab==='messages');for(const id of ['messagesPanel','messagesTitle','smsBlockedOpen','messagesBack'])$(id).hidden=tab!=='messages';$('vehicle').classList.toggle('battery-page',tab==='battery');$('telemetry').hidden=tab!=='vehicle';$('vehicleState').hidden=tab!=='vehicle';$('batteryPanel').hidden=tab!=='battery';$('batteryTitle').hidden=tab!=='battery';for(const el of document.querySelectorAll('[data-page]')){const chosen=el.dataset.page===tab;el.classList.toggle('selected',chosen);if(chosen)el.setAttribute('aria-current','page');else el.removeAttribute('aria-current')}render();refresh();if(changed)enterSurface($(tab==='vehicle'?'telemetry':tab+'Panel'))}
for(const el of document.querySelectorAll('[data-page]')){el.onclick=()=>selectTab(el.dataset.page);el.onkeydown=e=>{if(e.key==='Enter'||e.key===' '){e.preventDefault();el.click()}}}
function start(){page('vehicle');render();if(entryUnlocked())socket.start();connection()}
$('retrySubscription').onclick=()=>start();
setupInstallGuide($('install'));
const standalone=matchMedia('(display-mode: standalone)').matches||navigator.standalone===true;
if(!standalone){page('install');}else{try{paired=await read('pair');cache=await read('snapshot');if(paired)start();else page('pair')}catch{page('pair');showFeedback('ذخیره‌سازی مرورگر در دسترس نیست.')}}
setInterval(()=>{if(entryUnlocked()&&paired&&!document.hidden&&$('expired').hidden)refresh()},5000);setInterval(()=>{if(entryUnlocked()&&paired&&!document.hidden){render();connection()}},1000);document.addEventListener('visibilitychange',()=>{if(document.hidden){securityUI.leave();stopCamera();socket.stop()}else if(entryUnlocked()&&paired&&$('expired').hidden){if(activeTab==='security')securityUI.enter();socket.start();connection()}});window.addEventListener('pagehide',()=>{securityUI.leave();stopCamera();socket.stop()});window.addEventListener('pageshow',()=>{if(entryUnlocked()&&paired&&!document.hidden&&$('expired').hidden){if(activeTab==='security')securityUI.enter();socket.start()}});window.addEventListener('online',()=>{if(entryUnlocked()&&paired&&!document.hidden&&$('expired').hidden){socket.start();refresh()}});setupAppUpdate();

window.addEventListener('vi-entry-locked',()=>{securityUI.leave();stopCamera();socket.stop()});
window.addEventListener('vi-entry-unlocked',()=>{if(paired&&$('expired').hidden){socket.start();connection();refresh();if(activeTab==='security')securityUI.enter()}});

import {setupAlerts} from './alerts.js';
const alerts=setupAlerts(()=>paired, (pair,message)=>exchange(pair,pair.key,message),vehicleOnline);


$('messagesOpen').onclick=()=>{
 history.pushState({viMessages:true},'');
 selectTab('messages');$('messagesBack').focus({preventScroll:true});
};
function closeMessages(){
 if(activeTab!=='messages')return;
 selectTab('vehicle');$('messagesOpen').focus({preventScroll:true});
}
$('messagesBack').onclick=()=>history.state?.viMessages?history.back():closeMessages();
window.addEventListener('popstate',()=>{
 if(history.state?.viMessages&&paired&&!$('vehicle').hidden)selectTab('messages');
 else closeMessages();
});
document.addEventListener('keydown',e=>{
 if(e.key==='Escape'&&activeTab==='messages'&&!document.querySelector('dialog[open],#offlineSMS:not([hidden])'))$('messagesBack').click();
});
if(history.state?.viMessages)history.replaceState(null,'');

import {setupRoute} from './route.js';
setupRoute(message=>exchange(paired,paired.key,message),vehicleOnline);
