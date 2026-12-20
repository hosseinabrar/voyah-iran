const {chromium}=require('playwright'),assert=require('assert'),path=require('path'),fs=require('fs');
(async()=>{
 const browser=await chromium.launch({channel:'chrome',headless:true});
 const p=await browser.newPage({viewport:{width:393,height:852},deviceScaleFactor:3,serviceWorkers:'block'});
 await p.route('**/app.js',async route=>{
  const response=await route.fetch();let body=await response.text();
  body+=`\nwindow.testExpiry=async(status,kind)=>{
   const key=await aes(new Uint8Array(32));paired={vehicle:'vehicle',device:'phone',key};
   let stopped=false;socket.stop=()=>{stopped=true};socket.request=async q=>{
    const iv=crypto.getRandomValues(new Uint8Array(12));
    const data=await crypto.subtle.encrypt({name:'AES-GCM',iv,additionalData:aad(q,'reply')},key,enc.encode(JSON.stringify({id:q.id,status})));
    return {...q,data:b64(new Uint8Array([...iv,...new Uint8Array(data)]))};
   };
   await exchange(paired,key,{kind});return {stopped,hidden:$('expired').hidden,title:$('expired').querySelector('h1').textContent,body:$('expired').querySelector('p').textContent};
  };`;
  await route.fulfill({response,body});
 });
 await p.goto(process.env.VI_REMOTE_TEST_URL||'http://127.0.0.1:8769');await p.waitForFunction(()=>window.testExpiry);
 for(const kind of ['snapshot','vehicle-command','battery-command','security','sms']){
  const r=await p.evaluate(kind=>testExpiry('device_expired',kind),kind);
  assert(r.stopped&&!r.hidden);assert.match(r.title,/دسترسی این گوشی منقضی/);assert.match(r.body,/نمایشگر خودرو/);
 }
 const out=process.env.VI_RENDER_DIR;if(out){fs.mkdirSync(out,{recursive:true});await p.evaluate(()=>document.fonts.ready);await p.waitForTimeout(250);await p.screenshot({path:path.join(out,'device-expired.png')})}
 const r=await p.evaluate(()=>testExpiry('subscription_expired','snapshot'));assert.match(r.title,/اشتراک/);assert.doesNotMatch(r.body,/نمایشگر خودرو/);
 await browser.close();console.log('Encrypted expiry response handled across all page request types');
})().catch(e=>{console.error(e);process.exit(1)});
