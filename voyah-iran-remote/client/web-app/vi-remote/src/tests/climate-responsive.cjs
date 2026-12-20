const {chromium}=require('playwright'),assert=require('assert'),fs=require('fs'),path=require('path');
const output=process.env.VI_RENDER_DIR||path.resolve(__dirname,'../../../../../../../work/remote-climate-20261124');fs.mkdirSync(output,{recursive:true});
(async()=>{const browser=await chromium.launch({executablePath:'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',headless:true});const p=await browser.newPage({viewport:{width:393,height:852},deviceScaleFactor:3,serviceWorkers:'block'});const errors=[];p.on('pageerror',e=>errors.push(e.message));
await p.route('**/app.js',async route=>{let body=fs.readFileSync(path.resolve(__dirname,'../app.js'),'utf8');body=body.replaceAll('send:m=>exchange(paired,paired.key,m)','send:m=>window.mockClimateSend(m)').replaceAll('isConnected:()=>socket.ws?.readyState===1','isConnected:()=>true');body+=`\nwindow.sent=[];window.testTimers={stopAt:0,startAt:0,waiting:false};window.mockClimateSend=async m=>{sent.push(m);if(m.action==='climate-timer'){if(m.command==='900:0'){testTimers.duration=m.parameters.duration;testTimers.waiting=!cache.values.hvacOn;testTimers.stopAt=testTimers.waiting?0:Date.now()+m.parameters.duration*60000}else{testTimers.startAt=m.startAt;testTimers.settings=m.parameters}}if(m.action==='climate-draft')testTimers.settings=m.parameters;if(m.action==='climate-start-now')testTimers.startAt=0;if(m.action==='climate-cancel'){testTimers[m.command==='900:0'?'stopAt':'startAt']=0;if(m.command==='900:0')testTimers.waiting=false}return {status:['climate-send','climate-start-now','start'].includes(m.action)?'accepted':'ok',control:{...testTimers}}};
window.patchClimate=v=>{Object.assign(cache.values,v);for(const k of Object.keys(cache.values))cache.fieldTimes[k]=Date.now();cache.observedAt=Date.now();render()};
setInterval(()=>{if(cache?.values)for(const k of Object.keys(cache.values))cache.fieldTimes[k]=Date.now()},500);
window.climateRender=async(mode='off')=>{const now=Date.now();const v={battery:76,windowFL:'closed',windowFR:'closed',windowRL:'closed',windowRR:'closed',sunroof:'closed',hvacOn:mode==='on',hvacCool:mode==='on',hvacTemperature:23.5,hvacDefrost:mode==='on',driverHeat:mode==='heat'?2:0,driverVent:mode==='on'?2:0,passengerHeat:mode==='heat'?2:0,passengerVent:mode==='on'?1:0,cabin:23,outside:18};cache={values:v,observedAt:now,fieldTimes:Object.fromEntries(Object.keys(v).map(k=>[k,now]))};page('vehicle');selectTab('climate');await climateUI.refresh();render();document.getElementById('updated').textContent='آنلاین';document.getElementById('dot').classList.add('online');};window.climateTick=()=>climateUI.render();window.climateRefresh=()=>climateUI.refresh();`;
await route.fulfill({contentType:"text/javascript",body})});
await p.goto(process.env.VI_REMOTE_TEST_URL||'http://127.0.0.1:18770',{waitUntil:'domcontentloaded'});await p.addStyleTag({content:':root{--safe-top:59px;--safe-bottom:34px}'});await p.evaluate(()=>climateRender());await p.evaluate(()=>document.fonts.ready);await p.waitForTimeout(1200);



const metrics=[];
for(const [device,width,height] of [['pro',393,852],['pro-max',430,932]]){
 await p.setViewportSize({width,height});
 for(const mode of ['c','x']){
  await p.evaluate(mode=>{testTimers={stopAt:0,startAt:0,waiting:false};patchClimate({climateMode:mode==='x'?'one-touch-x':'full',driverHeat:2,passengerHeat:2,hvacOn:false,hvacCool:false});},mode);
  await p.evaluate(()=>climateRefresh());await p.waitForTimeout(500);
  const before=await p.locator('[data-seat]').evaluateAll(es=>es.map(e=>{const r=e.getBoundingClientRect();return {x:r.x,y:r.y,width:r.width}}));
  await p.screenshot({path:output+'/'+mode+'-'+device+'.png'});
  await p.evaluate(mode=>{testTimers={stopAt:0,startAt:Date.now()+3600000,settings:{...(mode==='x'?{heat:1}:{temperature:23.5}),driverHeat:2,driverVent:0,passengerHeat:2,passengerVent:0}}},mode);
  await p.evaluate(()=>climateRefresh());await p.waitForTimeout(650);
  const after=await p.locator('[data-seat]').evaluateAll(es=>es.map(e=>{const r=e.getBoundingClientRect();return {x:r.x,y:r.y,width:r.width}}));
  assert.deepEqual(after,before,'seat controls moved with schedule');
  await p.screenshot({path:output+'/'+mode+'-scheduled-'+device+'.png'});
  for(const seat of ['driverVent','passengerVent'])assert.equal(await p.locator('[data-seat='+seat+']').isHidden(),mode==='x');
  metrics.push(await p.evaluate(({mode,device})=>{const rect=s=>{const r=document.querySelector(s).getBoundingClientRect();return {width:r.width,height:r.height,top:r.top,bottom:r.bottom}};return {mode,device,cabin:rect('.climate-cabin'),button:rect('#climateShortcuts button'),shortcuts:rect('#climateShortcuts'),tabs:rect('.bottom-tabs'),header:rect('#vehicle>header'),seat:rect('.climate-seats'),title:rect('#climateTitle'),connection:rect('.connection'),overflow:document.documentElement.scrollWidth>innerWidth}},{mode,device}));
 }
}
for(const m of metrics){assert(!m.overflow);assert(Math.abs(m.cabin.width/m.cabin.height-369/160)<.01);assert(Math.abs(m.button.width/m.button.height-339/280)<.01);assert(m.shortcuts.bottom<=m.tabs.top,'shortcuts overlap tabs');const unit=m.cabin.width/369;assert(Math.abs((m.tabs.top-m.shortcuts.bottom)/unit-11.5)<.1,'dock gap scale');assert(Math.abs((m.shortcuts.top-m.seat.bottom)/unit-5.5)<.3,'seat gap scale')}
fs.writeFileSync(output+'/metrics.json',JSON.stringify(metrics,null,2));assert.deepEqual(errors,[]);await browser.close();console.log('PASS responsive C/X and stable seat positions');
})().catch(e=>{console.error(e);process.exit(1)});
