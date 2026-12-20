const {chromium}=require('playwright');const path=require('node:path'),fs=require('node:fs');const renderDir=path.resolve(__dirname,'../../../../../../../work/biometric-entry-20261202');fs.mkdirSync(renderDir,{recursive:true});const assert=require('node:assert/strict');
(async()=>{const browser=await chromium.launch({executablePath:'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',headless:true});try{
const context=await browser.newContext({viewport:{width:393,height:852},deviceScaleFactor:3});await context.addInitScript(()=>Object.defineProperty(navigator,'standalone',{value:true}));
const page=await context.newPage();const errors=[];page.on('pageerror',e=>errors.push(e.message));const cdp=await context.newCDPSession(page);await cdp.send('WebAuthn.enable');await cdp.send('WebAuthn.addVirtualAuthenticator',{options:{protocol:'ctap2',transport:'internal',hasResidentKey:true,hasUserVerification:true,isUserVerified:true,automaticPresenceSimulation:true}});
page.setDefaultTimeout(5000);
await page.goto(process.env.VI_ENTRY_URL||'http://localhost:8873/client/web-app/vi-remote/src/');
await page.locator('#pair').waitFor();
await page.evaluate(()=>localStorage.setItem('vi-entry-credential-v1','legacy'));
await page.evaluate(async()=>{const key=await crypto.subtle.importKey('raw',new Uint8Array(32).fill(7),'AES-GCM',false,['encrypt','decrypt']);await new Promise(resolve=>{const r=indexedDB.open('vi-remote',1);r.onsuccess=()=>{const tx=r.result.transaction('state','readwrite');tx.objectStore('state').put({vehicle:'a'.repeat(64),device:'test',key},'pair');tx.oncomplete=resolve}})});
const toggle=page.locator('#entrySetting');
async function more(){
 await page.click('[data-page=more]');
 await toggle.waitFor();
}
async function shot(name){
 await page.addStyleTag({content:':root{--safe-top:59px!important;--safe-bottom:34px!important}'});
 await page.waitForTimeout(300);
 await page.screenshot({path:path.join(renderDir,name+'.png'),scale:'css'});
}
await page.reload();await more();
assert.equal(await toggle.getAttribute('aria-checked'),'false');
await shot('optional');
await toggle.click();
await page.waitForSelector('#entrySetting[aria-checked=true]');
await shot('enabled');
await page.evaluate(()=>{
 window.visibility=hidden=>{
  Object.defineProperty(document,'hidden',{configurable:true,value:hidden});
  document.dispatchEvent(new Event('visibilitychange'));
 };
 window.visibility(true);
});
assert(await page.locator('#appRoot').isHidden());
await page.evaluate(()=>window.visibility(false));
await toggle.waitFor();
await page.evaluate(()=>window.dispatchEvent(new Event('pagehide')));
assert(await page.locator('#appRoot').evaluate(e=>e.hidden&&e.inert));
await shot('locked');
await page.click('#entryUnlock');
await toggle.waitFor();
await page.reload();await more();
assert.equal(await toggle.getAttribute('aria-checked'),'true');
await page.evaluate(()=>{
 window.restore=navigator.credentials.get.bind(navigator.credentials);
 navigator.credentials.get=async()=>{throw new DOMException('cancel','NotAllowedError')};
});
await toggle.click();await page.waitForSelector('#entryNotice');
assert.equal(await toggle.getAttribute('aria-checked'),'true');
await page.evaluate(()=>window.dispatchEvent(new Event('pagehide')));
await page.click('#entryUnlock');
await page.waitForFunction(()=>document.querySelector('#entryHint').textContent.length>0);
assert(await page.locator('#appRoot').isHidden());
await page.evaluate(()=>navigator.credentials.get=window.restore);
await page.click('#entryUnlock');
await toggle.click();
await page.waitForSelector('#entrySetting[aria-checked=false]');
await page.setViewportSize({width:430,height:932});
await page.reload();await more();
await shot('optional-wide');
assert.equal(await toggle.getAttribute('aria-checked'),'false');
assert.deepEqual(errors,[]);
console.log('PASS optional passkey, legacy, enrollment, lock, assertion, reopen, cancellation, disable');
}finally{await browser.close()}})().catch(e=>{console.error(e);process.exit(1)});
