const {chromium}=require('playwright'),assert=require('node:assert/strict');
(async()=>{
 const browser=await chromium.launch({executablePath:'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',headless:true});
 try{
 const p=await browser.newPage({serviceWorkers:'block'});
 await p.goto('http://127.0.0.1:18770');
 await p.evaluate(async()=>{
 const {setupHomeShortcuts}=await import('./home-shortcuts.js');
 const root=document.createElement('div');root.id='keylessTest';document.body.replaceChildren(root);
 window.sent=[];
 const ui=setupHomeShortcuts(root,{isConnected:()=>true,getSnapshot:()=>({values:{homeAvailability:{observedAt:Date.now(),commands:{'56:0':{available:true}}}}}),send:async m=>{sent.push(m);return {status:'accepted'}}});
 ui.render();
 });
 await p.locator('#keylessTest button').nth(3).click();
 assert.equal(await p.locator('[data-confirm]').isDisabled(),true);
 await p.waitForTimeout(10200);
 assert.equal(await p.evaluate(()=>sent.length),0);
 await p.locator('[data-confirm]').click();
 assert.equal(await p.evaluate(()=>sent[0].command),'56:0');
 assert.equal(await p.evaluate(()=>sent.length),1);
 console.log('PASS home keyless command, 10-second confirmation, no automatic send');
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exit(1)});
