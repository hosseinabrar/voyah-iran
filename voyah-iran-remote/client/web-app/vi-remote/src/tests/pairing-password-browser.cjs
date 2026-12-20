const {chromium}=require('playwright'),assert=require('node:assert/strict'),path=require('node:path'),fs=require('node:fs');
(async()=>{const browser=await chromium.launch({executablePath:process.env.CHROME_BIN||'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',headless:true});try{
 const page=await browser.newPage({viewport:{width:393,height:852},deviceScaleFactor:3,serviceWorkers:'block'});
 await page.route('**/entry-lock.js',r=>r.fulfill({contentType:'text/javascript',body:''}));
 let status=401,requests=[];
 await page.route('**/v2/pairing/authorize',r=>{requests.push(r.request().postDataJSON());return r.fulfill({status,contentType:'application/json',body:status===200?JSON.stringify({grant:'signed-proof'}):'{}'})});
 await page.goto(process.env.VI_REMOTE_TEST_URL||'http://127.0.0.1:18873/client/web-app/vi-remote/src/');
 await page.evaluate(async()=>{document.getElementById('entryLock').hidden=true;const root=document.getElementById('appRoot');root.hidden=false;root.inert=false;document.getElementById('install').hidden=true;document.getElementById('pair').hidden=false;(await import('./entry-state.js')).setEntryUnlocked(true);
 window.q={vin:'L123456789012345A',vehicle:'a'.repeat(64),invitation:'x'.repeat(43),expires:Math.floor(Date.now()/1000)+60};window.begin=async()=>{const {authorizePairing}=await import('./pairing-password.js');window.result=authorizePairing(window.q,'phone-public').then(v=>({v}),e=>({cancelled:!!e.cancelled}));};await window.begin();});
 await page.locator('#pairPassword').waitFor({state:'visible'});await page.evaluate(()=>document.fonts.ready);await page.waitForTimeout(300);
 const dir=path.resolve(__dirname,'../../../../../../../work/pairing-password');fs.mkdirSync(dir,{recursive:true});await page.screenshot({path:path.join(dir,'password-screen.png')});
 await page.locator('#vehiclePassword').fill('WRONG');await page.locator('#pairPasswordSubmit').click();await page.waitForFunction(()=>!document.getElementById('pairPasswordSubmit').disabled);assert(await page.locator('#pairPassword').isVisible());assert.equal(await page.locator('#vehiclePassword').inputValue(),'');
 status=200;await page.locator('#vehiclePassword').fill('ABCD-EFGH-JKLM-NPQR');await page.locator('#pairPasswordSubmit').click();assert.deepEqual(await page.evaluate(()=>window.result),{v:'signed-proof'});
 assert.equal(requests.length,2);assert.equal(requests[1].vin,'L123456789012345A');assert.equal(requests[1].phonePublic,'phone-public');assert.equal(requests[1].password,'ABCD-EFGH-JKLM-NPQR');assert.equal(await page.locator('#vehiclePassword').inputValue(),'');
 await page.waitForTimeout(300);await page.evaluate(()=>window.begin());await page.locator('#pairPasswordCancel').click();assert.deepEqual(await page.evaluate(()=>window.result),{cancelled:true});assert.equal(requests.length,2);
 await page.waitForTimeout(300);await page.evaluate(()=>{window.q.expires=Math.floor(Date.now()/1000)-1;return window.begin()});assert.deepEqual(await page.evaluate(()=>window.result),{cancelled:false});assert.equal(requests.length,2);
 console.log('PASS password request binding, rejection, success, clearing, cancel and original QR expiry');
}finally{await browser.close()}})().catch(e=>{console.error(e);process.exit(1)});
