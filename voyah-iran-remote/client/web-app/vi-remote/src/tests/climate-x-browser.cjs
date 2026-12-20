const {chromium}=require('playwright'),assert=require('assert'),fs=require('fs'),path=require('path');
const output=process.env.VI_RENDER_DIR||path.resolve(__dirname,'../../../../../../../work/remote-climate-20261124');fs.mkdirSync(output,{recursive:true});
(async()=>{const browser=await chromium.launch({executablePath:'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',headless:true});const p=await browser.newPage({viewport:{width:393,height:852},deviceScaleFactor:3,serviceWorkers:'block'});const errors=[];p.on('pageerror',e=>errors.push(e.message));
await p.route('**/app.js',async route=>{let body=fs.readFileSync(path.resolve(__dirname,'../app.js'),'utf8');body=body.replaceAll('send:m=>exchange(paired,paired.key,m)','send:m=>window.mockClimateSend(m)').replaceAll('isConnected:()=>socket.ws?.readyState===1','isConnected:()=>true');body=body.replaceAll('send:m=>commands.execute(m)','send:m=>window.mockClimateSend(m)');body+=`\nwindow.testSelectTab=selectTab;window.testOnline=()=>{lastCarReply=Date.now();connection()};window.sent=[];window.testTimers={stopAt:0,startAt:0,waiting:false};window.mockClimateSend=async m=>{sent.push(m);if(m.action==='climate-timer'){if(m.command==='900:0'){testTimers.duration=m.parameters.duration;testTimers.waiting=!cache.values.hvacOn;testTimers.stopAt=testTimers.waiting?0:Date.now()+m.parameters.duration*60000}else{testTimers.startAt=m.startAt;testTimers.settings=m.parameters}}if(m.action==='climate-draft')testTimers.settings=m.parameters;if(m.action==='climate-start-now')testTimers.startAt=0;if(m.action==='climate-cancel'){testTimers[m.command==='900:0'?'stopAt':'startAt']=0;if(m.command==='900:0')testTimers.waiting=false}return {status:['climate-send','climate-start-now','start'].includes(m.action)?'accepted':'ok',control:{...testTimers}}};
window.patchClimate=v=>{Object.assign(cache.values,v);for(const k of Object.keys(cache.values))cache.fieldTimes[k]=Date.now();cache.observedAt=Date.now();render()};
setInterval(()=>{if(cache?.values)for(const k of Object.keys(cache.values))cache.fieldTimes[k]=Date.now()},500);
window.climateRender=async(mode='off')=>{const now=Date.now();const v={battery:76,windowFL:'closed',windowFR:'closed',windowRL:'closed',windowRR:'closed',sunroof:'closed',hvacOn:mode==='on',hvacCool:mode==='on',hvacTemperature:23.5,hvacDefrost:mode==='on',driverHeat:mode==='heat'?2:0,driverVent:mode==='on'?2:0,passengerHeat:mode==='heat'?2:0,passengerVent:mode==='on'?1:0,cabin:23,outside:18};cache={values:v,observedAt:now,fieldTimes:Object.fromEntries(Object.keys(v).map(k=>[k,now]))};page('vehicle');selectTab('climate');await climateUI.refresh();render();document.getElementById('updated').textContent='آنلاین';document.getElementById('dot').classList.add('online');};window.climateTick=()=>climateUI.render();window.climateRefresh=()=>climateUI.refresh();`;
await route.fulfill({contentType:"text/javascript",body})});
await p.goto(process.env.VI_REMOTE_TEST_URL||'http://127.0.0.1:18770',{waitUntil:'domcontentloaded'});await p.addStyleTag({content:'body{padding-top:59px}#vehicle{height:calc(var(--app-height) - 59px);padding-bottom:106px}.bottom-tabs{height:96px;padding-bottom:34px}:root{--safe-top:59px;--safe-bottom:34px}'});await p.waitForFunction(()=>typeof window.climateRender==="function");await p.evaluate(()=>climateRender());await p.evaluate(()=>document.fonts.ready);await p.waitForTimeout(1200);





await p.evaluate(()=>{setInterval(testOnline,500);testOnline();});
for(const mode of ['c','x']){
 await p.evaluate(mode=>patchClimate({climateMode:mode==='x'?'one-touch-x':'full',hvacOn:false,hvacCool:false,hvacHeat:false,driverHeat:0,driverVent:0,passengerHeat:0,passengerVent:0}),mode);
 await p.locator('#climateHeatX').click();
 let req=await p.evaluate(()=>sent.filter(r=>r.action==='climate-send').at(-1));assert.equal(req.command,'900:1');assert.equal(mode==='x'?req.parameters.heat:req.parameters.temperature,mode==='x'?1:28);
 await p.evaluate(()=>patchClimate({hvacOn:true,hvacHeat:true,hvacCool:false}));await p.locator('#climateHeatX').click();req=await p.evaluate(()=>sent.filter(r=>r.action==='climate-send').at(-1));assert.equal(req.command,'900:0');
 for(const state of ['off','heat','cool','scheduled']){
 await p.evaluate(({state,mode})=>{testTimers={stopAt:0,startAt:state==='scheduled'?Date.now()+3600000:0,settings:{...(mode==='x'?{heat:1}:{temperature:28}),driverHeat:0,driverVent:0,passengerHeat:0,passengerVent:0}};patchClimate({hvacOn:state==='heat'||state==='cool',hvacHeat:state==='heat',hvacCool:state==='cool'});}, {state,mode});await p.evaluate(()=>climateRefresh());await p.waitForTimeout(700);
 assert.equal(await p.locator('#climateScheduleBadge').isVisible(),state==='scheduled');
 const bounds=await p.evaluate(()=>{const heat=document.getElementById('climateHeatX').getBoundingClientRect(),cool=document.getElementById('climateCoolX').getBoundingClientRect(),card=document.querySelector('.climate-cabin').getBoundingClientRect();return {left:cool.left-card.left,right:card.right-heat.right}});assert(Math.abs(bounds.left-bounds.right)<.1,'mode margins must mirror');
 if(mode==='c'){
 await p.screenshot({path:output+'/'+state+'.png'});
 if(state==='heat'||state==='scheduled'){
  assert(await p.locator('#climateDefrost').isVisible());
  const before=await p.evaluate(()=>sent.length);
  await p.locator('#climateDefrost').click();
  const request=await p.evaluate(()=>sent.at(-1));
  assert.equal(request.action,state==='scheduled'?'climate-draft':'climate-send');
  if(state==='scheduled')assert.equal(request.parameters.defrost,1);else assert.equal(request.command,'900:4');
  await p.evaluate(()=>patchClimate({hvacDefrost:true}));await p.waitForTimeout(200);
  await p.screenshot({path:output+'/'+state+'-defrost.png'});
  await p.evaluate(()=>patchClimate({hvacDefrost:false}));
 }
 }else assert.equal(await p.locator('#climateDefrost').isVisible(),false);
 }
 const sentBefore=await p.evaluate(()=>sent.filter(m=>m.action==='climate-send').length);
 await p.locator('#climateCoolX').click();await p.waitForTimeout(4200);
 assert.equal(await p.evaluate(()=>sent.filter(m=>m.action==='climate-send').length),sentBefore);
 const draft=await p.evaluate(()=>sent.filter(m=>m.action==='climate-draft').at(-1));assert.equal(mode==='x'?draft.parameters.heat:draft.parameters.temperature,mode==='x'?0:24);
 await p.evaluate(()=>{testTimers={stopAt:0,startAt:0}});await p.evaluate(()=>climateRefresh());
}
assert.deepEqual(errors,[]);await browser.close();console.log('PASS shared C/X selector, start/stop commands, schedule badges and renders');
})().catch(e=>{console.error(e);process.exit(1)});
