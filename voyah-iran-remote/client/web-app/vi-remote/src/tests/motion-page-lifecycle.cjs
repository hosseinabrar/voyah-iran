const {chromium}=require('playwright');
const assert=require('node:assert/strict');
(async()=>{
 const browser=await chromium.launch({executablePath:'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',headless:true});
 try{
  const page=await browser.newPage();
  await page.goto(process.env.VI_REMOTE_TEST_URL||'http://127.0.0.1:18770');
  const result=await page.evaluate(async()=>{
   const {change,clearPageMotion}=await import('./motion.js');
   const root=document.createElement('section');
   root.innerHTML='<button>open</button>';document.body.append(root);
   const button=root.firstChild;
   const ghosts=()=>[...document.body.children].filter(e=>e.inert&&e.style.position==='fixed'&&e.style.zIndex==='50');
   change(button,()=>button.textContent='close');
   const animated=ghosts().length;
   clearPageMotion(root);root.hidden=true;
   const afterLeave=ghosts().length;
   change(button,()=>button.textContent='late reply');
   const afterLateReply=ghosts().length;
   root.hidden=false;
   change(button,()=>button.textContent='return');
   const onReturn=ghosts().length;
   button.remove();clearPageMotion(root);
   const removedSource=ghosts().length;
   root.remove();
   return {animated,afterLeave,afterLateReply,onReturn,removedSource};
  });
  assert.deepEqual(result,{animated:1,afterLeave:0,afterLateReply:0,onReturn:1,removedSource:0});
  console.log('PASS page exit clears crossfade; hidden late replies stay hidden; re-entry animates; removed sources cleaned');
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exit(1)});
