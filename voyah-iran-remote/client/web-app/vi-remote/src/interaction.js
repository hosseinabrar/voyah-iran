// Browsers can carry :focus-visible from an auto-focused dialog back to its
// touch trigger. Track actual input instead of blurring controls (which breaks
// dialogs, text entry, assistive navigation and the scroll wheels).
const root=document.documentElement;
root.dataset.input='pointer';
document.addEventListener('pointerdown',()=>{root.dataset.input='pointer'}, {capture:true,passive:true});
document.addEventListener('keydown',event=>{
 if(event.metaKey||event.ctrlKey||event.altKey)return;
 if(['Tab','Enter',' ','Escape','ArrowUp','ArrowDown','ArrowLeft','ArrowRight','Home','End','PageUp','PageDown'].includes(event.key))root.dataset.input='keyboard';
},true);
