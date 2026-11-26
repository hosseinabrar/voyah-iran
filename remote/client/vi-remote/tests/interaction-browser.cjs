const {chromium,webkit}=require('playwright'),fs=require('fs'),path=require('path'),assert=require('assert');
(async()=>{for(const engine of [chromium,webkit]){
 const b=await engine.launch(engine===chromium?{executablePath:'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',headless:true}:{headless:true});
 const p=await b.newPage({viewport:{width:393,height:852},hasTouch:true,isMobile:true,serviceWorkers:'block'});const errors=[];p.on('pageerror',e=>errors.push(e.message));
 await p.route('**/app.js',r=>{let s=fs.readFileSync(path.resolve(__dirname,'../app.js'),'utf8');s=s.replace('async function refresh(){','async function refresh(){return;');s+=`\nwindow.fixture=()=>{page('vehicle');selectTab('climate')};`;return r.fulfill({contentType:'text/javascript',body:s})});
 await p.goto('http://127.0.0.1:18779',{waitUntil:'domcontentloaded'});await p.evaluate(()=>fixture());
 await p.locator('#climatePower').tap();assert(await p.locator('#climateDialog').isVisible());await p.locator('#climateDialogClose').tap();
 assert.equal(await p.locator('#climatePower').evaluate(e=>getComputedStyle(e).outlineStyle),'none');
 for(const tab of ['vehicle','battery','climate','security','messages']){await p.locator(`[data-page=${tab}]`).tap();assert.equal(await p.locator(`[data-page=${tab}]`).evaluate(e=>getComputedStyle(e).outlineStyle),'none')}
 // Every authored focus target, including controls in currently hidden pages,
 // inherits the same pointer policy when programmatically focused by dialogs.
 const violations=await p.evaluate(()=>{const out=[];for(const e of document.querySelectorAll('button,a[href],input,textarea,select,[tabindex]')){e.focus({preventScroll:true});if(e===document.activeElement&&getComputedStyle(e).outlineStyle!=='none')out.push(e.id||e.tagName)}return out});assert.deepEqual(violations,[]);
 await p.locator('[data-page=climate]').tap();await p.keyboard.press('Tab');assert.equal(await p.evaluate(()=>document.documentElement.dataset.input),'keyboard');
 await p.locator('#climatePower').focus();assert.equal(await p.locator('#climatePower').evaluate(e=>getComputedStyle(e).outlineStyle),'solid');
 await p.locator('#climatePower').tap();await p.locator('#climateDialogClose').tap();assert.equal(await p.locator('#climatePower').evaluate(e=>getComputedStyle(e).outlineStyle),'none');
 const policy=await p.evaluate(()=>({text:(getComputedStyle(document.querySelector('#smsBody')).userSelect||getComputedStyle(document.querySelector('#smsBody')).webkitUserSelect),pan:getComputedStyle(document.querySelector('.number-wheel')).touchAction,temperature:getComputedStyle(document.querySelector('.climate-temperature-wheel')).touchAction,highlight:getComputedStyle(document.querySelector('#climatePower')).webkitTapHighlightColor}));assert.equal(policy.text,'text');assert.equal(policy.pan,'pan-y');assert.equal(policy.temperature,'none');assert.match(policy.highlight,/rgba\(0, 0, 0, 0\)|transparent/);assert.deepEqual(errors,[]);
 await b.close();console.log(engine.name()+': PASS touch→dialog→return, five tabs, all focus targets, keyboard restoration, text/wheel gestures');
}})().catch(e=>{console.error(e);process.exit(1)});
