// Exact launcher composition and animation cadence; no procedural replacement art.
const base='assets/climate/';
export function climateArtwork(dashboard,seats){
 const images=new Map();let active=false,state={},raf=0,last=0,changedAt=0,settled=false;const reduced=matchMedia('(prefers-reduced-motion: reduce)');const fade={};
 function load(name){if(images.has(name))return images.get(name);const im=new Image();im.src=base+name+'.webp';images.set(name,im);im.onload=()=>{if(active)draw(performance.now())};return im}
 function image(c,name,x,y,w,h){const im=load(name);if(im.complete&&im.naturalWidth)c.drawImage(im,x,y,w,h)}
 function frame(c,name,index,size,x,y,w,h){const im=load(name+'atlas');if(im.complete&&im.naturalWidth)c.drawImage(im,index%10*size,Math.floor(index/10)*size,size,size,x,y,w,h)}
 function alpha(key,on,dt){const target=on?1:0;if(performance.now()-changedAt>=500){fade[key]=target;return target}fade[key]=(fade[key]??target)+(target-(fade[key]??target))*Math.min(1,dt/180);return fade[key]}
 function draw(now){const dt=Math.min(50,now-last||50);last=now;let c=dashboard.getContext('2d');c.clearRect(0,0,770,370);image(c,'climate-dark',0,0,770,370);c.globalAlpha=alpha('air',state.hvacOn===true,dt)*215/255;if(c.globalAlpha>.01){for(const [side,x,y] of [['left',85,90],['center',315,116],['right',525,88]])frame(c,'air-'+(state.hvacHeat?'heat':'cool')+'-face-'+side+'-',Math.floor(now/100)%75,160,x,y,160,160)}c.globalAlpha=1;
 c=seats.getContext('2d');c.clearRect(0,0,556,225);
 for(let side=0;side<2;side++){
  const s=side?'right':'left',owner=side?'passenger':'driver';c.save();c.translate(side*278-35,-29);c.scale(1.22,1.22);c.translate(75,27);c.beginPath();c.rect(side?0:-75,0,side?188:263,181);c.clip();c.scale(1.1,1.1);c.translate(side?-353:-210,-63);c.save();if(!side){c.beginPath();c.rect(0,0,353.6,237.6);c.clip()}
  image(c,'seat_dark_baked',0,0,633.6,237.6);
  for(const [key,kind] of [['Vent','vent'],['Heat','hot']]){c.globalAlpha=alpha(owner+key,state[owner+key]>0,dt);if(c.globalAlpha>.01)image(c,`seat_effect_${kind}_${s}`,0,0,633.6,237.6)}c.globalAlpha=1;c.restore();c.globalAlpha=state[owner+'Vent']>0?(fade[owner+'Vent']||0):0;if(c.globalAlpha>.01)frame(c,`seat_vent_${s}_`,Math.floor(now/50)%89,250,side?355.08:159.72,70.95,165,165);c.restore();
 }
 }
 function tick(t){if(!active)return;const moving=state.hvacOn===true||state.driverVent>0||state.passengerVent>0;if(t-last>=49&&((moving&&!reduced.matches)||!settled)){draw(t);settled=t-changedAt>=500;}raf=requestAnimationFrame(tick)}
 for(const name of ['climate-dark','seat_dark_baked'])load(name);
 return {update(v){if(JSON.stringify(state)!==JSON.stringify(v)) {changedAt=performance.now();settled=false;}state=v;if(active)draw(performance.now())},start(){if(active)return;active=true;raf=requestAnimationFrame(tick)},stop(){active=false;cancelAnimationFrame(raf)}};
}
