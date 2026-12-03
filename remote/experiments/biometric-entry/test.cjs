const {chromium}=require('playwright');
const assert=require('node:assert/strict'),path=require('node:path'),fs=require('node:fs');
const out=path.resolve(__dirname,'../../../../work/biometric-entry-20261202');fs.mkdirSync(out,{recursive:true});
(async()=>{
 const browser=await chromium.launch({executablePath:'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',headless:true});
 try{
 const context=await browser.newContext({viewport:{width:393,height:852},deviceScaleFactor:3});
 const page=await context.newPage();const errors=[];page.on('pageerror',e=>errors.push(e.message));
 page.setDefaultTimeout(10000);
 const cdp=await context.newCDPSession(page);await cdp.send('WebAuthn.enable');
 await cdp.send('WebAuthn.addVirtualAuthenticator',{options:{protocol:'ctap2',transport:'internal',hasResidentKey:true,hasUserVerification:true,isUserVerified:true,automaticPresenceSimulation:true}});
 console.log('load');await page.goto(process.env.VI_BIOMETRIC_TEST_URL||'http://localhost:8873/experiments/biometric-entry/');
 await page.getByRole('button',{name:'فعال‌کردن ورود امن'}).waitFor();
 assert.equal(await page.locator('.actions small').count(),0);
 await page.waitForFunction(()=>document.getAnimations().every(a=>a.playState==='finished'));
 console.log('screenshot');await page.screenshot({path:path.join(out,'setup.png')});
 await page.getByRole('button',{name:'فعال‌کردن ورود امن'}).click();
 await page.locator('#unlocked:not([hidden])').waitFor();
 await page.waitForFunction(()=>document.getAnimations().every(a=>a.playState==='finished'));
 console.log('screenshot');await page.screenshot({path:path.join(out,'success.png')});
 await page.getByRole('button',{name:'قفل کردن',exact:true}).click();
 await page.locator('#locked:not([hidden])').waitFor();
 await page.waitForFunction(()=>document.getAnimations().every(a=>a.playState==='finished'));
 console.log('screenshot');await page.screenshot({path:path.join(out,'locked.png')});
 // Capture the real virtual-authenticator assertion for cryptographic negative checks.
 await page.evaluate(()=>{const original=navigator.credentials.get.bind(navigator.credentials);window.nativeGet=original;navigator.credentials.get=async options=>{const c=await original(options);window.assertion=c;window.challenge=options.publicKey.challenge;return c}});
 await page.getByRole('button',{name:'تأیید هویت و ورود'}).click();
 await page.locator('#unlocked:not([hidden])').waitFor();
 const checks=await page.evaluate(async()=>{
  const {validateResponse}=await import('./webauthn.js');
  const record=JSON.parse(localStorage.getItem('vi-biometric-entry-experiment-v1'));record.counter=0;
  async function rejected(c,ch,rp,origin,r=record){try{await validateResponse(c,ch,'webauthn.get',rp,origin,r);return false}catch{return true}}
  const c=window.assertion,ch=window.challenge,wrong=new Uint8Array(ch);wrong[0]^=1;
  const wrap=auth=>({rawId:c.rawId,response:{clientDataJSON:c.response.clientDataJSON,authenticatorData:auth,signature:c.response.signature}});
  const noUV=new Uint8Array(c.response.authenticatorData.slice(0));noUV[32]&=~4;
  const signature=new Uint8Array(c.response.signature.slice(0));signature[signature.length-1]^=1;
  const badSignature={rawId:c.rawId,response:{clientDataJSON:c.response.clientDataJSON,authenticatorData:c.response.authenticatorData,signature}};
  return {challenge:await rejected(c,wrong,location.hostname,location.origin),origin:await rejected(c,ch,location.hostname,'https://wrong.test'),rp:await rejected(c,ch,'wrong.test',location.origin),uv:await rejected(wrap(noUV),ch,location.hostname,location.origin),signature:await rejected(badSignature,ch,location.hostname,location.origin),identity:await rejected(c,ch,location.hostname,location.origin,{...record,id:'wrong'})};
 });
 assert(Object.values(checks).every(Boolean),JSON.stringify(checks));
 await page.evaluate(()=>window.dispatchEvent(new PageTransitionEvent('pagehide')));
 await page.locator('#locked:not([hidden])').waitFor();
 // A reload cannot inherit the prior successful unlock; suppress approval to observe the gate.
 await page.addInitScript(()=>{window.realGet=navigator.credentials.get.bind(navigator.credentials);navigator.credentials.get=async()=>{throw new DOMException('cancelled','NotAllowedError')}});
 await page.reload();await page.getByRole('button',{name:'تأیید هویت و ورود'}).waitFor();
 assert(await page.locator('#unlocked').isHidden());
 await page.getByRole('button',{name:'تأیید هویت و ورود'}).click();
 await page.waitForFunction(()=>document.querySelector('#hint').textContent.includes('تأیید انجام نشد'));
 assert(await page.locator('#unlocked').isHidden());
 await page.waitForFunction(()=>document.getAnimations().every(a=>a.playState==='finished'));
 console.log('screenshot');await page.screenshot({path:path.join(out,'cancelled.png')});
 // A late approval after pagehide must not unlock.
 await page.evaluate(()=>{navigator.credentials.get=async options=>{const credential=await window.realGet(options);return new Promise(resolve=>window.releaseAssertion=()=>resolve(credential))}});
 await page.getByRole('button',{name:'تأیید هویت و ورود'}).click();
 await page.waitForFunction(()=>typeof window.releaseAssertion==='function');
 await page.evaluate(()=>{window.dispatchEvent(new PageTransitionEvent('pagehide'));window.releaseAssertion()});
 await page.waitForFunction(()=>document.querySelector('#unlock').disabled===false);
 assert(await page.locator('#unlocked').isHidden());
 assert.deepEqual(errors,[]);
 console.log(JSON.stringify({passed:true,checks,flow:['registration','assertion','lock','reload','cancel','pagehide'],output:out}));
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exit(1)});
