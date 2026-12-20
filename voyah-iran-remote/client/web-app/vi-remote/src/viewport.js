const root=document.getElementById('vehicle'),frame=document.createElement('div');
frame.className='page-frame';root.querySelector('header').after(frame);
const panels=['telemetry','batteryPanel','securityPanel','messagesPanel','controlsPanel','climatePanel','morePanel'].map(id=>document.getElementById(id));
for(const panel of panels)frame.append(panel);
let queued=false,fontsReady=false;
// Align visible Persian glyphs, not unequal heading/status line boxes.
// Text metrics only: no generated artwork or rasterized text.
const textMeasure=document.createElement('canvas').getContext('2d');
function inkOffset(el,text=el.textContent){
 const c=getComputedStyle(el);textMeasure.font=`${c.fontWeight} ${c.fontSize} ${c.fontFamily}`;
 const m=textMeasure.measureText(text);
 const line=parseFloat(c.lineHeight)||parseFloat(c.fontSize)*1.5;
 return (line-m.fontBoundingBoxAscent-m.fontBoundingBoxDescent)/2+m.fontBoundingBoxAscent-m.actualBoundingBoxAscent;
}
function alignStatusText(status){
 // The circle is the fixed anchor; only non-online text receives an ink correction.
 if(status.textContent==='آنلاین')return;
 const c=getComputedStyle(status);textMeasure.font=`${c.fontWeight} ${c.fontSize} ${c.fontFamily}`;
 const m=textMeasure.measureText(status.textContent),box=document.getElementById('dot').getBoundingClientRect();
 const center=status.getBoundingClientRect().top+inkOffset(status)+(m.actualBoundingBoxAscent+m.actualBoundingBoxDescent)/2;
 const base=new DOMMatrixReadOnly(c.transform).m42,shift=base+box.top+box.height/2-center;
 if(Number.isFinite(shift))status.style.transform=`translateY(${shift}px)`;
}
function alignHeader(){
 if(!fontsReady)return;
 const header=root.querySelector('header'),title=[...header.querySelectorAll('h1')].find(el=>!el.hidden);
 const connection=header.querySelector('.connection'),status=document.getElementById('updated');
 // Battery's approved header position is the permanent anchor, even while hidden.
 const battery=document.getElementById('batteryTitle');
 const target=header.getBoundingClientRect().top+parseFloat(getComputedStyle(header).paddingTop)+inkOffset(battery,'تهویه');
 if(title){
  const previous=parseFloat(title.style.getPropertyValue('--heading-ink-shift'))||0;
  title.style.setProperty('--heading-ink-shift',(previous+target-title.getBoundingClientRect().top-inkOffset(title))+'px');
 }else{
  const group=document.getElementById('vehicleState'),lock=document.getElementById('lock');
  const previous=parseFloat(group.style.top)||0;
  group.style.position='relative';
  group.style.top=(previous+target-lock.getBoundingClientRect().top-inkOffset(lock)*.9)+'px';
 }
 status.style.removeProperty('transform');
 const previous=parseFloat(connection.style.getPropertyValue('--connection-ink-shift'))||0;
 const shift=previous+target-status.getBoundingClientRect().top-inkOffset(status,'آنلاین');
 if(Number.isFinite(shift))connection.style.setProperty('--connection-ink-shift',shift+'px');
 alignStatusText(status);
}
function fit(){queued=false;const h=frame.clientHeight;if(!h||root.hidden)return;
 const dockGap=document.querySelector('.bottom-tabs').getBoundingClientRect().top-frame.getBoundingClientRect().bottom;
 frame.style.setProperty('--nav-frame-gap',`${dockGap}px`);
 const scene=document.querySelector('.car-scene');
 document.querySelector('.car-stage').style.setProperty('--stage-scale',String(Math.min(1,scene.clientHeight/450,frame.clientWidth/390)));
 for(const panel of panels.slice(1)){if(panel.hidden||['climatePanel','securityPanel','messagesPanel'].includes(panel.id))continue;const scale=Math.min(1,h/Math.max(1,panel.scrollHeight));panel.style.setProperty('--panel-scale',String(scale));}
 alignHeader();
 if(fontsReady)root.setAttribute('data-layout-ready','');
}
function schedule(){if(!queued){queued=true;requestAnimationFrame(fit)}}
function viewport(){document.documentElement.style.setProperty('--app-height',`${window.visualViewport?.height||innerHeight}px`);schedule()}
new ResizeObserver(schedule).observe(frame);
for(const panel of panels)new ResizeObserver(schedule).observe(panel);
new MutationObserver(schedule).observe(root,{subtree:true,attributes:true,attributeFilter:['hidden','class'],childList:true,characterData:true});
window.visualViewport?.addEventListener('resize',viewport);window.addEventListener('resize',viewport);document.fonts.ready.then(()=>{fontsReady=true;schedule()});viewport();
