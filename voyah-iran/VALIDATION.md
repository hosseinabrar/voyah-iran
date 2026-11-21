# وضعیت اعتبارسنجی

تاریخ بررسی: ۲۰۲۶/۰۹/۰۹

## اصلاحات 0.2.1-bridge — ۲۰۲۶/۰۹/۱۰

- لاگ دستگاه، بوت موفق واسط با UID صفر، بازشدن خودکار صفحه و تغییر ساعت در هر دو جهت را تأیید کرد.
- مقدار روشن ACC در DongfengH97CCanBusComponentImpl برابر ۲ است (ثبت mAccState و ACC_STATUS در onAccStatus)؛ مقایسهٔ اشتباه با ۱ اصلاح شد. READY در onVCU_vehicle به‌صورت بیت ۰/۱ خوانده می‌شود.
- ذخیرهٔ مقدار معتبر و شنود تغییرات، READY لازم ندارد؛ ارسال خودکارِ مقدار متفاوت همچنان به برق روشن، READY و سرعت صفر نیاز دارد.
- IME فرمان‌ها در firmware می‌توانند حتی هنگام ردکردن انتخاب exit=0 بدهند. ثبت پاسخ محدود به IME، بررسی خطاهای متنی و انتظار حداکثر دو ثانیه برای انتشار وضعیت اضافه شد. علت قطعی شکست کیبورد هنوز در لاگ قبلی معلوم نیست و رفع آن تأیید نشده است.
- ۳۹ تست رانندگی، بازیابی و دامنهٔ کیبورد پاس شدند؛ کامپایل Kotlin و پردازش منابع موفق بود. APK ساخته نشد.
- قرارداد و کد اجرایی واسط تغییر نکرده‌اند؛ برای این اصلاح کافی است APK عادی با همان امضا به‌روز شود. نصب مجدد واسط لازم نیست.

## نسخهٔ 0.2.0-bridge

- ۱۵ تست میزبانِ سیاست فرمان، احراز هویت، محدودیت ورودی و تغییر/بازگردانی ساعت پاس شدند.
- کامپایل Kotlin و پردازش منابع موفق بود؛ APK ساخته نشد.
- نحو PowerShell نصاب با Parser بررسی شد. نصاب روی خودرو اجرا نشده است؛ راه‌اندازی app_process، provisioning و دسترسی SELinux باید در تست دستگاه تأیید شوند.
- درخواست‌های ویژهٔ ساعت، کیبورد، مود، بازیابی، دوربین و بازکردن صفحه به واسط منتقل شدند. APK عادی باقی می‌ماند.
- گزارش‌های قدیمی دربارهٔ نیاز مستقیم اپ به su یا نصب privileged، شرح نسخه‌های پیشین‌اند؛ مسیر نصب فعلی در deployment/BRIDGE-INSTALL-FA.md است.

## انجام‌شده

- لاگ تشخیصی قابلیت‌ها، فرایندهای root، اتصال CAN، رویداد ستاره و چرخهٔ بوت/سرویس اضافه شد. کامپایل Kotlin و پردازش منابع پس از این تغییر موفق بود؛ APK ساخته نشد. [راهنمای جمع‌آوری لاگ](docs/LOGCAT.md).

- صفحهٔ گزارش آپولو: کامپایل Kotlin و پردازش منابع موفق؛ ۴ تست مستقل برای وضعیت نامشخص، انقضا، تفاوت نگاشت روشن/خاموش قابلیت‌ها و استقلال تیک‌ها از اشتراک پاس شدند.
- دسترسی‌های سرویس‌های خودرو با Manifest و کد ارائه‌شده تطبیق داده شدند؛ [گزارش دسترسی‌ها](docs/PERMISSIONS.md).

- ۸ تست مستقل Gboard پاس شدند: انتخاب و بازگشت، نبود Gboard، حفظ سابقه، شکست ذخیره، انتخاب قبلی از بیرون، حذف کیبورد قبلی، عدم تأیید و جلوگیری از fallback به کیبورد شاگرد.

- ۷ تست جدید حافظهٔ موقت و درخواست دوربین عقب پاس شدند: دو جهت تغییر، وضعیت از قبل صحیح، DVR ناموجود، ROA ناموجود، وضعیت نامعتبر، نرسیدن بازخورد و شکست مبهم درخواست بدون تکرار toggle. این تست‌ها جدا از ۶۲ تست قبلی اجرا شدند.

- کامپایل Kotlin و پردازش منابع Android موفق: `:app:compileDebugKotlin` و `:app:processDebugResources`.
- این بررسی روی کپی ایزولهٔ سورس در پوشهٔ کار انجام شد؛ تنظیم JDK انتخاب‌شده توسط Android Studio کاربر تغییر نکرد.
- ۶۲ تست JVM پاس شدند: ۱۴ تست ساعت، ۱۰ تست ذخیره/بازیابی نگاشت ستاره، ۶ تست مسیر رویدادهای فرمان، ۱۸ تست ماشین حالت حافظهٔ رانندگی، ۳ تست درخواست سرویس رسمی مود و ۱۱ تست حافظهٔ بازیابی انرژی و ترتیب اعمال.
- تست‌های بازیابی انرژی شامل سه سطح، حفظ مقدار ذخیره‌شده هنگام بوت، استقلال دو گزینه، ترتیب اعمال پس از مود، پارامترهای دقیق Binder و تشخیص خطا یا مهلت تمام‌شده هستند.
- تست‌های فرمان شامل فشار کوتاه، جلوگیری از نشت DOWN/UP به اکشن قبلی، حفظ توالی فشار بلند، جلوگیری از Back اضافه بعد از فشار بلند، فشار دوبل، رویداد نامرتبط، قطع هندلر، خطای ذخیره‌سازی و بازیابی ناموفق هستند.
- رشته‌ها، اندازه‌ها و چیدمان قابلیت جدید در منابع XML قرار دارند و جریان RTL حفظ شده است.
- تست‌های حافظه شامل ثبت مود اولیه، بوت با اکو، حفظ مقدار قبلی تا تأیید، تغییرات کاربر، ACC خاموش/روشن، اتصال مجدد، سرعت نامعتبر، روت ردشده، خطای ذخیره، مهلت تأیید و خاموش‌کردن قابلیت هستند.
- بنا به درخواست کاربر، قابلیت حافظه محدودیت مدل یا بیلد ندارد؛ نسخه فعلاً برای تست فنی دو مدل موردنظر است.

## انجام‌نشده

- درخواست ساخت APK توسط کاربر لغو شد. تلاش پیشین ساخت کامل به خطای دسترسی فایل‌های محیط میزبان خورد؛ APK تحویل یا نصب نشده است. کامپایل سورس/منابع آپولو جداگانه موفق شد.
- گزارش آپولو هنوز با وضعیت واقعی دستگاه و provider نسخهٔ نصب‌شده تطبیق داده نشده است.

- انتخاب واقعی Gboard، مجوز روت برای فرمان ime و باقی‌ماندن کیبورد کارخانه روی نمایشگر شاگرد هنوز روی خودرو آزمایش نشده‌اند؛ [جزئیات](docs/GBOARD.md).

- فعال‌سازی ROA و نمایش تصویر روی خودرو هنوز تست نشده‌اند؛ گزارش ورودی نیز نتیجهٔ نهایی تصویر را تأیید نمی‌کند. برنامهٔ آزمون: [دوربین عقب](docs/REAR_CAMERA.md).

- APK ساخته یا نصب نشده است؛ مطابق درخواست کاربر.
- عملکرد فیزیکی ستاره، مجوز واقعی سرویس Qinggan، نگاشت افزونه‌های OEM و رفتار خواب/بیداری روی خودرو آزمایش نشده‌اند.
- مسیر فرمان درایو مود طبق گزارش کاربر و تأیید او روی دو مدل آزمایش شده؛ اما حافظه، ترتیب پیام‌های بوت، بازشدن خودکار Activity و تأیید مود در نسخهٔ جدید این برنامه هنوز روی خودرو آزموده نشده‌اند.
- تست‌های تصویری Robolectric و رندر Android Studio در این مرحله اجرا و تأیید نشده‌اند. کامپایل منابع، تضمینِ درست‌بودن Preview نیست.
- این نتیجه معادل اجرای کامل build، lint و آزمون دستگاه نیست.
- مسیر جدید نوشتن سطح بازیابی انرژی و تأیید بازخورد آن هنوز روی خودرو آزمایش نشده‌اند.

برنامهٔ آزمون خودرو: [ساعت](docs/DEVICE_TEST.md)، [دکمهٔ فرمان](docs/STEERING_BACK.md)، [حافظهٔ رانندگی](docs/DRIVE_MEMORY.md) و [حافظهٔ بازیابی انرژی](docs/RECOVERY_MEMORY.md).

### Passenger physical power button (2026-10-30)

OEM H97X PowerManager `VoyahPolicy` (decoded `bd`, lines 699–705) sets
`persist.second.screen.disable=true` and installs its `m` allowed-key list when
central stays on and passenger enters display-off. That list includes STAR
(`0xad`) but omits QG BACK (`0x21`). KeyManagerSinkCollector.push drops restricted
keys before sink delivery. Replaying synthesized Back through QG therefore loses
it; changing its display ID alone cannot fix this. The authenticated bridge now
injects only our synthetic short Back directly on display 0 (API 28 and 30).
Other original/long-press actions keep their OEM transport and restrictions.
Android 11 uses KeyEvent.setDisplayId, matching KtAndroidSink.Companion.

The same OEM property prevents our swap from sending apps to the powered-off
passenger display, including revalidation immediately before moves. PASSENGER_OFF
is consumed rather than falling through to the OEM swap. Startup, passenger Home,
drawer and screen-lift redirects defer while off. A physical power-on transition
reconciles only passenger Home/drawer; it does not replace a foreground app or
navigate the central display. This property is independent of global SCREEN_ON
and of the motorized display lift state.

Verification: targeted StarBackTransport/StarEventPolicy/ScreenSwap JVM tests and
`node deployment/tests/passenger-power.test.js`. The latter executes the shipped
injected scripts for off, wake to Home, wake to drawer, repeated wake checks and
wake over another app. Vehicle verification remains required: center Back with
passenger off, denied swap, and passenger off/on from Home, drawer and another app.

Screensaver follow-up: OEM H97X StandbyUIForVoyah (`by`) creates two
WindowManager windows, type 2021, titled PowerManager-StandbyUI-1/2 and adds/removes
views; it does not create or move an activity stack. Our swap uses activity-stack
inventory, not the focused overlay window. No screensaver-only transfer block was
added: source inspection found no stack-transfer conflict. Physical vehicle
validation of transfers behind that overlay remains outstanding.

### Raha passenger display power (2026-11-04)

`SET_PASSENGER_DISPLAY_POWER` uses installed `IPowerManagerService` through
`qg.power_manager`, with `enterScreenOffForScreen(2)` / `exitScreenOffForScreen(2)`.
Power-service screen 2 is passenger (not Android display ID 2). OEM H97X
PowerManagerService$1 forwards these calls to StateManager `ay.b/c(int)`;
`ay.a(boolean,int)` posts the screen-specific display-off event. VoyahPolicy
writes `persist.second.screen.disable` during its display-off/run transitions,
the same flag used by our launcher and screen-transfer guards. No global power,
property write, backlight-only request, or synthetic toggle is used.

The pure controller tests cover passenger-only targeting, idempotence, invalid
states and missing confirmation. Vehicle testing still required: switch off/on
by voice from Home and an app, physical-button interoperability, central Back,
and denied app transfer while passenger is off. A missing OEM API fails closed.


### Clock card stack (2026-11-04)
- Keeps the original 428×426 clock face/date renderer; three English pages use the existing launcher palette/card and typefaces. A pixel identity test compares the original clock face/date area with page zero in both themes; the newly requested PNG pagination dots occupy the right margin.
- Vertical gestures only; horizontal parent launcher paging remains available. The selected index persists in launcher preferences across process recreation. Read-only telemetry is fetched off the UI thread at 1 Hz while the main home page is visible; clock/data repaint on the 1-second ticker. Read failures expire after 5 seconds, with no made-up values.
- OEM ICanBusService: getBatteryRemainingCapacity (decoded SOC percent), getFuelLevel/getPercentage, FuelLevel.mInstantaneousFuelConsumption (float), getEngineSpeed, getEnergyConsumptionInfo/getSinceTripA*. Duration is the OEM minutes field; if unsupported it stays unavailable. Negative net energy consumption down to -20 is valid, matching factory formatting.
- Reset: the factory EnergyTripView clear dialog writes DFVehicleState.TRIPA_RESET_REQ=1. Our 4000ms hold sends this once and waits for fresh near-zero Trip A distance, never clears local data optimistically or automatically retries an ambiguous write.
- Static icons/tracks/button artwork packed offline by design/clock-stack/pack.py, preloaded as an immutable batch. The obsolete full-card baker and large source images are archived outside the repository. Native renders: app/build/reports/clock-stack/{dark,light}-{0,1,2,3}.png.
- Vehicle validation still required: valid live RPM/consumption on each firmware, Trip A duration availability, reset acknowledgement, standby/reboot page persistence and cross-axis gestures on the physical display. Renders use illustrative fixture data, not a connected car.

- Clock-stack visual refinement: bold primary numerals, Trip label, imagegen-derived PNG icons (source atlas archived outside the repository, provenance under design/clock-stack), and PNG pagination/colored bar assets. The hold uses monotonic 4000ms timing and a pre-baked blue circle revealed from the center, clipped to the button. Cancelled touch, swipe, focus loss or detachment cancels it. There is no numeric interpolation; page settle is 300ms.
- Range: mEVCruisingRange from OEM Odometer is the standard EV estimate used by ChargeFragment. Display it only when valid. Fuel-only range is not proven; do not substitute mCanTravelMileage/combined range. Invalid/missing range is hidden. Low-level colors use strict <20 orange, <10 red thresholds.

- Clock-stack telemetry now consumes OEM BatteryRemainingCapacity (float), EngineSpeed (int), FuelLevel, Odometer and EnergyConsumptionInfo callbacks via the existing CAN subscription/watch. Signatures checked against OEM callback Stub smali. One initial read per source; 1 Hz fallback only for missing snapshots or unavailable callback/Parcelable contracts; no extra telemetry polling job in the Activity.
- Snapshot reads cannot overwrite a newer callback. Binder disconnect expires displayed data via the existing stale timeout, with session re-registration on recovery. Redraw only the visible data page when its own values change; the clock retains its 1 Hz local tick. Vehicle callback delivery still needs in-car validation.

- Lossless artwork packing: runtime PNG disk size 29,253 → 18,380 bytes; decoded RGBA size 4,469,608 → 308,808 bytes. Six full-card transparent PNGs replaced with tight positioned components; tracks/separators/dots reused. All 16 before/after native render files are pixel-identical (design/clock-stack/render-comparison.json); targeted launcher/dashboard/bridge tests pass.

## Launcher runtime optimization (2026-11-05)
- Central and passenger CAN watch scopes now wait for relevant changes only. Stable replies carry heartbeat metadata instead of complete snapshots. New sessions, errors and stale displays request full snapshots; legacy read/refresh/watch contracts remain available.
- Vehicle page energy/compass/suspension now draw in independent child views with independent motion controllers. Speed changes within an unchanged control/animation threshold no longer redraw unrelated cards or restart hidden body preparation.
- Persian/Gregorian date text and formatters are cached per local day and timezone; clock paint/calendar and vehicle typefaces are reused.
- Launcher theme observation is shared across catalog and visible surfaces, with one OEM broadcast receiver and 30-second missed-event recovery. Subscription guards remain active.
- 87 targeted tests passed, including scope routing/restart cursors, command allowlisting, midnight/backward-time/timezone cache behavior, shared theme delivery/recovery, vehicle controls and clock/dashboard renders.
- Six native vehicle-page before/after render files (dark, light, unavailable, plus energy crops) have zero differing pixels. Vehicle render preload tests use PAUSED Robolectric loop to match their asynchronous preparation helper.
- No map/cluster monitoring code or intervals changed. No in-car CPU/RAM profiling or release APK build performed.

2026-11-21 — Show Map / central media refresh:
- Live H97X logs: ensureAnchor attempted to reuse singleTask anchor between owned
  preview displays7/9; OEM ActivityRecord.onDisplayChanged threw NPE at
  moveFocusableActivityToTop. Map remained on previous display. Manifest anchor
  now standard; bridge launches NEW_TASK|MULTIPLE_TASK after per-display presence
  check, preserving an independent focus anchor on each owned preview.
- Anchor regression test and debug build passed before owner instructed no further
  builds/tests. Nothing installed on headunit. Archived diagnostic evidence:
  parent work/launcher-show-map-20261121 (contains installed APK backup).
- Owner also reports central music state updates roughly every10s. Current observer
  had callback/OEM events only, no recovery cadence; exact live10s cause unconfirmed.
  Added1s idle-event resync through existing serial worker, retaining known sessions
  on temporary inventory failure; cancellation checked before publication. Playback
  speed travels in background snapshot instead of Binder read from UI ticker.
- Per owner: subsequent media changes are source-only, not built/tested/installed.
  On-car validation pending: repeated map transfer between old/new previews,
  playback/pause/next and metadata latency on central card with Apple Music.

2026-11-21 — live map transfer timing (owner-operated switches, no build/install):
Evidence parent work/launcher-map-transfer-20261121/live.log. Examples:
12:05:39 transfer125ms, mask waited4.143s after transfer reply;12:05:55 transfer151ms,
mask waited3.623s. Normal card return68-111ms command plus228ms readiness (one
outlier1.713s). Bridge status replies observed4-10ms, but Main continuation gap
between second and third poll reached3.7s. Thus delay localized after actual task
move, before mask removal. Specific lifecycle blocker NOT proven by thread dump
(which caught idle Main outside the stalled window); do not claim GPS/media cause.
Source change: fullscreen readiness loop now runs on IO with two consecutive
visible+fitted confirmations instead of three on Main. New phase timings separate
background confirmation from Main resumption; geometry/ownership guards retained.
No build/test/install per owner. UI stall may still delay mask removal itself;
next owner build/log must establish actual improvement and remaining lifecycle cause.
