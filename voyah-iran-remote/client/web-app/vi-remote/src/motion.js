// Text updates are immediate; artwork and surface lifecycle retain their motion.
const hasText=el=>Boolean(el.textContent?.trim());
const active=new WeakMap();
const ghosts=new Map();
// A crossfade belongs to its source page, including when its source is removed.
export function clearPageMotion(root){
 for(const [copy,state] of ghosts)if(state.ancestors.includes(root)){
  state.animation.cancel();copy.remove();ghosts.delete(copy);
 }
 for(const el of [root,...root.querySelectorAll('*')])active.get(el)?.cancel();
}
function painted(el){return el.isConnected&&!el.closest('[hidden]')&&getComputedStyle(el).visibility==='visible'&&el.getBoundingClientRect().width>0}
function ghost(el){if(hasText(el)||!painted(el))return null;const rect=el.getBoundingClientRect();if(!rect.width||!rect.height||matchMedia('(prefers-reduced-motion: reduce)').matches)return null;const copy=el.cloneNode(true),sources=[el,...el.querySelectorAll('*')],targets=[copy,...copy.querySelectorAll('*')];for(let i=0;i<sources.length;i++){const c=getComputedStyle(sources[i]);targets[i].removeAttribute('id');for(const name of c)targets[i].style.setProperty(name,c.getPropertyValue(name));targets[i].style.animation='none';targets[i].style.transition='none'}copy.setAttribute('aria-hidden','true');copy.inert=true;Object.assign(copy.style,{position:'fixed',left:rect.left+'px',top:rect.top+'px',width:rect.width+'px',height:rect.height+'px',margin:'0',transform:'none',pointerEvents:'none',zIndex:'50'});document.body.append(copy);const a=copy.animate([{opacity:1},{opacity:0}],{duration:260,easing:'ease-out'});const ancestors=[];for(let node=el;node;node=node.parentElement)ancestors.push(node);ghosts.set(copy,{ancestors,animation:a});a.finished.catch(()=>{}).finally(()=>{copy.remove();ghosts.delete(copy)});return copy}
export function change(el,mutate){if(!el)return;active.get(el)?.cancel();const textChange=hasText(el);if(!textChange)ghost(el);mutate();if(!textChange&&!hasText(el)&&painted(el)&&!matchMedia('(prefers-reduced-motion: reduce)').matches){const a=el.animate([{opacity:0},{opacity:1}],{duration:260,easing:'ease-out'});active.set(el,a);a.finished.catch(()=>{}).finally(()=>{if(active.get(el)===a)active.delete(el)})}}
export function setText(el,value){value=String(value);if(el.textContent!==value){active.get(el)?.cancel();el.textContent=value}}
export function setVisible(el,visible){if(el.hidden===!visible)return;change(el,()=>el.hidden=!visible)}
function key(n){return n.dataset.piece||n.dataset.port||n.dataset.key||n.className||n.tagName}
function reconcileNow(el,fragment){const old=new Map([...el.children].map(n=>[key(n),n]));for(const next of [...fragment.children]){const prior=old.get(key(next));old.delete(key(next));if(prior){if(prior.outerHTML!==next.outerHTML){change(prior,()=>{for(const a of [...prior.attributes])if(!next.hasAttribute(a.name))prior.removeAttribute(a.name);for(const a of next.attributes)prior.setAttribute(a.name,a.value);if(prior.innerHTML!==next.innerHTML)prior.replaceChildren(...next.childNodes)})}}else{el.append(next);if(!hasText(next)&&painted(next)&&!matchMedia('(prefers-reduced-motion: reduce)').matches)next.animate([{opacity:0},{opacity:1}],{duration:260,easing:'ease-out'})}}for(const prior of old.values()){ghost(prior);prior.remove()}}

const revisions=new WeakMap();
export function reconcile(el,fragment){const rev=(revisions.get(el)||0)+1;revisions.set(el,rev);const images=[...fragment.querySelectorAll('img')].filter(i=>!i.complete);if(images.length){Promise.all(images.map(i=>i.decode().catch(()=>{}))).then(()=>{if(revisions.get(el)===rev)reconcileNow(el,fragment)})}else reconcileNow(el,fragment)}
export function setImage(el,src){if(el.getAttribute('src')===src)return;const probe=new Image();probe.src=src;el.dataset.nextSrc=src;probe.decode().catch(()=>{}).then(()=>{if(el.dataset.nextSrc===src){if(!el.dataset.imageReady){el.dataset.imageReady='true';el.src=src}else change(el,()=>el.src=src)}})}

// Shared lifecycle motion: cancellation prevents stale exits from hiding a reopened UI.
const surfaces=new WeakMap(),dialogs=new WeakSet();
const reduced=()=>matchMedia('(prefers-reduced-motion: reduce)').matches;
export function enterSurface(el,{move=true}={}){if(!el||reduced())return;el.getAnimations().filter(a=>a.id==='surface-entry').forEach(a=>a.cancel());const a=el.animate([{opacity:0,translate:move?'0 6px':'none'},{opacity:1,translate:move?'0 0':'none'}],{duration:180,easing:'cubic-bezier(.2,.8,.2,1)'});a.id='surface-entry'}
export function reveal(root,visible,{panel=root,shade=null,slide=false,onHidden=()=>{}}={}){
 const old=surfaces.get(root);if(old?.visible===visible)return;
 if(!old&&root.hidden===!visible)return;
 const opacity=getComputedStyle(panel).opacity,transform=getComputedStyle(panel).transform;
 old?.animations.forEach(a=>a.cancel());
 const fresh=root.hidden;
 // Keep the initial exposed frame concealed until both animations are installed.
 const panelVisibility=panel.style.visibility,shadeVisibility=shade?.style.visibility;
 if(fresh){panel.style.visibility='hidden';if(shade)shade.style.visibility='hidden'}
 root.hidden=false;root.inert=!visible;
 const expose=()=>{if(fresh){panel.style.visibility=panelVisibility;if(shade)shade.style.visibility=shadeVisibility}};
 const state={visible,animations:[]};surfaces.set(root,state);
 const finish=()=>{if(surfaces.get(root)!==state)return;if(!visible){root.hidden=true;onHidden()}state.animations.forEach(a=>a.cancel());state.animations=[]};
 if(reduced()){expose();finish();return}
 const start=fresh?{opacity:0,transform:slide?'translateY(100%)':'translateY(8px) scale(.97)'}:{opacity,transform};
 const end=visible?{opacity:1,transform:'none'}:{opacity:slide?1:0,transform:slide?'translateY(100%)':'translateY(8px) scale(.97)'};
 const duration=slide?240:(visible?220:160),easing=visible?'cubic-bezier(.2,.8,.2,1)':'cubic-bezier(.4,0,.6,1)';
 state.animations.push(panel.animate([start,end],{duration,easing,fill:'both'}));
 if(shade)state.animations.push(shade.animate([{opacity:fresh?0:getComputedStyle(shade).opacity},{opacity:visible?1:0}],{duration,easing,fill:'both'}));
 expose();
 Promise.all(state.animations.map(a=>a.finished)).then(finish).catch(()=>{});
}
export function openDialog(dialog){
 const old=surfaces.get(dialog);old?.animations.forEach(a=>a.cancel());surfaces.delete(dialog);dialog.classList.remove('motion-closing');dialog.inert=false;
 if(!dialogs.has(dialog)){dialogs.add(dialog);dialog.addEventListener('cancel',event=>{if(!event.defaultPrevented){event.preventDefault();closeDialog(dialog)}})}
 const opening=!dialog.open;if(opening)dialog.showModal();if(opening)enterSurface(dialog);
}
export function closeDialog(dialog){
 if(!dialog.open||surfaces.get(dialog)?.visible===false)return;
 dialog.classList.add('motion-closing');dialog.inert=true;
 // Dialogs use the native top layer until exit finishes; never replace focus handling.
 const state={visible:false,animations:[]};surfaces.set(dialog,state);
 const finish=()=>{if(surfaces.get(dialog)!==state)return;dialog.close();dialog.inert=false;dialog.classList.remove('motion-closing');state.animations.forEach(a=>a.cancel());surfaces.delete(dialog)};
 if(reduced()){finish();return}
 state.animations.push(dialog.animate([{opacity:1,translate:'0 0'},{opacity:0,translate:'0 6px'}],{duration:140,easing:'ease-in',fill:'both'}));
 state.animations[0].finished.then(finish).catch(()=>{});
}
