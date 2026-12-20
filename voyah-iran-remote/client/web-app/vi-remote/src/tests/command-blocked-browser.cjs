const {chromium}=require('playwright'),assert=require('assert/strict'),fs=require('fs'),path=require('path');
const output=path.resolve(__dirname,'../../../../../../../work/remote-command-blocked-20261205');fs.mkdirSync(output,{recursive:true});
(async()=>{
const browser=await chromium.launch({executablePath:'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',headless:true});
const p=await browser.newPage({viewport:{width:393,height:852},deviceScaleFactor:3,serviceWorkers:'block'});const errors=[];p.on('pageerror',e=>{errors.push(e.message);console.error(e.message)});
await p.route('**/app.js',async route=>{
let body=fs.readFileSync(path.resolve(__dirname,'../app.js'),'utf8').replaceAll('send:m=>exchange(paired,paired.key,m)','send:m=>window.mockSend(m)').replaceAll('isConnected:()=>socket.ws?.readyState===1','isConnected:()=>true');
body+=`\nwindow.sent=[];window.mockSend=async m=>{sent.push(m);return {status:'confirmed',control:{}}};
window.fixture=async(tab='vehicle',battery=14.9)=>{const now=Date.now();lastCarReply=now;
const values={locked:true,power:'on',battery,fuel:76,batteryRange:141,fuelRange:346,cabin:23,outside:18,trunk:false,hood:false,sunroof:'closed',windowFL:'closed',windowFR:'closed',windowRL:'closed',windowRR:'closed',hvacOn:false,hvacCool:false,hvacHeat:false,hvacDefrost:false,driverHeat:0,driverVent:0,passengerHeat:0,passengerVent:0,climateMode:'full'};
values.homeAvailability={observedAt:now,commands:Object.fromEntries(['5:1','1:2','10:0','10:1','11:1','11:0','8:2','8:0','9:2','9:0','56:0'].map(id=>[id,{available:id!=='11:1',reason:id==='11:1'?'park_required':''}]))};
cache={values,observedAt:now,fieldTimes:Object.fromEntries(Object.keys(values).map(k=>[k,now]))};page('vehicle');selectTab(tab);render();};
setInterval(()=>{lastCarReply=Date.now();if(cache?.values){cache.observedAt=Date.now();for(const k of Object.keys(cache.values))cache.fieldTimes[k]=Date.now();cache.values.homeAvailability.observedAt=Date.now()}},500);`;
await route.fulfill({contentType:'text/javascript',body});});
await p.goto(process.env.VI_REMOTE_TEST_URL||'http://127.0.0.1:18770',{waitUntil:'domcontentloaded'});
await p.waitForFunction(()=>typeof window.fixture==='function');await p.evaluate(()=>fixture());await p.addStyleTag({content:':root{--safe-top:59px;--safe-bottom:34px}'});await p.evaluate(()=>document.fonts.ready);
await p.locator('#telemetry .home-shortcut').nth(4).click({force:true});await p.waitForTimeout(250);
assert.match(await p.locator('#commandBlockedMessage').textContent(),/P/);assert.equal(await p.locator('#commandBlocked button').count(),1);assert.equal(await p.locator('#commandBlocked button').textContent(),'فهمیدم');assert.equal(await p.evaluate(()=>sent.filter(x=>x.action==='start').length),0);
await p.screenshot({path:output+'/trunk-park.png'});await p.locator('#commandBlocked button').click();await p.waitForTimeout(180);assert.equal(await p.locator('#commandBlocked').evaluate(d=>d.open),false);
await p.evaluate(()=>fixture('climate',14.9));await p.locator('#climateHeatX').click();await p.waitForTimeout(250);assert.match(await p.locator('#commandBlockedMessage').textContent(),/۱۵/);assert.equal(await p.evaluate(()=>sent.filter(x=>x.action==='climate-send').length),0);await p.screenshot({path:output+'/battery-low.png'});
await p.locator('#commandBlocked button').click();await p.waitForTimeout(180);await p.evaluate(()=>fixture('climate',15));await p.locator('#climateHeatX').click();assert.equal(await p.evaluate(()=>sent.filter(x=>x.action==='climate-send').length),1);
await p.evaluate(async()=>{const {createCommandState}=await import('./command-state.js');const {commandFeedback}=await import('./feedback.js');const c=createCommandState({send:async()=>({status:'accepted',control:{job:{status:'state_blocked',reason:'park_required'}}}),getSnapshot:()=>({values:{trunk:false}}),onChange:()=>{},notify:commandFeedback});try{await c.execute({kind:'vehicle-command',action:'start',command:'11:1'})}catch{}if(c.snapshot().values.trunk!==false)throw Error('rollback failed')});
await p.waitForTimeout(250);assert.match(await p.locator('#commandBlockedMessage').textContent(),/P/);assert.equal(await p.locator('#commandBlocked').count(),1);await p.keyboard.press('Escape');await p.waitForTimeout(180);assert.equal(await p.locator('#commandBlocked').evaluate(d=>d.open),false);
assert.deepEqual(errors,[]);console.log('PASS blocked click no send, single button/dismiss, 14.9 denied/15 allowed, server reason and rollback');await browser.close();
})().catch(e=>{console.error(e);process.exit(1)});
