// Offline authoring helper. NODE_PATH must resolve Playwright.
const {chromium}=require('playwright');
(async()=>{const svg=require('fs').readFileSync(0,'utf8');const browser=await chromium.launch({headless:true,channel:"chrome"});try{const page=await browser.newPage({viewport:{width:96,height:96},deviceScaleFactor:2});await page.setContent('<style>html,body{margin:0;background:transparent}svg{width:96px;height:96px}</style>'+svg);await page.screenshot({path:process.argv[2],omitBackground:true});}finally{await browser.close()}})();
