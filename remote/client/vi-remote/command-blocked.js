import {openDialog,closeDialog} from './motion.js';
const reasons={
 park_required:'برای اجرای این فرمان، ابتدا دندهٔ خودرو را در حالت P قرار دهید.',
 battery_low:'به‌دلیل کم‌بودن شارژ خودرو، امکان اجرای این فرمان وجود ندارد. شارژ باتری باید حداقل ۱۵٪ باشد.',
 ready_off_required:'ابتدا خودرو را از حالت آمادهٔ حرکت خارج کنید.',
 power_mode:'وضعیت برق خودرو اجازهٔ اجرای این فرمان را نمی‌دهد. خودرو باید خاموش یا در حالت روشن‌شده از راه دور باشد.',
 lock_required:'برای اجرای این فرمان، ابتدا درهای خودرو را قفل کنید.',
 windows_open:'برای اجرای این فرمان، ابتدا شیشه‌های خودرو را ببندید.',
 ambient_warm:'دمای محیط با شرایط مجاز کارخانه برای اجرای این فرمان سازگار نیست.',
 data_unavailable:'اطلاعات تازهٔ خودرو هنوز دریافت نشده است. چند لحظه صبر کنید و دوباره تلاش کنید.',
 offline:'ارتباط با خودرو برقرار نیست. ابتدا ارتباط را برقرار کنید.',
 busy:'فرمان دیگری در حال اجراست. پس از پایان آن دوباره تلاش کنید.',
 profile_unavailable:'این قابلیت در نسخهٔ نصب‌شدهٔ خودرو در دسترس نیست.',
 sequence_unverified:'این قابلیت در نسخهٔ نصب‌شدهٔ خودرو در دسترس نیست.',
 state_blocked:'وضعیت فعلی خودرو اجازهٔ اجرای این فرمان را نمی‌دهد. علت دقیق‌تری از خودرو دریافت نشده است.',
 schedule_conflict:'ابتدا زمان‌بندی قبلی را لغو کنید و سپس دوباره تلاش کنید.',
 schedule_expired:'زمان انتخاب‌شده گذشته است. زمان جدیدی انتخاب کنید.',
 already:'خودرو از قبل در همین وضعیت است.',
};
let dialog;
export function showBlockedMessage(message){
 if(!message)return false;
 if(!dialog){
  dialog=document.createElement('dialog');dialog.id='commandBlocked';dialog.className='shortcut-dialog';dialog.setAttribute('role','alertdialog');dialog.setAttribute('aria-labelledby','commandBlockedTitle');dialog.setAttribute('aria-describedby','commandBlockedMessage');
  dialog.innerHTML='<h2 id="commandBlockedTitle"><img src="assets/feedback/error.png" alt=""><span>امکان اجرای فرمان نیست</span></h2><p id="commandBlockedMessage" dir="rtl"></p><button type="button">فهمیدم</button>';
  dialog.querySelector('button').onclick=()=>closeDialog(dialog);
  dialog.addEventListener('cancel',e=>{e.preventDefault();closeDialog(dialog)});document.body.append(dialog);
 }
 dialog.querySelector('p').textContent=message;
 if(!dialog.open)openDialog(dialog);dialog.querySelector('button').focus();return true;
}
export function showCommandBlocked(reason){return reasons[reason]?showBlockedMessage(reasons[reason]):false}
