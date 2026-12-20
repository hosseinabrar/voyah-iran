import {openDialog,closeDialog} from './motion.js';
// Confirmation is local UI only. No command is sent by opening or dismissing it.
const confirmations={
 '56:0':{title:'اخطار',message:'با اجرای این فرمان درب‌های خودرو باز و خودرو به حالت آماده برای رانندگی در می‌آید.',delay:10,danger:true},
 '11:1':{title:'باز کردن صندوق عقب',message:'لطفا از فضای کافی در پشت خودرو برای باز شدن صندوق عقب اطمینان حاصل کنید.',delay:0,icon:'trunk-open'},
 '10:0':{title:'بازکردن قفل مرکزی',message:'با اجرای این فرمان درب‌های خودرو باز می‌شود. لطفا ملاحظات امنیتی را داشته باشید.',delay:5,icon:'lock-open'},
 'guard-on':{title:'فعال‌سازی حالت نگهبان',message:'استفاده از حالت نگهبان مصرف باتری ۱۲ ولت خودرو را افزایش می‌دهد. فقط در موارد خاص امنیتی از آن استفاده کنید.',delay:0,shield:true}
};
export function commandConfirmation(){
 const dialog=document.createElement('dialog');dialog.className='shortcut-dialog command-confirmation';dialog.setAttribute('aria-labelledby','commandConfirmTitle');dialog.setAttribute('aria-describedby','commandConfirmMessage');
 dialog.innerHTML='<h2 id="commandConfirmTitle"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3 22 21H2Z"/><path d="M12 9v5m0 3v.5"/></svg><img alt="" hidden><span></span></h2><p id="commandConfirmMessage" dir="rtl"></p><div class="command-confirm-actions"><button type="button" data-confirm>اجرا</button><button type="button" data-dismiss>بیخیال</button></div>';
 document.body.append(dialog);
 const execute=dialog.querySelector('[data-confirm]'),dismiss=dialog.querySelector('[data-dismiss]');
 let resolve=null,deadline=0,tick=null;
 function finish(accepted){clearInterval(tick);tick=null;const done=resolve;resolve=null;if(dialog.open)closeDialog(dialog);done?.(accepted)}
 function update(){const remaining=Math.max(0,Math.ceil((deadline-performance.now())/1000));execute.disabled=remaining>0;execute.textContent=remaining?`اجرا (${remaining})`:'اجرا'}
 execute.onclick=()=>{if(resolve&&performance.now()>=deadline)finish(true)};
 dismiss.onclick=()=>finish(false);
 dialog.addEventListener('cancel',event=>{event.preventDefault();finish(false)});
 dialog.addEventListener('close',()=>{if(!dialog.open)finish(false)});
 return {async ask(command){const config=confirmations[command];if(!config)return true;if(resolve)return false;
  dialog.querySelector('h2 span').textContent=config.title;
  const warning=dialog.querySelector('h2 svg');warning.toggleAttribute('hidden',!config.danger&&!config.shield);warning.innerHTML=config.shield?'<path d="M12 2 20 5v6c0 5-3.4 9-8 11-4.6-2-8-6-8-11V5z"/><path d="m8.5 12 2.2 2.2 4.8-5"/>':'<path d="M12 3 22 21H2Z"/><path d="M12 9v5m0 3v.5"/>';warning.classList.toggle('guard-shield',!!config.shield);
  const icon=dialog.querySelector('h2 img');icon.hidden=!config.icon;if(config.icon)icon.src=`assets/shortcuts/${config.icon}.png`;
  dialog.querySelector('p').textContent=config.message;execute.classList.toggle('danger-action',!!config.danger);
  deadline=performance.now()+config.delay*1000;update();
  const answer=new Promise(done=>resolve=done);openDialog(dialog);dismiss.focus();tick=setInterval(update,100);return answer;
 },cancel(){finish(false)}};
}
