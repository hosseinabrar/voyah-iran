const {chromium}=require('playwright');const path=require('node:path'),fs=require('node:fs');const renderDir=path.resolve(__dirname,'../../../../../work/biometric-entry-20261202');fs.mkdirSync(renderDir,{recursive:true});const assert=require('node:assert/strict');
(async()=>{const browser=await chromium.launch({executablePath:'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',headless:true});try{
const context=await browser.newContext({viewport:{width:393,height:852},deviceScaleFactor:3});await context.addInitScript(()=>Object.defineProperty(navigator,'standalone',{value:true}));
const page=await context.newPage();const errors=[];page.on('pageerror',e=>errors.push(e.message));const cdp=await context.newCDPSession(page);await cdp.send('WebAuthn.enable');await cdp.send('WebAuthn.addVirtualAuthenticator',{options:{protocol:'ctap2',transport:'internal',hasResidentKey:true,hasUserVerification:true,isUserVerified:true,automaticPresenceSimulation:true}});
await page.goto(process.env.VI_ENTRY_URL||'http://localhost:8873/client/vi-remote/');await page.getByRole('button',{name:'فعال‌کردن ورود امن',exact:true}).waitFor();assert.equal(await page.locator('#appRoot').evaluate(e=>e.hidden&&e.inert),true);
await page.screenshot({path:path.join(renderDir,'production-entry.png')});
await page.locator('#entryUnlock').click();await page.locator('#pair').waitFor({state:'visible'});assert.equal(await page.locator('#entryLock').isVisible(),false);
await page.evaluate(()=>window.dispatchEvent(new Event('pagehide')));assert.equal(await page.locator('#appRoot').evaluate(e=>e.hidden&&e.inert),true);
await page.locator('#entryUnlock').click();await page.locator('#pair').waitFor({state:'visible'});
await page.reload();await page.locator('#pair').waitFor({state:'visible'});
await page.evaluate(()=>{window.dispatchEvent(new Event('pagehide'));navigator.credentials.get=async()=>{throw new DOMException('cancel','NotAllowedError')}});await page.locator('#entryUnlock').click();await page.waitForFunction(()=>document.querySelector('#entryHint').textContent.includes('تأیید انجام نشد'));assert.equal(await page.locator('#appRoot').evaluate(e=>e.hidden&&e.inert),true);assert.deepEqual(errors,[]);
console.log('PASS: production enrollment, entry, lock, assertion, cold reopen, cancellation');
}finally{await browser.close()}})().catch(e=>{console.error(e);process.exit(1)});
