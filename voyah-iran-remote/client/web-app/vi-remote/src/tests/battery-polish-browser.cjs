const {chromium}=require('playwright');const assert=require('assert');const fs=require('fs'),path=require('path');const output=process.env.VI_RENDER_DIR||path.resolve(__dirname,'../../../../../../../work/remote-home-actions-20261123');fs.mkdirSync(output,{recursive:true});
(async()=>{const b=await chromium.launch({executablePath:'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',headless:true});const p=await b.newPage({viewport:{width:393,height:852},deviceScaleFactor:3,serviceWorkers:'block'});let errors=[];p.on('pageerror',e=>errors.push(e.message));
await p.route('**/app.js',async r=>{const response=await r.fetch();let body=await response.text();body=body.replace('isConnected:()=>socket.ws?.readyState===1,send:m=>exchange(paired,paired.key,m)','isConnected:()=>true,send:m=>window.mockSend(m)');body=body.replace("getSnapshot:()=>cache,send:m=>exchange(paired,paired.key,m),refresh,onExpired","getSnapshot:()=>cache,send:m=>window.mockSend(m),refresh:async()=>{},onExpired");body+=`\nwindow.sent=[];window.mockSend=async m=>{window.sent.push(m);return {status:'accepted',control:{job:{id:'mock-job',command:m.command||'10:0',updatedAt:Date.now(),status:m.action==='start'?'running':'confirmed'}}}};
window.pollHome=()=>homeShortcuts.refresh();
window.renderConcept=(power='sleep',age=0)=>{const now=Date.now()-age;const values={locked:true,power,battery:76,fuel:100,batteryRange:167,fuelRange:586,cabin:23,outside:18,lights:true,trunk:false,hood:false,sunroof:'closed',windowFL:'closed',windowFR:'closed',windowRL:'closed',windowRR:'closed'};for(const s of ['FL','FR','RL','RR']){values['tire'+s+'Psi']=38;values['tire'+s+'C']=15;}values.homeAvailability={observedAt:now,commands:Object.fromEntries(['5:1','1:2','10:0','10:1','11:1','11:0','8:2','8:0','9:2','9:0','56:0'].map(id=>[id,{available:!(power==='on'&&['5:1','1:2','56:0'].includes(id)),reason:'power_mode'}]))};cache={values,observedAt:now,fieldTimes:Object.fromEntries(Object.keys(values).map(k=>[k,now]))};page('vehicle');render();document.getElementById('updated').textContent='آنلاین';document.getElementById('dot').classList.add('online');};`;
body+='\nwindow.updateHomeMock=patch=>{Object.assign(cache.values,patch);cache.observedAt=Date.now();for(const k of Object.keys(cache.values))cache.fieldTimes[k]=Date.now();render()};';await r.fulfill({response,body})});await p.goto(process.env.VI_REMOTE_TEST_URL||'http://127.0.0.1:18770');await p.evaluate(()=>window.renderConcept());await p.addStyleTag({content:'body{padding-top:59px}#vehicle{height:calc(var(--app-height) - 59px);padding-bottom:106px}.bottom-tabs{height:96px;padding-bottom:39px}'});await p.evaluate(()=>document.fonts.ready);


const base={chargeAcState:0,chargeDcState:0,chargeBmsState:1,battery:68,charging:false,chargeConnected:false,chargeComplete:false,chargeWaiting:false,chargeLimit:80,chargeScheduled:false,chargeStart:'23:00',chargeEnd:'07:00',batteryVoltage:356,batteryCurrent:20.2,batteryTemperature:28,batteryHealth:96,auxVoltage:12.7,auxSOC:82,chargePowerKW:7.2,chargeRemainingMinutes:80,chargeLimitControl:true,chargeScheduleControl:true};
await p.evaluate(v=>updateHomeMock(v),base);await p.locator('[data-page=battery]').click();
for(const [name,patch,cells,color,pulse] of [
 ['charging',{charging:true,chargeConnected:true,chargeAcState:3},3,'green',true],
 ['dc-charging',{charging:true,chargeConnected:true,chargeDcState:3},3,'green',true],
 ['preheat',{chargeConnected:true,chargeBmsState:9},3,'green',false],
 ['disconnected',{},3,'green',false],
 ['low',{battery:20},1,'red',false],
 ['low-charging',{battery:20,charging:true,chargeConnected:true,chargeAcState:3},1,'red',true],
 ['waiting',{chargeConnected:true,chargeWaiting:true,chargeScheduled:true,chargeNextStartAt:Date.now()+80*60000},3,'green',false],
 ['complete',{battery:100,chargeConnected:true,chargeComplete:true},4,'green',false],
 ['regeneration',{charging:true,chargeConnected:false},3,'green',false]
]){
 await p.evaluate(v=>updateHomeMock(v),{...base,...patch});await p.waitForTimeout(400);
 const connected=patch.chargeConnected===true;
 const limitBlocked=false;
 const scheduleBlocked=patch.chargeAcState===3||patch.chargeDcState===3||patch.chargeBmsState===9;
 assert.equal(await p.locator('#chargeLimitInput').isDisabled(),limitBlocked,name);
 assert.equal(await p.locator('#scheduleToggle').isDisabled(),scheduleBlocked,name);
 assert.equal(await p.locator('#editSchedule').isDisabled(),scheduleBlocked,name);
 if(limitBlocked)assert.equal(await p.locator('#chargeLimitInput').evaluate(e=>getComputedStyle(e).opacity),'0.5');
 if(scheduleBlocked)assert.equal(await p.locator('#editSchedule').evaluate(e=>getComputedStyle(e).opacity),'0.5');
 assert.equal(await p.locator('.battery-cells .filled').count(),cells);
 assert.equal(await p.locator('#batteryArtwork').getAttribute('data-color'),color);
 assert.equal(await p.locator('.battery-cells .charging-cell').count(),pulse?1:0);
 assert.equal(await p.locator('.battery-art-bolt').isVisible(),pulse);
 assert.equal(await p.locator('.battery-art-bolt').evaluate(e=>getComputedStyle(e).animationName),'none');
 assert.equal(await p.locator('#batteryChargeState').evaluate(e=>getComputedStyle(e).animationName),'none');
 await p.evaluate(()=>{document.getAnimations().forEach(a=>{a.pause();a.currentTime=0});document.getElementById('updated').textContent='آنلاین'});
 await p.screenshot({path:output+'/'+name+'.png'});
}
await p.evaluate(v=>updateHomeMock(v),base);await p.locator('#editSchedule').click();await p.waitForTimeout(300);
assert.equal(await p.locator('#scheduleDialog .number-wheel').count(),4);
await p.screenshot({path:output+'/schedule.png'});
await p.locator('#scheduleStartHour').press('Home');await p.locator('#scheduleStartMinute').press('End');await p.locator('#scheduleEndHour').press('End');await p.locator('#scheduleEndMinute').press('Home');
// OEM charging-state transition while the dialog is open blocks submission.
await p.evaluate(()=>updateHomeMock({chargeConnected:true,charging:true,chargeAcState:3}));
assert(await p.locator('#scheduleSave').isDisabled());
await p.evaluate(()=>document.getElementById('scheduleSave').click());
assert.equal(await p.evaluate(()=>sent.length),0);
await p.evaluate(()=>updateHomeMock({chargeConnected:false,charging:false,chargeAcState:0}));
await p.locator('#scheduleSave').click();
assert.deepEqual(await p.evaluate(()=>sent.at(-1)),{kind:'battery-command',action:'schedule',enabled:true,start:'00:59',end:'23:00'});
assert(await p.locator('#chargeLimitInput').isDisabled());
await p.waitForTimeout(2600);
assert.equal(await p.locator('#chargeLimitInput').isDisabled(),false);
await p.evaluate(()=>updateHomeMock({charging:true,chargeConnected:true,chargeAcState:3}));
await p.locator('#chargeLimitInput').fill('85');
assert.equal(await p.locator('#applyChargeLimit').isDisabled(),false);
await p.locator('#applyChargeLimit').click();
assert.deepEqual(await p.evaluate(()=>sent.at(-1)),{kind:'battery-command',action:'limit',percent:85});
assert.deepEqual(errors,[]);console.log('PASS 7 battery states, connected-only animation on top filled cell, fixed bolt, 4 wheel boundaries and schedule payload; browser errors empty');await b.close()})().catch(e=>{console.error(e);process.exit(1)});
