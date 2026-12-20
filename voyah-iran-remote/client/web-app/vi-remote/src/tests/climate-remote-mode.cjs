const {chromium}=require('playwright'),assert=require('node:assert/strict');
(async()=>{const browser=await chromium.launch({executablePath:'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',headless:true});try{
 const page=await browser.newPage({serviceWorkers:'block'});
 await page.route('**/entry-lock.js',r=>r.fulfill({contentType:'text/javascript',body:''}));
 await page.goto(process.env.VI_REMOTE_TEST_URL||'http://127.0.0.1:8873/client/web-app/vi-remote/src/');
 const results=await page.evaluate(async()=>{
  const {remoteClimateMode}=await import('./climate.js');
  const {commandPatch}=await import('./command-state.js');
  const cases=[{hvacOn:true,hvacCool:false,hvacHeat:false,hvacTemperature:30},{hvacOn:true,hvacCool:false},{hvacOn:true,hvacCool:true,hvacHeat:false},{hvacOn:true,hvacCool:false,hvacHeat:true},{hvacOn:true,hvacCool:true,hvacHeat:true},{hvacOn:false,hvacCool:true,hvacHeat:false}];
  return {modes:cases.map(remoteClimateMode),heat:remoteClimateMode(commandPatch({kind:'vehicle-command',action:'climate-send',command:'900:1',parameters:{temperature:28}},{})),cool:remoteClimateMode(commandPatch({kind:'vehicle-command',action:'climate-send',command:'900:1',parameters:{heat:0}},{}))};
 });assert.deepEqual(results,{modes:[null,null,0,1,null,null],heat:1,cool:0});console.log('Manual/unknown/conflicting modes remain unselected; explicit remote C/X and optimistic modes pass');
}finally{await browser.close()}})().catch(e=>{console.error(e);process.exit(1)});
