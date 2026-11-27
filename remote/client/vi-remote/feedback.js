// One app-wide notification host, independent of pages and command owners.
const labels={pending:'اجرای فرمان',success:'انجام شد',error:'خطایی رخ داد'};
let root,icon,copy,timer,motion,sequence=0;const pending=new Set();let failed=false;
const duration=ms=>matchMedia('(prefers-reduced-motion: reduce)').matches?0:ms;
function slide(hide=false){
 motion?.cancel();
 const resting={opacity:1,transform:'translate(-50%,0)'};
 const above={opacity:0,transform:`translate(-50%,-${root.getBoundingClientRect().bottom+12}px)`};
 motion=root.animate(hide?[resting,above]:[above,resting],{duration:duration(hide?140:180),easing:'cubic-bezier(.2,.8,.2,1)'});
 if(hide)motion.finished.then(()=>{root.hidden=true;root.hidePopover?.()}).catch(()=>{});
}
function draw(state){
 if(!root){root=document.createElement('aside');root.id='commandFeedback';root.hidden=true;if('showPopover'in root)root.setAttribute('popover','manual');root.setAttribute('role','status');root.setAttribute('aria-live','polite');icon=document.createElement('img');icon.alt='';copy=document.createElement('span');root.append(icon,copy);document.body.append(root)}
 const entering=root.hidden,changed=root.dataset.state!==state;
 clearTimeout(timer);motion?.cancel();root.hidden=false;if(root.showPopover&&!root.matches(':popover-open'))root.showPopover();root.dataset.state=state;icon.src=`assets/feedback/${state}.png`;
 copy.textContent=labels[state];root.setAttribute('aria-label',labels[state]);
 if(entering)slide();
 else if(changed)copy.animate([{opacity:0,transform:'translateY(5px)'},{opacity:1,transform:'translateY(0)'}],{duration:duration(140),easing:'ease-out'});
 if(state!=='pending')timer=setTimeout(()=>slide(true),3500);
}
export const commandFeedback={
 begin(){const token=++sequence;if(!pending.size)failed=false;pending.add(token);draw('pending');return token},
 finish(token,success){if(!pending.delete(token))return;failed||=!success;draw(pending.size?'pending':failed?'error':'success')},
 error(){failed=true;if(!pending.size)draw('error')},
};
// Compatibility entry for validation/local failures. Never creates another popup.
export function showFeedback(){commandFeedback.error()}
