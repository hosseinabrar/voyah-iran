// Shared bounded, half-row-emphasis picker using the launcher's 56px cadence.
export function numberWheel(element,{min,max,step=1,value=min,pad=false}){
 const count=Math.round((max-min)/step)+1;let selected=value;
 element.tabIndex=0;element.setAttribute('role','spinbutton');element.setAttribute('aria-valuemin',min);element.setAttribute('aria-valuemax',max);
 const items=Array.from({length:count},(_,i)=>{const item=document.createElement('span');item.textContent=pad?String(min+i*step).padStart(2,'0'):String(min+i*step);item.setAttribute('aria-hidden','true');element.append(item);return item});
 // Read the CSS row height: responsive cards do not use a fixed 56px row.
 const row=()=>parseFloat(getComputedStyle(items[0]).height)||56;
 const index=()=>Math.max(0,Math.min(count-1,Math.round(element.scrollTop/row())));
 function paint(){const p=element.scrollTop/row();items.forEach((item,i)=>{const e=Math.max(0,1-Math.abs(p-i));item.style.fontSize=(32+16.3*e)+'px';item.style.color=`rgb(${[116,119,122].map(n=>Math.round(n+(255-n)*e)).join(',')})`});selected=min+index()*step;element.setAttribute('aria-valuenow',selected)}
 function set(n){selected=Math.max(min,Math.min(max,min+Math.round((n-min)/step)*step));element.scrollTop=(selected-min)/step*row();paint()}
 element.addEventListener('scroll',paint,{passive:true});
 element.addEventListener('keydown',e=>{if(!['ArrowUp','ArrowDown','Home','End','PageUp','PageDown'].includes(e.key))return;e.preventDefault();const n=e.key==='Home'?min:e.key==='End'?max:selected+step*({ArrowUp:-1,ArrowDown:1,PageUp:-5,PageDown:5}[e.key]);set(n)});
 element.addEventListener('click',e=>{const i=items.indexOf(e.target);if(i>=0){element.scrollTo({top:i*row(),behavior:matchMedia('(prefers-reduced-motion: reduce)').matches?'instant':'smooth'})}});
 return {set,get value(){return min+index()*step},focus(){element.focus()}};
}
