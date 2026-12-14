const {chromium}=require('playwright'),assert=require('node:assert/strict'),http=require('node:http'),fs=require('node:fs'),path=require('node:path');
const web=path.resolve(__dirname,'../../../server/dist');
const srv=http.createServer((req,res)=>{
 const url=new URL(req.url,'http://localhost'),beta=url.pathname.startsWith('/beta/');
 const name=url.pathname.slice(beta?6:1)||'index.html';
 const dir=path.join(web,beta?'vi-beta':'vi-remote'),file=path.resolve(dir,name);
 if(!file.startsWith(dir+path.sep)||!fs.existsSync(file)){res.writeHead(404);res.end();return}
 res.setHeader('Content-Type',({'.js':'application/javascript','.html':'text/html','.css':'text/css'})[path.extname(file)]||'application/octet-stream');
 res.end(fs.readFileSync(file));
});
(async()=>{
 await new Promise(resolve=>srv.listen(0,'127.0.0.1',resolve));
 const b=await chromium.launch({executablePath:process.env.CHROME_PATH||'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'});
 try{
 const p=await b.newPage();p.setDefaultTimeout(12000);
 const origin='http://127.0.0.1:'+srv.address().port;
 await p.addInitScript(()=>Object.defineProperty(navigator,'standalone',{value:true}));
 await p.goto(origin+'/');
 await p.waitForFunction(()=>navigator.serviceWorker.controller);
 await p.evaluate(()=>new Promise(resolve=>{const r=indexedDB.open('vi-remote',1);r.onsuccess=()=>{const tx=r.result.transaction('state','readwrite');tx.objectStore('state').put({vehicle:'a'.repeat(64),device:'test'},'pair');tx.oncomplete=resolve}}));
 await p.reload();
 let prompts=0;p.on('dialog',d=>{prompts++;d.accept()});
 const tap=n=>p.evaluate(n=>{for(let i=0;i<n;i++)document.querySelector('[data-page=vehicle]').click()},n);
 await p.waitForSelector('#vehicle:not([hidden])');await tap(9);assert.equal(prompts,0);
 await tap(1);await p.waitForURL(origin+'/beta/');
 await p.waitForSelector('#vehicle:not([hidden])');
 await p.waitForFunction(()=>navigator.serviceWorker.controller?.scriptURL.endsWith('/beta/sw.js'));
 const caches=await p.evaluate(()=>window.caches.keys());
 assert(caches.some(x=>x.startsWith('vi-remote-static-'))&&caches.some(x=>x.startsWith('vi-beta-static-')));
 await p.goto(origin+'/');await p.waitForURL(origin+'/beta/');await p.waitForSelector('#vehicle:not([hidden])');
 await tap(10);await p.waitForURL(origin+'/');await p.waitForSelector('#vehicle:not([hidden])');
 assert.equal(prompts,2);assert(await p.evaluate(async()=>!(await navigator.serviceWorker.getRegistration('/')).waiting));
 console.log('PASS stable/beta, separated caches, retained pairing and restart');
 }finally{await b.close()}
})().catch(e=>{console.error(e);process.exitCode=1}).finally(()=>srv.close());
