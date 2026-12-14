// Private invitation only. A hashed pair label is not an authorization grant.
export function setupPushPilot(getPair){
 let taps=[],busy=false;
 const title=document.getElementById('messagesTitle');
 title.style.touchAction='manipulation';
 title.addEventListener('click',()=>{
  const now=performance.now();
  taps=taps.filter(t=>now-t<3500);taps.push(now);
  if(taps.length<5||busy||!getPair())return;
  taps=[];activate();
 });
 async function activate(){
  if(busy||!getPair())return;
  if(!('PushManager' in window)||!('Notification' in window)||!navigator.serviceWorker?.controller)
   return alert('اعلان در دسترس نیست. وب‌اپ را از صفحهٔ اصلی گوشی باز کنید.');
  if(Notification.permission==='denied')return alert('اجازهٔ اعلان را در تنظیمات گوشی فعال کنید.');
  busy=true;
  try{
   const code=prompt('کد یک‌بارمصرف اعلان را وارد کنید.')?.replace(/[۰-۹٠-٩]/g,c=>String(c.charCodeAt(0)&15)).replace(/\s/g,'');
   if(!code)return;
   if(!/^\d{12}$/.test(code))return alert('کد باید ۱۲ رقم باشد.');
   const pair=getPair();
   const [reg,res,digest]=await Promise.all([navigator.serviceWorker.ready,fetch('/v2/push/key',{cache:'no-store',signal:AbortSignal.timeout(10000)}),crypto.subtle.digest('SHA-256',new TextEncoder().encode(JSON.stringify([pair.vehicle,pair.device])))]);
   if(!res.ok)throw Error();
   const key=(await res.text()).trim();
   if(!/^[A-Za-z0-9_-]{87}$/.test(key))throw Error();
   const label=btoa(String.fromCharCode(...new Uint8Array(digest))).slice(0,43);
   const dialog=document.createElement('dialog');
   dialog.className='shortcut-dialog';dialog.dir='rtl';
   dialog.innerHTML='<h2>اعلان‌های وویا ایران</h2><p>برای دریافت یک پیام آزمایشی، اعلان‌ها را روی همین گوشی فعال کنید.</p><button>فعال‌سازی اعلان‌ها</button><button>انصراف</button>';
   document.body.append(dialog);
   const enabled=await new Promise((resolve,reject)=>{
    dialog.oncancel=()=>resolve(null);
    dialog.lastChild.onclick=()=>resolve(null);
    dialog.querySelector('button').onclick=()=>{
     dialog.close();
     if(getPair()!==pair)return resolve(null);
     reg.pushManager.subscribe({userVisibleOnly:true,applicationServerKey:Uint8Array.from(atob(key.replaceAll('-','+').replaceAll('_','/')+'='),c=>c.charCodeAt(0))}).then(resolve,reject);
    };
    dialog.showModal();
   }).finally(()=>dialog.remove());
   if(!enabled||getPair()!==pair)return;
   const reply=await fetch('/v2/push/register',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({code,label,subscription:enabled.toJSON()}),signal:AbortSignal.timeout(12000)});
   if(reply.status===403)return alert('کد نادرست است یا اعتبار آن تمام شده است.');
   if(reply.status!==202)throw Error();
   alert('گوشی ثبت شد. برنامه را ببندید. اعلان آزمایشی حدود ۱۲ ثانیهٔ دیگر ارسال می‌شود.');
  }catch(e){alert(e.name==='NotAllowedError'?'اجازهٔ نمایش اعلان داده نشد.':'ثبت اعلان انجام نشد. اتصال اینترنت را بررسی و دوباره تلاش کنید.')}
  finally{busy=false;}
 }
 return activate;
}
