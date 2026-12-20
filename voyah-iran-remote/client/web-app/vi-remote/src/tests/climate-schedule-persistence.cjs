const {chromium}=require('playwright'),assert=require('node:assert/strict');
(async()=>{
 const browser=await chromium.launch({executablePath:'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',headless:true});
 const page=await browser.newPage({serviceWorkers:'block'});
 await page.route('**/entry-lock.js',r=>r.fulfill({contentType:'text/javascript',body:''}));
 const url=process.env.VI_REMOTE_TEST_URL||'http://127.0.0.1:8873/client/web-app/vi-remote/src/';
 async function boot(mode,reset){
  await page.goto(url);await page.evaluate(async({mode,reset})=>{
   const {setupClimate}=await import('./climate.js');
   if(reset)sessionStorage.setItem('test-plan',JSON.stringify({startAt:Date.now()+120000,settings:{...(mode==='x'?{heat:0}:{temperature:24,defrost:0}),driverHeat:0,driverVent:0,passengerHeat:0,passengerVent:0}}));
   window.requests=[];window.hold=false;window.releaseSave=null;
   const v={climateMode:mode==='x'?'one-touch-x':'full',hvacOn:false,hvacCool:false,battery:80,driverHeat:0,driverVent:0,passengerHeat:0,passengerVent:0,hvacDefrost:false};
   window.ui=setupClimate({getSnapshot:()=>({values:v,fieldTimes:Object.fromEntries(Object.keys(v).map(k=>[k,Date.now()]))}),isConnected:()=>true,send:async m=>{
    requests.push(m);if(m.action==='climate-draft'){
     if(hold)await new Promise(r=>releaseSave=r);
     const plan=JSON.parse(sessionStorage.getItem('test-plan'));plan.settings=m.parameters;sessionStorage.setItem('test-plan',JSON.stringify(plan));
    }
    return {status:'ok',control:JSON.parse(sessionStorage.getItem('test-plan'))};
   }});ui.enter();await ui.refresh();
  },{mode,reset});
 }
 for(const mode of ['c','x']){
  await boot(mode,true);
  await page.evaluate(()=>document.getElementById('climateHeatX').click());
  // No four-second wait: acknowledgement is durable before closing/reopening.
  assert.equal(await page.evaluate(()=>requests.filter(m=>m.action==='climate-draft').length),1);
  assert.equal(await page.evaluate(()=>requests.some(m=>m.action==='climate-send')),false);
  await boot(mode,false);
  assert.equal(await page.locator('#climateHeatX').getAttribute('aria-pressed'),'true');
  // A slow first save must not overwrite a later choice.
  await page.evaluate(()=>{hold=true;document.getElementById('climateCoolX').click();document.getElementById('climateHeatX').click();hold=false;releaseSave()});
  await page.waitForFunction(()=>requests.filter(m=>m.action==='climate-draft').length===2);
  const settings=await page.evaluate(()=>JSON.parse(sessionStorage.getItem('test-plan')).settings);
  assert.equal(mode==='x'?settings.heat:settings.temperature,mode==='x'?1:28);
 }
 await browser.close();console.log('PASS C/X immediate durable draft, reopen and ordered changes without actuator commands');
})().catch(e=>{console.error(e);process.exit(1)});
