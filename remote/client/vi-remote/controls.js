// Owner-approved visible controls; keep unlisted OEM commands for later research.
const approvedControls=[["5:1","روشن کردن فلاشر"],["1:2","یافتن خودرو"],["10:0","باز کردن درها"],["10:1","بستن درها"],["11:1","باز کردن صندوق"],["11:0","بستن صندوق"],["8:1","باز کردن شیشه‌ها"],["8:2","تهویه شیشه‌ها"],["8:0","بستن شیشه‌ها"],["9:1","باز کردن سانروف"],["9:2","تهویه سانروف"],["9:0","بستن سانروف"],["49:1","گرمایش ۱"],["48:1","سرمایش ۱"],["57:1","گرمکن شیشه روشن"],["57:0","گرمکن شیشه خاموش"],["1:257","عکس دوربین ۱"],["1:258","عکس دوربین ۲"],["1:260","عکس دوربین ۳"],["56:0","ورود بدون کلید"],["55:0","خاموش و قفل کردن"]];
export function setupControls({send,onReply,onExpired}){
 const $=id=>document.getElementById(id);
 let selected=null;let commands=[],page=0,job=null,busy=false,loaded=false,active=false,refreshing=false;
 const labels={scheduled:'زمان‌بندی ثبت شد',cancelled:'زمان‌بندی لغو شد',schedule_failed:'ذخیره زمان‌بندی انجام نشد؛ وضعیت خودرو را بررسی کنید',schedule_expired:'زمان اجرا گذشته است؛ دوباره تنظیم کنید',running:'در حال انجام…',confirmed:'وضعیت خودرو تأیید شد',already:'از قبل در همین وضعیت است',accepted:'درخواست دریافت شد',unconfirmed:'نتیجه تأیید نشد؛ وضعیت خودرو را بررسی کنید',failed:'فرمان انجام نشد',state_blocked:'وضعیت خودرو اجازه انجام فرمان را نمی‌دهد',data_unavailable:'اطلاعات تازه خودرو در دسترس نیست',busy:'فرمان دیگری در حال انجام است',profile_unavailable:'این فرمان در دسترس نیست',sequence_unverified:'این فرمان در دسترس نیست',invalid:'فرمان در دسترس نیست',not_found:'نتیجه در دسترس نیست؛ وضعیت خودرو را بررسی کنید'};
 function notice(status){$('controlsNotice').textContent=labels[status]||'ارتباط برقرار نشد؛ وضعیت خودرو را بررسی کنید'}
 function render(){
  const grid=$('controlsGrid');grid.replaceChildren();
  for(const c of commands.slice(page*8,page*8+8)){
   const b=document.createElement('button');b.type='button';b.textContent=c.label;b.disabled=busy||job?.status==='running';
   b.onclick=()=>c.parameters?configure(c):start(c);grid.append(b);
  }
  $('controlsPage').textContent=commands.length?`${page+1} / ${Math.ceil(commands.length/8)}`:'—';
  $('controlsPrevious').disabled=page===0;$('controlsNext').disabled=(page+1)*8>=commands.length;
 }
 function reply(r){
  if(r.status==='subscription_expired'){onExpired();return false}
  onReply();if(r.control?.job){job=r.control.job;notice(job.status)}
  else if(r.status!=='not_found'&&!['ok','accepted'].includes(r.status))notice(r.status);
  return true;
 }
 async function refresh(){
  if(refreshing||!active)return;refreshing=true;
  try{
   const r=await send({kind:'vehicle-command',action:loaded?'status':'catalog',job:''});
   if(!reply(r))return;
   if(Array.isArray(r.control?.commands)){commands=approvedControls.flatMap(([id,label])=>{const c=r.control.commands.find(c=>c.id===id);return c?[{...c,label}]:[]});page=Math.min(page,Math.max(0,Math.ceil(commands.length/8)-1));loaded=r.status==='ok';render()}
   if(r.status==='not_found'&&job?.status==='running'){job={...job,status:'unconfirmed'};notice('unconfirmed')}
  }catch{if(job?.status==='running')notice('unconfirmed')}
  finally{refreshing=false;render()}
 }
 async function start(c,parameters={},startAt=0){
  if(busy||job?.status==='running')return;
  busy=true;render();notice('running');
  try{const r=await send({kind:'vehicle-command',action:'start',command:c.id,parameters,startAt});reply(r)}
  catch{notice('unconfirmed');loaded=false;/* Recover job via catalog; never resend the command. */}
  finally{busy=false;render();if(active)refresh()}
 }

 function configure(c){
  selected=c;const form=$('controlParametersForm');form.reset();$('controlParametersTitle').textContent=c.label;$('controlParametersError').textContent='';
  const family=c.id.split(':')[0];const dynamic=['80','81'].includes(family);
  $('controlSwitchParameters').replaceChildren();$('controlOptionalParameters').replaceChildren();
  // Preserve the wire values rather than inventing on/off meanings for the new
  // VT parameter enums. These numeric controls are explicitly for owner testing.
  if(dynamic){for(const [key,title,max] of [['power','تهویه',2],['cool','سرمایش',2],['heat','گرمایش',2],['glass','گرم‌کن شیشه',2],['driverHeat','گرم‌کن راننده',4],['driverVent','تهویه صندلی راننده',4],['passengerHeat','گرم‌کن سرنشین',4],['passengerVent','تهویه صندلی سرنشین',4],['book','برنامه سفر',2]]){
   if(family==='81'&&['power','glass'].includes(key)||family==='80'&&key==='book')continue;
   const label=document.createElement('label');label.textContent=title;const select=document.createElement('select');select.name=key;
   for(let n=0;n<=max;n++){const option=document.createElement('option');option.value=String(n);option.textContent=String(n);select.append(option)}label.append(select);$('controlSwitchParameters').append(label);
  }}
  if(['48','49'].includes(family)){for(const [i,title] of ['تهویه کابین','صندلی راننده','صندلی جلو','صندلی عقب چپ','صندلی عقب راست'].entries()){
   if(family==='48'&&i>2)continue;const label=document.createElement('label');const input=document.createElement('input');input.type='checkbox';input.name='option'+i;input.checked=i===0;label.append(input,document.createTextNode(title));$('controlOptionalParameters').append(label);
  }}
  $('controlParametersDialog').showModal();
 }
 $('controlParametersCancel').onclick=()=>$('controlParametersDialog').close();
 $('controlParametersForm').onsubmit=e=>{
  e.preventDefault();if(!selected)return;const form=e.currentTarget;if(!form.reportValidity())return;
  const parameters={};for(const el of form.elements){if(!el.name||el.disabled)continue;if(el.type==='checkbox')parameters[el.name]=el.checked?1:0;else if(el.value!=='')parameters[el.name]=Number(el.value)}
  const value=$('controlStartAt').value,startAt=value?new Date(value).getTime():0;
  if(value&&(!Number.isFinite(startAt)||startAt<Date.now()+10000||startAt>Date.now()+7*86400000)){$('controlParametersError').textContent='زمان شروع را در هفت روز آینده انتخاب کنید.';return}
  $('controlParametersDialog').close();start(selected,parameters,startAt);
 };
 $('controlsCancelSchedule').onclick=async()=>{try{const r=await send({kind:'vehicle-command',action:'cancel-schedule'});reply(r);if(r.status==='ok'){job=null;notice('cancelled')}render()}catch{notice('failed')}};

 $('controlsPrevious').onclick=()=>{page--;render()};$('controlsNext').onclick=()=>{page++;render()};
 return {enter(){active=true;loaded=false;refresh()},leave(){active=false;if($('controlParametersDialog').open)$('controlParametersDialog').close()},refresh};
}
