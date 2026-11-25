// Launcher wheel geometry: 56-unit steps, baseline 171, 32..48.3 type,
// 46% fractional digits; use remote-supported 17.5..32.5 range.
export function temperatureWheel(canvas,commit){
 canvas.width=348;canvas.height=465;
 const ctx=canvas.getContext('2d');ctx.setTransform(3,0,0,3,0,0);let position=null,confirmed=null,drag=null,frame=0,timer=0;
 const clamp=n=>Math.max(0,Math.min(30,n));
 function draw(){ctx.direction='ltr';ctx.textAlign='left';ctx.textBaseline='alphabetic';ctx.clearRect(0,0,116,155);ctx.fillStyle='#fff';ctx.font='24.8px LauncherClimate';ctx.fillText('℃',position==null?67:79,96);
  if(position==null){ctx.font='48.3px LauncherClimate';ctx.fillText('—',3,96);return}
  ctx.save();ctx.beginPath();ctx.rect(0,0,79,155);ctx.clip();
  for(let i=0;i<=30;i++){const d=position-i;if(Math.abs(d)>1.6)continue;const e=Math.max(0,1-Math.abs(d)),size=32+16.3*e,v=17.5+i*.5;const c=[116,119,122].map(n=>Math.round(n+(255-n)*e));ctx.fillStyle=`rgb(${c.join(',')})`;ctx.font=`${size}px LauncherClimate`;const whole=String(Math.floor(v));ctx.fillText(whole,3,96+d*56);const x=3+ctx.measureText(whole).width;ctx.font=`${size*.46}px LauncherClimate`;ctx.fillText(v%1?'.5':'.0',x,96+d*56)}
  ctx.restore();
  canvas.setAttribute('aria-valuenow',String(17.5+Math.round(position)*.5));
 }
 function finish(target){cancelAnimationFrame(frame);const from=position,to=clamp(Math.round(target)),start=performance.now();function tick(t){const p=Math.min(1,(t-start)/180);position=from+(to-from)*(1-(1-p)**3);draw();if(p<1)frame=requestAnimationFrame(tick);else{frame=0;if(17.5+to*.5!==confirmed)commit(17.5+to*.5)}}frame=requestAnimationFrame(tick)}
 canvas.onpointerdown=e=>{if(position==null)return;clearTimeout(timer);cancelAnimationFrame(frame);frame=0;canvas.setPointerCapture(e.pointerId);drag={y:e.clientY,start:position,last:e.clientY,time:performance.now(),speed:0}};
 canvas.onpointermove=e=>{if(!drag)return;const now=performance.now();drag.speed=(e.clientY-drag.last)/Math.max(1,now-drag.time);drag.last=e.clientY;drag.time=now;position=clamp(drag.start+(e.clientY-drag.y)*155/canvas.clientHeight/56);draw()};
 canvas.onpointerup=e=>{if(!drag)return;const moved=Math.abs(e.clientY-drag.y)>3,y=(e.clientY-canvas.getBoundingClientRect().top)*155/canvas.clientHeight;const momentum=performance.now()-drag.time<100?drag.speed*90*155/canvas.clientHeight/56:0;const target=moved?position+momentum:position+(y<55?1:y>110?-1:0);drag=null;finish(target)};
 function cancel(){drag=null;clearTimeout(timer);cancelAnimationFrame(frame);frame=0;position=confirmed==null?null:(confirmed-17.5)/.5;draw()}
 canvas.onpointercancel=cancel;
 canvas.addEventListener('wheel',e=>{e.preventDefault();if(position==null)return;cancelAnimationFrame(frame);frame=0;position=clamp(position-e.deltaY/56);draw();clearTimeout(timer);timer=setTimeout(()=>{timer=0;finish(position)},150)},{passive:false});
 canvas.onkeydown=e=>{if(!['ArrowUp','ArrowDown','Home','End'].includes(e.key)||position==null)return;e.preventDefault();finish(e.key==='Home'?0:e.key==='End'?30:position+(e.key==='ArrowUp'?1:-1))};
 document.fonts.load('48.3px LauncherClimate').then(draw);
 return {sync(value){confirmed=typeof value==='number'?value:null;if(!drag&&!frame&&!timer){position=confirmed==null?null:clamp((confirmed-17.5)/.5);draw()}},cancel};
}
