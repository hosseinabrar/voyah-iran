راهنمای پوشه‌های VI Remote

server/gateway/remote-gateway/ — ریموت گیت‌وی، اجرا با server/gateway/publish-gateway.py یا فایل command در مک و cmd در ویندوز
گزینهٔ ۱ تست و بیلد، گزینهٔ ۲ تست، بیلد و انتشار روی سرور فعلی با راه‌اندازی مجدد گیت‌وی
server/gateway/remote-gateway/push/ — ماژول داخلی اعلان‌ها و لینک‌های مسیریابی
client/web-app/vi-remote/src/ — وب‌اپ، انتشار با client/web-app/publish-vi-remote.py
TBox/antenna/publish-antenna.py — انتشار، نصب و حذف آنتن
TBox/remote/publish-remote.py — بیلد، انتشار، نصب و حذف ریموت
TBox/remote/TBox-remote/docs/README-install.txt — راهنمای بسته‌ها و نصب
tools/ — فلشر تی‌باکس و ابزار بازیابی رمز
TBox/remote/TBox-remote/docs/ — مستندات معماری و اعلان‌ها
هر پروژه کد داخلی خودش را در internal نگه می‌دارد. سازگاری پیام‌های دو طرف هنگام تغییر قرارداد بررسی شود.

go.mod و go.sum برای ساخت بخش‌های Go در server، TBox و tools مشترک‌اند.
وب‌اپ مستقل از Go ساخته می‌شود.
